/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * PnP manager
 */

package main

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// PnPExitReason explains why PnP manager has exited
type PnPExitReason int

// PnPExitReason constants
const (
	PnPIdle  PnPExitReason = iota // No more connected devices
	PnPTerm                       // Terminating signal received
	PnPError                      // Fatal error occurred
)

// PnP manager request channel.
var (
	// pnpCommmandChan used to send requests to the PnP manager.
	// It is nil, when PnP manager doesn't accept commands.
	pnpCommmandChan chan interface{}

	// pnpCommandLock protects operations with pnpCommmandChan
	pnpCommandLock sync.Mutex
)

// pnpUpdateDisabledStateRequest sent to the PnP manager goroutine to
// bring the actual device state into compliance with DevState.Disabled.
type pnpUpdateDisabledStateRequest struct {
	uri *URI
}

// pnpCommmandChanOpen opens the pnpCommmandChan for requests.
func pnpCommmandChanOpen() {
	pnpCommandLock.Lock()
	pnpCommmandChan = make(chan interface{})
	pnpCommandLock.Unlock()
}

// pnpCommmandChanOpen closes the pnpCommmandChan.
func pnpCommmandChanClose() {
	pnpCommandLock.Lock()

	// Drain the channel
	for len(pnpCommmandChan) > 0 {
		<-pnpCommmandChan
	}

	// Close the channel
	close(pnpCommmandChan)
	pnpCommmandChan = nil

	pnpCommandLock.Unlock()
}

// pnpCommmandChanSend sends request to pnpCommmandChan.
func pnpCommmandChanSend(rq interface{}) {
	pnpCommandLock.Lock()
	if pnpCommmandChan != nil {
		pnpCommmandChan <- rq
	}
	pnpCommandLock.Unlock()
}

// PnPUpdateDisabledState requests the PnP manager to enable or disable
// the device, according to its DevState.Disabled.
//
// It must be called after DevState.Disabled is updated and saved, and
// without the DevState lock held, as the PnP manager may need this lock.
func PnPUpdateDisabledState(uri *URI) {
	pnpCommmandChanSend(pnpUpdateDisabledStateRequest{uri})
}

