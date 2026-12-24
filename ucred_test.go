/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Access to UNIX domain socket peer credentials -- tests
 */

package main

import (
	"net"
	"os"
	"os/user"
	"strconv"
	"syscall"
	"testing"
)

// TestPeerCred tests the PeerCred function
func TestPeerCred(t *testing.T) {
	fds, err := syscall.Socketpair(
		syscall.AF_UNIX,
		syscall.SOCK_STREAM,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}

	f1 := os.NewFile(uintptr(fds[0]), "socket1")
	f2 := os.NewFile(uintptr(fds[1]), "socket2")
	defer f1.Close()
	defer f2.Close()

	c, err := net.FileConn(f1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	conn, ok := c.(*net.UnixConn)
	if !ok {
		t.Fatalf("unexpected connection type: %T", c)
	}

	cred, err := PeerCred(conn)
	if err != nil {
		t.Fatal(err)
	}

	uid := uint32(os.Geteuid())
	gid := uint32(os.Getegid())

	if cred.UID != uid {
		t.Errorf("UID mismatch: got %d, want %d", cred.UID, uid)
	}
	if cred.GID != gid {
		t.Errorf("GID mismatch: got %d, want %d", cred.GID, gid)
	}

	_ = user.Current
	_ = strconv.Itoa
}
