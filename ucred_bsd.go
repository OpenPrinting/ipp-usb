//go:build freebsd || openbsd || netbsd
// +build freebsd openbsd netbsd

/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Access to UNIX domain socket peer credentials -- *BSD version
 */

package main

// #include <sys/types.h>
// #include <unistd.h>
import "C"

import (
	"syscall"
)

// PeerCred returns the user credentials of a peer process
// connected to a UNIX domain socket.
func PeerCred(conn syscall.Conn) (ucred Ucred, err error) {
	var rawConn syscall.RawConn
	rawConn, err = conn.SyscallConn()
	if err != nil {
		return
	}

	var uid C.uid_t
	var gid C.gid_t
	var err2 error

	err = rawConn.Control(func(fd uintptr) {
		var rc C.int
		rc, err2 = C.getpeereid(C.int(fd), &uid, &gid)
		if rc == 0 {
			err2 = nil
		}
	})

	if err == nil && err2 != nil {
		err = err2
	}
	if err != nil {
		return
	}

	ucred = Ucred{UID: uint32(uid), GID: uint32(gid)}
	return
}
