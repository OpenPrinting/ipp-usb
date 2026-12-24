/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Access to UNIX domain socket peer credentials
 */

package main

// Ucred represents the user and group credentials of a peer process
// connected to a UNIX domain socket.
type Ucred struct {
	UID uint32 // Effective user ID of the peer.
	GID uint32 // Primary effective group ID of the peer.
}
