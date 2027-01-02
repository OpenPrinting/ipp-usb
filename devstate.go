/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Per-device persistent state
 */

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// DevState manages per-device persistent state (such as HTTP
// port allocation, etc.).
//
// Active (in-use) copies of DevState are cached, and all users of
// the same DevState share a pointer to the same copy. Thus, if
// DevState is modified — say, by the control socket — UsbTransport
// will see the change, and vice versa.
//
// Every function that returns a DevState (i.e., DevStateLoad,
// DevStateLoadAll, DevStateSearch, ...) returns a strong reference
// to it. This means that the DevState reference count is incremented
// and the DevState is added to the cache (unless it is already there).
//
// When DevState is no longer in use, the strong reference must be
// released by calling DevState.Unref.
//
// Access to DevState fields must be protected by
// DevState.Lock/DevState.Unlock calls.
type DevState struct {
	HTTPPort      int    // Allocated HTTP port
	DNSSdName     string // DNS-SD name, as reported by device
	DNSSdOverride string // DNS-SD name after collision resolution
	MFG           string // Device Manufacturer
	MDL           string // Device Model
	SN            string // Device serial number
	HWID          string // Hardware ID ("vendor&product", in hex)
	Disabled      bool   // Device is disabled

	lock   sync.Mutex // Access lock
	refcnt int32      // Reference count
	path   string     // Path to the disk file
}

var (
	devStateCache = make(map[string]*DevState)
	devStateLock  sync.Mutex
)

// devStateCacheAdd adds a DevState to the devStateCache.
//
// If an corresponding state is already present in the cache, it is
// returned instead of the supplied one.
//
// The reference count of the returned state is incremented.
func devStateCacheAdd(state *DevState) *DevState {
	devStateLock.Lock()
	defer devStateLock.Unlock()

	if state2 := devStateCache[state.path]; state2 != nil {
		state = state2
	} else {
		devStateCache[state.path] = state
	}

	atomic.AddInt32(&state.refcnt, 1)
	return state
}

// devStateCacheDel decrements the DevState reference count and
// removes it from the devStateCache, if it is not longer in use.
func devStateCacheDel(state *DevState) {
	if atomic.AddInt32(&state.refcnt, -1) == 0 {
		devStateLock.Lock()

		// The state may have been referenced again by
		// devStateCacheAdd before we acquired the lock.
		if atomic.LoadInt32(&state.refcnt) == 0 {
			delete(devStateCache, state.path)
		}

		devStateLock.Unlock()
	}
}

// devStateCacheGet looks up a DevState in the devStateCache.
//
// If a state is found, it is returned with its reference count
// incremented. Otherwise, nil is returned.
func devStateCacheGet(path string) *DevState {
	devStateLock.Lock()
	defer devStateLock.Unlock()

	state := devStateCache[path]
	if state != nil {
		atomic.AddInt32(&state.refcnt, 1)
	}

	return state
}

// DevStateLoad loads DevState from a disk file
//
// This function always succeeds, even in a case of file i/o errors.
// In a worst case we loose state persistence, not other functionality.
func DevStateLoad(info UsbDeviceInfo) *DevState {
	path := filepath.Join(PathDevStateDir, info.Ident()+".state")
	state, err := DevStateLoadFrom(path)
	if err == nil {
		return state
	}

	// Initialize enough of DevState, so state.devStatePath() is
	// available.
	state = &DevState{path: path}

	// Add to the cache. Note that another goroutine may have already
	// inserted the corresponding entry. devStateCacheAdd handles this.
	return devStateCacheAdd(state)
}