// PnPStart start PnP manager
//
// If exitWhenIdle is true, PnP manager will exit, when there is no more
// devices to serve
func PnPStart(exitWhenIdle bool) PnPExitReason {
	devices := UsbAddrList{}
	var descByAddr map[UsbAddr]UsbDeviceDesc
	devByAddr := make(map[UsbAddr]*Device)
	retryByAddr := make(map[UsbAddr]time.Time)
	addrByURI := make(map[URI]UsbAddr)
	uriByAddr := make(map[UsbAddr]URI)

	sigChan := make(chan os.Signal, 1)
	ticker := time.NewTicker(DevInitRetryInterval / 4)
	tickerRunning := true

	idleTimer := time.NewTimer(time.Hour)

	signal.Notify(sigChan,
		os.Signal(syscall.SIGINT),
		os.Signal(syscall.SIGTERM),
		os.Signal(syscall.SIGHUP))

	// Enable command channel
	pnpCommmandChanOpen()
	defer pnpCommmandChanClose()

	// Start control socket server
	err := CtrlsockStart()
	if err != nil {
		Log.Error('!', "PNP control socket: %s", err)
		return PnPError
	}
	defer CtrlsockStop()

	// addDevice handles adding a device
	addDevice := func(addr UsbAddr) error {
		desc := descByAddr[addr]
		dev, uri, err := NewDevice(desc)

		if uri != nil {
			addrByURI[*uri] = addr
			uriByAddr[addr] = *uri
		}

		StatusSet(addr, desc, uri, dev, err)

		if err == nil {
			devByAddr[addr] = dev
			delete(retryByAddr, addr)
		} else {
			Log.Error('!', "PNP %s: %s", addr, err)
			if err != ErrDisabled {
				retryByAddr[addr] = pnpRetryTime(err)
			}
		}

		return err
	}

	// delDevice handles removal of the device
	//
	// Device can be removed either due to the
	// configuration change or physical disconnect.
	//
	// If disconnect flag is set, which indicates the
	// physical removal of device, it will be removed
	// from the uriByAddr and addrByURI tables.
	delDevice := func(addr UsbAddr, disconnect bool) {
		delete(retryByAddr, addr)

		if disconnect {
			if uri, found := uriByAddr[addr]; found {
				delete(uriByAddr, addr)
				delete(addrByURI, uri)
			}
			StatusDel(addr)
		} else {
			StatusUpdateInitError(addr, ErrDisabled)
		}

		dev, ok := devByAddr[addr]
		if ok {
			dev.Close()
			delete(devByAddr, addr)
		}
	}

	// updateDisabledState brings the actual state of the device,
	// identified by its URI, into compliance with DevState.Disabled
	updateDisabledState := func(uri *URI) {
		Log.Debug(' ', "PNP %s: disabled state update requested", uri)

		addr, found := addrByURI[*uri]
		if !found {
			Log.Debug(' ', "PNP %s: device not connected", uri)
			return
		}

		// Obtain the configured state
		states := DevStateSearch("", "", "", "", uri.String())
		if len(states) == 0 {
			Log.Debug(' ', "PNP %s: device state not found", uri)
			return
		}

		states[0].Lock()
		disabled := states[0].Disabled
		states[0].Unlock()

		for _, state := range states {
			state.Unref()
		}

		// Update the actual state, if needed
		switch {
		case disabled:
			// If device is not active, this cancels
			// the pending initialization retry.
			Log.Debug('-', "PNP %s: disabled", uri)
			delDevice(addr, false)

		case devByAddr[addr] == nil:
			Log.Debug('+', "PNP %s: enabled", uri)
			addDevice(addr)

		default:
			Log.Debug(' ', "PNP %s: already enabled", uri)
		}
	}

	// Serve PnP events until terminated
loop:
	for {
		descByAddr, err = UsbGetIppOverUsbDeviceDescs()

		if err == nil {
			newdevices := UsbAddrList{}
			for _, desc := range descByAddr {
				newdevices.Add(desc.UsbAddr)
			}

			added, removed := devices.Diff(newdevices)
			devices = newdevices

			// Handle added devices
			for _, addr := range added {
				Log.Debug('+', "PNP %s: added", addr)
				addDevice(addr)
			}

			// Handle removed devices
			for _, addr := range removed {
				Log.Debug('-', "PNP %s: removed", addr)
				delDevice(addr, true)
			}

			// Handle devices, waiting for retry
			for addr, tm := range retryByAddr {
				if !pnpRetryExpired(tm) {
					continue
				}

				Log.Debug('+', "PNP %s: retry", addr)
				addDevice(addr)
			}
		}

		// Handle exit when idle
		if exitWhenIdle && len(devices) == 0 {
			CtrlsockPause()

			idle, used := CtrlsockIdle()
			var timeout time.Duration

			if used {
				timeout = UdevStayIdleAfterCtrlsockActivity - idle
			} else {
				timeout = UdevStayIdleAfteCtrlsockInit - idle
			}

			if timeout <= 100*time.Millisecond {
				Log.Info(' ', "No IPP-over-USB devices present, exiting")
				return PnPIdle
			}

			Log.Info(' ', "No IPP-over-USB devices present, idle-wait for %ss",
				fmtDuration(timeout))
			idleTimer.Reset(timeout)

			CtrlsockResume()
		}

		// Update ticker
		switch {
		case tickerRunning && len(retryByAddr) == 0:
			ticker.Stop()
			tickerRunning = false
		case !tickerRunning && len(retryByAddr) != 0:
			ticker = time.NewTicker(DevInitRetryInterval / 4)
			tickerRunning = true
		}

		// Wait for the next event
		select {
		case <-UsbHotPlugChan:
		case <-ticker.C:
		case <-idleTimer.C:

		case rq := <-pnpCommmandChan:
			switch rq := rq.(type) {
			case pnpUpdateDisabledStateRequest:
				updateDisabledState(rq.uri)
			}

		case sig := <-sigChan:
			Log.Info(' ', "%s signal received, exiting", sig)
			break loop
		}
	}

	// Close remaining devices
	ctx, cancel := context.WithTimeout(context.Background(),
		DevShutdownTimeout)
	defer cancel()

	var done sync.WaitGroup

	for _, dev := range devByAddr {
		done.Add(1)
		go func(dev *Device) {
			dev.Shutdown(ctx)
			dev.Close()
			done.Done()
		}(dev)
	}

	done.Wait()
	return PnPTerm
}

// pnpRetryTime returns time of next retry of failed device initialization
func pnpRetryTime(err error) time.Time {
	if err == ErrBlackListed || err == ErrUnusable {
		// These errors are unrecoverable.
		// Forget about device for the next million hours :-)
		return time.Now().Add(time.Hour * 1e6)
	}

	return time.Now().Add(DevInitRetryInterval)
}

// pnpRetryExpired checks if device initialization retry time expired
func pnpRetryExpired(tm time.Time) bool {
	return !time.Now().Before(tm)
}
