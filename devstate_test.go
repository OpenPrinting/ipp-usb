/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Tests for per-device persistent state
 */

package main

import (
	"net"
	"path/filepath"
	"strings"
	"testing"
)

// TestDevStateHTTPListenError tests that HTTPListen reports
// the reason why it failed to allocate a port
func TestDevStateHTTPListenError(t *testing.T) {
	// Occupy a port and restrict the allocation range to it
	l, err := net.Listen("tcp4", ":0")
	if err != nil {
		t.Fatalf("net.Listen: %s", err)
	}
	defer l.Close()

	port := l.Addr().(*net.TCPAddr).Port

	saved := Conf
	defer func() { Conf = saved }()
	Conf.HTTPMinPort = port
	Conf.HTTPMaxPort = port
	Conf.IPV6Enable = false

	state := &DevState{path: filepath.Join(t.TempDir(), "test.state")}

	listener, err := state.HTTPListen()
	if err == nil {
		listener.Close()
		t.Fatalf("HTTPListen: expected error, got nil")
	}

	if !strings.Contains(err.Error(), "address already in use") {
		t.Errorf("HTTPListen: error doesn't tell the reason: %s", err)
	}
}
