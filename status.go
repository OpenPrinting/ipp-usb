/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * ipp-usb status support
 */

package main

import (
	"bytes"
	"fmt"
	"io/ioutil"
	"net"
	"net/http"
	"sort"
	"strconv"
	"sync"
)

// StatusOfDevice represents a status of the particular device
type StatusOfDevice struct {
	desc     UsbDeviceDesc // Device descriptor
	init     error         // Initialization error, nil if none
	URI      *URI          // Device URI, may be nil
	HTTPPort int           // Assigned http port for the device
	Services DNSSdServices // Associated DNS-SD services
}

var (
	// statusTable maintains a per-device status,
	// indexed by the UsbAddr
	statusTable = make(map[UsbAddr]*StatusOfDevice)

	// statusLock protects access to the statusTable
	statusLock sync.RWMutex
)

// StatusRetrieve connects to the running ipp-usb daemon, retrieves
// its status and returns retrieved status as a printable text
func StatusRetrieve() ([]byte, error) {
	t := &http.Transport{
		Dial: func(network, addr string) (net.Conn, error) {
			return CtrlsockDial()
		},
	}

	c := &http.Client{
		Transport: t,
	}

	rsp, err := c.Get("http://localhost/status")
	if err != nil {
		return nil, err
	}

	defer rsp.Body.Close()

	return ioutil.ReadAll(rsp.Body)
}

// StatusGet returns snapshot of the current status table
func StatusGet() []*StatusOfDevice {
	// Snapshot the table
	statusLock.RLock()
	statuses := make([]*StatusOfDevice, 0, len(statusTable))
	for _, status := range statusTable {
		status2 := *status
		statuses = append(statuses, &status2)
	}
	statusLock.RUnlock()

	// Sort statuses by address
	sort.Slice(statuses, func(i, j int) bool {
		return statuses[i].desc.UsbAddr.Less(statuses[j].desc.UsbAddr)
	})

	return statuses
}

// StatusFormat formats ipp-usb status as a text
func StatusFormat() []byte {
	// Snapshot the statusTable
	statuses := StatusGet()

	// Dump ipp-usb daemon status. If we are here, we are
	// definitely running :-)
	buf := &bytes.Buffer{}
	buf.WriteString("ipp-usb daemon: running\n")

	// Format per-device status
	buf.WriteString("ipp-usb devices:")
	if len(statuses) == 0 {
		buf.WriteString(" not found\n")
	} else {
		buf.WriteString("\n")
		fmt.Fprintf(buf, " Num  Device              Vndr:Prod  Port  Model\n")
		for i, status := range statuses {
			info, _ := status.desc.GetUsbDeviceInfo()

			s := "-"
			if status.HTTPPort != 0 {
				s = strconv.Itoa(status.HTTPPort)
			}

			fmt.Fprintf(buf, " %3d. %s  %4.4x:%.4x  %-5s %q\n",
				i+1, status.desc.UsbAddr,
				info.Vendor, info.Product, s,
				info.CUPSMakeAndModel())

			s = "OK"
			if status.init != nil {
				s = status.init.Error()
			}

			fmt.Fprintf(buf, "      status: %s\n", s)
		}
	}

	return buf.Bytes()
}

// StatusSet adds device to the status table or updates status
// of the already known device.
//
// The dev parameter can be nil, if device creation failed.
func StatusSet(addr UsbAddr, desc UsbDeviceDesc, uri *URI,
	dev *Device, init error) {

	statusLock.Lock()
	defer statusLock.Unlock()

	status := &StatusOfDevice{
		desc: desc,
		init: init,
		URI:  uri,
	}

	if dev != nil {
		status.HTTPPort = dev.GetHTTPPort()
		status.Services = dev.GetDNSSdServices()
	}

	statusTable[addr] = status
}

// StatusUpdateInitError updates the initialization
// error, returned as a part of status.
func StatusUpdateInitError(addr UsbAddr, init error) {
	statusLock.Lock()
	defer statusLock.Unlock()

	status, found := statusTable[addr]
	if found {
		status.init = init
		statusTable[addr] = status
	}
}

// StatusDel deletes device from the status table
func StatusDel(addr UsbAddr) {
	statusLock.Lock()
	delete(statusTable, addr)
	statusLock.Unlock()
}
