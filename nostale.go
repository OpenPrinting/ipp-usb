/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Stale connection prevention
 */

package main

import (
	"net"
	"sync"
	"time"
)

// noStaleListener wraps a net.Listener and applies an I/O timeout
// to each accepted connection.
//
// If no I/O activity occurs on a connection within the specified timeout, the
// connection to the client is closed to release the USB interface for other
// requests.
type noStaleListener struct {
	net.Listener               // Underlying listener
	timeout      time.Duration // Stale timeout
}

// newNoStaleListener creates a new noStaleListener.
func newNoStaleListener(
	listener net.Listener,
	timeout time.Duration,
) *noStaleListener {
	return &noStaleListener{
		Listener: listener,
		timeout:  timeout,
	}
}

// Accept accepts a connection and wraps it into a noStaleConn.
func (l *noStaleListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}

	return newNoStaleConn(conn, l.timeout), nil
}

// noStaleConn wraps a net.Conn and limits the duration of individual
// read and write operations.
//
// The timeout specified at construction works independently of deadlines
// set through SetReadDeadline, SetWriteDeadline and SetDeadline: the
// effective deadline is always the earlier of the two.
//
// Avoid changing deadlines unless necessary, as doing so interferes with
// the timeout management.
type noStaleConn struct {
	net.Conn                    // Underlying connection
	timeout       time.Duration // Stale timeout
	mu            sync.Mutex    // Access lock
	idle          bool          // Disables timeout
	readDeadline  time.Time     // Read timeout
	writeDeadline time.Time     // Write timeout
}

// newNoStaleConn creates a new noStaleConn with the specified I/O timeout.
//
// The timeout is applied independently of deadlines set through the
// net.Conn deadline methods. A non-positive timeout disables this limit.
func newNoStaleConn(conn net.Conn, timeout time.Duration) *noStaleConn {
	return &noStaleConn{
		Conn:    conn,
		timeout: timeout,
	}
}

// earlier returns the earlier of two deadlines.
// A zero deadline means no deadline.
func earlier(a, b time.Time) time.Time {
	if a.IsZero() || (!b.IsZero() && b.Before(a)) {
		return b
	}
	return a
}

// SetIdle sets whether the connection is idle.
//
// When idle, the connection I/O timeout is disabled.
func (c *noStaleConn) SetIdle(idle bool) {
	c.mu.Lock()
	c.idle = idle

	// When leaving the idle state, deadlines are not updated here:
	// the next Read or Write operation will set the appropriate deadline.
	if idle {
		c.Conn.SetReadDeadline(c.readDeadline)
		c.Conn.SetWriteDeadline(c.writeDeadline)
	}

	c.mu.Unlock()
}

// Read reads data from the connection, limiting the duration of the operation.
func (c *noStaleConn) Read(b []byte) (int, error) {
	c.mu.Lock()

	deadline := c.readDeadline
	if c.timeout > 0 && !c.idle {
		deadline = earlier(deadline, time.Now().Add(c.timeout))
	}

	err := c.Conn.SetReadDeadline(deadline)
	c.mu.Unlock()

	if err != nil {
		return 0, err
	}

	return c.Conn.Read(b)
}

// Write writes data to the connection, limiting the duration of the operation.
func (c *noStaleConn) Write(b []byte) (int, error) {
	c.mu.Lock()

	deadline := c.writeDeadline
	if c.timeout > 0 && !c.idle {
		deadline = earlier(deadline, time.Now().Add(c.timeout))
	}

	err := c.Conn.SetWriteDeadline(deadline)
	c.mu.Unlock()

	if err != nil {
		return 0, err
	}

	return c.Conn.Write(b)
}

// SetDeadline sets the read and write deadlines for the connection.
func (c *noStaleConn) SetDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.readDeadline = t
	c.writeDeadline = t

	return c.Conn.SetDeadline(t)
}

// SetReadDeadline sets the read deadline for the connection.
func (c *noStaleConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.readDeadline = t
	return c.Conn.SetReadDeadline(t)
}

// SetWriteDeadline sets the write deadline for the connection.
func (c *noStaleConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.writeDeadline = t
	return c.Conn.SetWriteDeadline(t)
}