// DevStateLoadFrom loads DevState from a disk file.
func DevStateLoadFrom(path string) (*DevState, error) {
	// Lookup devStateCache
	if state := devStateCacheGet(path); state != nil {
		return state, nil
	}

	// Read state file
	state := &DevState{path: path}
	ini, err := OpenIniFile(path)
	if err == nil {
		err = state.load(ini)
		ini.Close()
	}

	if err != nil && err != io.EOF {
		if !os.IsNotExist(err) {
			Log.Error('!', "STATE LOAD: %s", state.error("%s", err))
		}
		return nil, err
	}

	// Add to the cache. Note that another goroutine may have already
	// inserted the corresponding entry. devStateCacheAdd handles this.
	return devStateCacheAdd(state), nil
}

// DevStateLoadAll loads all DevState files
func DevStateLoadAll() []*DevState {
	return DevStateSearch("", "", "", "", "")
}

// DevStateSearch loads slice of device states that
// match the search criteria.
func DevStateSearch(mfg, mdl, sn, hwid, uri string) []*DevState {
	states := []*DevState{}

	// Read the PathDevStateDir (normally "/var/ipp-usb/dev")
	// directory.
	var files []os.FileInfo
	var err error

	dir, err := os.Open(PathDevStateDir)
	if err == nil {
		files, err = dir.Readdir(0)
		dir.Close()
	}

	if err != nil {
		Log.Error('!', "Can't %s/*", PathDevStateDir)
		Log.Error('!', "%s", err)
		return nil
	}

	// Scan found files
	for _, file := range files {
		Log.Debug(' ', "Loaded %s", file.Name())
		if !file.Mode().IsRegular() {
			continue
		}

		path := filepath.Join(PathDevStateDir, file.Name())
		state, err := DevStateLoadFrom(path)

		if err != nil {
			Log.Error('!', "%s", err)
			continue
		}

		if state.IsLegacy() {
			state.Unref()
			continue
		}

		state.Lock()
		skip := false
		switch {
		case mfg != "" && mfg != state.MFG:
			skip = true
		case mdl != "" && mdl != state.MDL:
			skip = true
		case sn != "" && sn != state.SN:
			skip = true
		case hwid != "" && !strings.EqualFold(hwid, state.HWID):
			skip = true
		case uri != "" && uri != state.URIStringLocked():
			skip = true
		}
		state.Unlock()

		if skip {
			state.Unref()
		} else {
			states = append(states, state)
		}
	}

	return states
}

// LoadUsedPorts loads ports used by some of devices.
//
// The returned map contains one entry per used port. The presence
// of entry indicates that port is in use. The associated value is
// the human-readable string, that explains who uses the port. This
// string is suitable for logging purposes.
func LoadUsedPorts() (ports map[int]string) {
	// Load all device states
	states := DevStateLoadAll()

	// Scan loaded files
	ports = make(map[int]string, len(states))
	for _, state := range states {
		state.Lock()
		if state.HTTPPort != 0 {
			ports[state.HTTPPort] = state.path
		}
		state.Unlock()
		state.Unref()
	}

	return ports
}

// Lock acquires the DevState's lock.
func (state *DevState) Lock() {
	state.lock.Lock()
}

// Unlock releases the DevState's lock.
func (state *DevState) Unlock() {
	state.lock.Unlock()
}

// Ref decrements the DevState's reference count.
func (state *DevState) Ref() {
	atomic.AddInt32(&state.refcnt, 1)
}

// Unref decrements the DevState's reference count and removes
// the DevState from the cache, if it is not longer in use.
func (state *DevState) Unref() {
	devStateCacheDel(state)
}

// load performs an actual work of loading the DevState file
func (state *DevState) load(ini *IniFile) error {
	err := ini.Lock(FileLockWait)
	if err == nil {
		defer ini.Unlock()
	}

	for err == nil {
		var rec *IniRecord
		rec, err = ini.Next()
		if err != nil {
			break
		}

		switch rec.Section {
		case "device":
			switch rec.Key {
			case "http-port":
				err = state.loadTCPPort(&state.HTTPPort, rec)
			case "dns-sd-name":
				state.DNSSdName = rec.Value
			case "dns-sd-override":
				state.DNSSdOverride = rec.Value
			case "usb_MFG":
				state.MFG = rec.Value
			case "usb_MDL":
				state.MDL = rec.Value
			case "usb_SN":
				state.SN = rec.Value
			case "usb_HWID":
				state.HWID = rec.Value
			case "disabled":
				rec.LoadBool(&state.Disabled)
			}
		}

	}

	if err == io.EOF {
		err = nil
	}

	return err
}

