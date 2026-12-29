/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Tests for the per-device persistent state
 */

package main

import (
	"net"
	"path/filepath"
	"testing"
	"time"
)

// devStateFreePort returns a TCP port, free at the moment of the call.
func devStateFreePort(t *testing.T) int {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %s", err)
	}

	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	return port
}

// TestDevStateHTTPListenLocked checks that DevState.HTTPListen accesses
// the DevState under the DevState lock, so that its state file update
// cannot interleave with a concurrent update of the same DevState.
func TestDevStateHTTPListenLocked(t *testing.T) {
	savedConf := Conf
	savedDir := PathDevStateDir

	defer func() {
		Conf = savedConf
		PathDevStateDir = savedDir
	}()

	PathDevStateDir = t.TempDir()

	port := devStateFreePort(t)
	Conf.HTTPMinPort = port
	Conf.HTTPMaxPort = port + 1

	state := &DevState{
		path: filepath.Join(PathDevStateDir, "test.state"),
		MFG:  "Test",
		MDL:  "Printer",
		SN:   "0001",
		HWID: "0001&0002",
	}

	done := make(chan net.Listener, 1)

	// Acquire the lock, the way the control socket does while it
	// updates the device configuration.
	state.Lock()

	go func() {
		listener, err := state.HTTPListen()
		if err != nil {
			t.Errorf("HTTPListen: %s", err)
		}

		done <- listener
	}()

	select {
	case listener := <-done:
		state.Unlock()
		if listener != nil {
			listener.Close()
			t.Fatal("HTTPListen has updated DevState under the lock")
		}
		return

	case <-time.After(time.Second / 2):
		// Expected: HTTPListen waits for the lock
	}

	state.Unlock()

	listener := <-done
	if listener == nil {
		return
	}
	listener.Close()

	state.Lock()
	allocated := state.HTTPPort
	state.Unlock()

	if allocated != port {
		t.Errorf("HTTPPort: present %d, expected %d", allocated, port)
	}
}
