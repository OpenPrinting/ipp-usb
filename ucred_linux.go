/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Access to UNIX domain socket peer credentials -- Linux version
 */

package main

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

	var sucred *syscall.Ucred
	var err2 error
	err = rawConn.Control(func(fd uintptr) {
		sucred, err2 = syscall.GetsockoptUcred(
			int(fd),
			syscall.SOL_SOCKET,
			syscall.SO_PEERCRED,
		)
	})

	if err == nil && err2 != nil {
		err = err2
	}
	if err != nil {
		return
	}

	ucred = Ucred{UID: sucred.Uid, GID: sucred.Gid}
	return
}