// Load TCP port
func (state *DevState) loadTCPPort(out *int, rec *IniRecord) error {
	port, err := strconv.Atoi(rec.Value)

	if err != nil {
		err = state.error("%s", err)
	} else if port > 65535 {
		err = state.error(" %s = %s: out of range", rec.Key, rec.Value)
	}

	if err != nil {
		return err
	}

	*out = port

	return nil
}

// Save updates DevState on disk.
//
// It assumes that the DevState lock is acquired by the caller.
func (state *DevState) Save() error {
	MakeDirectory(PathDevStateDir)

	var buf bytes.Buffer

	fmt.Fprintf(&buf, "; %s serial=%s\n",
		MakeAndModel(state.MFG, state.MDL), state.SN)

	fmt.Fprintf(&buf, "[device]\n")
	fmt.Fprintf(&buf, "http-port       = %d\n", state.HTTPPort)
	fmt.Fprintf(&buf, "dns-sd-name     = %q\n", state.DNSSdName)
	fmt.Fprintf(&buf, "dns-sd-override = %q\n", state.DNSSdOverride)

	if state.MFG != "" {
		fmt.Fprintf(&buf, "usb_MFG         = %q\n", state.MFG)
	}
	if state.MDL != "" {
		fmt.Fprintf(&buf, "usb_MDL         = %q\n", state.MDL)
	}
	if state.SN != "" {
		fmt.Fprintf(&buf, "usb_SN          = %q\n", state.SN)
	}
	if state.HWID != "" {
		fmt.Fprintf(&buf, "usb_HWID        = %q\n", state.HWID)
	}

	fmt.Fprintf(&buf, "disabled        = %v\n", state.Disabled)

	err := state.save(buf.Bytes())
	if err != nil {
		err = state.error("%s", err)
		Log.Error('!', "Save %s: %s", filepath.Base(state.path), err)
	} else {
		Log.Debug(' ', "Save %s: OK", filepath.Base(state.path))
	}

	return err
}

// save performs an actual work of saving state file
func (state *DevState) save(data []byte) error {
	f, err := os.OpenFile(state.path, os.O_WRONLY|os.O_CREATE, 0644)

	if err != nil {
		return err
	}

	err = FileLock(f, FileLockWait)
	if err != nil {
		f.Close()
		return err
	}

	err = f.Truncate(0)
	if err != nil {
		f.Close()
		return err
	}

	_, err = f.Write(data)
	FileUnlock(f)

	if err != nil {
		f.Close()
		return err
	}

	return f.Close()
}

// HTTPListen allocates HTTP port and updates persistent configuration
//
// The lock is only acquired around the DevState access, because
// LoadUsedPorts, called below, locks every cached DevState, this
// one included.
func (state *DevState) HTTPListen() (net.Listener, error) {
	state.Lock()
	port := state.HTTPPort
	state.Unlock()

	// Check that preallocated port is within the configured range
	if !(Conf.HTTPMinPort <= port && port <= Conf.HTTPMaxPort) {
		port = 0
	}

	// Try to allocate port used before
	if port != 0 {
		listener, err := NewListener(port)
		if err == nil {
			return listener, nil
		}
	}

	// Allocate a port. Don't reuse ports allocated by other
	// devices.
	ports := LoadUsedPorts()

	var lastErr error
	for port = Conf.HTTPMinPort; port <= Conf.HTTPMaxPort; port++ {
		used := ports[port]
		if used != "" {
			Log.Info(' ', "HTTP port %d used by %s", port, used)
			continue
		}

		listener, err := NewListener(port)
		if err == nil {
			state.saveHTTPPort(port)
			return listener, nil
		}
		lastErr = err
	}

	// No success so far. Repeat allocation attempt, ignoring
	// existent allocations
	for port = Conf.HTTPMinPort; port <= Conf.HTTPMaxPort; port++ {
		listener, err := NewListener(port)
		if err == nil {
			state.saveHTTPPort(port)
			return listener, nil
		}
		lastErr = err
	}

	// Give up and return an error, including the last
	// listen error, so the cause can be diagnosed
	err := state.error("failed to allocate HTTP port")
	if lastErr != nil {
		err = state.error("failed to allocate HTTP port: %s", lastErr)
	}
	Log.Error('!', "STATE PORT: %s", err)

	return nil, err
}

// saveHTTPPort saves the allocated HTTP port into the DevState
// and updates its disk file.
func (state *DevState) saveHTTPPort(port int) {
	state.Lock()
	defer state.Unlock()

	state.HTTPPort = port
	state.Save()
}

// SetDNSSdName changes state.DNSSdName.
func (state *DevState) SetDNSSdName(name string) {
	state.Lock()
	defer state.Unlock()

	if state.DNSSdName != name {
		state.DNSSdName = name
		state.DNSSdOverride = name
		state.Save()
	}
}

// IsLegacy reports whether DevState uses the legacy (pre-0.9.35)
// format.
//
// The legacy format lacks some device identification information
// and therefore does not support searching.
func (state *DevState) IsLegacy() bool {
	state.Lock()
	defer state.Unlock()
	return state.isLegacyLocked()
}

// isLegacyLocked is the internal version of the DevState.IsLegacy.
// It assumes that DevState lock is acquired by the caller.
func (state *DevState) isLegacyLocked() bool {
	return state.MFG == "" ||
		state.MDL == "" ||
		state.SN == "" ||
		state.HWID == ""
}

// Upgrade converts DevState from the legacy (pre-0.9.35)
// format to the current format and updates its disk file.
func (state *DevState) Upgrade(mfg, mdl, sn, hwid string) {
	state.Lock()
	state.UpgradeLocked(mfg, mdl, sn, hwid)
	state.Unlock()
}

// UpgradeLocked is like DevState.Upgrade, but assumes
// DevState is acquired by the caller.
func (state *DevState) UpgradeLocked(mfg, mdl, sn, hwid string) {
	// If state is not legacy, nothing to do
	if !state.isLegacyLocked() {
		return
	}

	// Upgrade and save the state
	state.MFG = mfg
	state.MDL = mdl
	state.SN = sn
	state.HWID = hwid

	state.Save()
}

// URI returns the parsed CUPS-compatible device URI
func (state *DevState) URI() *URI {
	state.Lock()
	defer state.Unlock()
	return state.URILocked()
}

// URILocked is like DevState.URI, but assumes
// DevState is acquired by the caller.
func (state *DevState) URILocked() *URI {
	// For legacy state URI not available
	if state.isLegacyLocked() {
		return nil
	}

	return &URI{
		MFG: state.MFG,
		MDL: state.MDL,
		SN:  state.SN,
	}
}

// URIString returns the device URI string
func (state *DevState) URIString() string {
	state.Lock()
	defer state.Unlock()
	return state.URIStringLocked()
}

// URIStringLocked is like DevState.URIString, but assumes
// DevState is acquired by the caller.
func (state *DevState) URIStringLocked() string {
	uri := state.URILocked()
	if uri != nil {
		return uri.String()
	}
	return ""
}

// error creates a state-related error
func (state *DevState) error(format string, args ...interface{}) error {
	s := filepath.Base(state.path) + ": " + fmt.Sprintf(format, args...)
	return errors.New(s)
}
