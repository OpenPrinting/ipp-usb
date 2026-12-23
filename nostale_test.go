/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Stale connection prevention test
 */

package main

import (
	"net"
	"testing"
	"time"
)

// expectTimeout checks that err is a network timeout error.
func expectTimeout(t *testing.T, err error) {
	t.Helper()

	if err == nil {
		t.Fatal("expected timeout, got nil")
	}

	if ne, ok := err.(net.Error); !ok || !ne.Timeout() {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

// TestNoStaleConnReadTimeout checks that a blocked Read is interrupted
// when the configured I/O timeout expires.
func TestNoStaleConnReadTimeout(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()

	c := newNoStaleConn(a, 50*time.Millisecond)

	start := time.Now()
	_, err := c.Read(make([]byte, 1))
	elapsed := time.Since(start)

	expectTimeout(t, err)

	if elapsed < 40*time.Millisecond {
		t.Fatalf("Read timed out too early: %v", elapsed)
	}
}

// TestNoStaleConnWriteTimeout checks that a blocked Write is interrupted
// when the configured I/O timeout expires.
func TestNoStaleConnWriteTimeout(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()

	c := newNoStaleConn(a, 50*time.Millisecond)

	start := time.Now()
	_, err := c.Write([]byte("x"))
	elapsed := time.Since(start)

	expectTimeout(t, err)

	if elapsed < 40*time.Millisecond {
		t.Fatalf("Write timed out too early: %v", elapsed)
	}
}

// TestNoStaleConnReadActivity checks that successful read operations
// receive independent timeouts and that idle time between operations
// does not cause subsequent reads to time out immediately.
func TestNoStaleConnReadActivity(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()

	c := newNoStaleConn(a, 200*time.Millisecond)

	// Complete the first read within its timeout.
	go func() {
		time.Sleep(50 * time.Millisecond)
		b.Write([]byte("a"))
	}()

	buf := make([]byte, 1)
	n, err := c.Read(buf)
	if err != nil {
		t.Fatalf("first Read failed: %v", err)
	}
	if n != 1 || buf[0] != 'a' {
		t.Fatalf("unexpected first read: n=%d, data=%q", n, buf[:n])
	}

	// Wait longer than the timeout. The next read must still get
	// a fresh timeout rather than inheriting the previous deadline.
	time.Sleep(250 * time.Millisecond)

	go func() {
		time.Sleep(50 * time.Millisecond)
		b.Write([]byte("b"))
	}()

	n, err = c.Read(buf)
	if err != nil {
		t.Fatalf("second Read failed after idle period: %v", err)
	}
	if n != 1 || buf[0] != 'b' {
		t.Fatalf("unexpected second read: n=%d, data=%q", n, buf[:n])
	}
}

// TestNoStaleConnWriteActivity checks that a write succeeds when
// the peer reads the data within the configured timeout.
func TestNoStaleConnWriteActivity(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()

	c := newNoStaleConn(a, 200*time.Millisecond)

	go func() {
		buf := make([]byte, 1)
		b.Read(buf)
	}()

	n, err := c.Write([]byte("x"))
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("unexpected write count: %d", n)
	}
}

// TestNoStaleConnEarlierReadDeadline checks that an explicitly configured
// read deadline takes precedence when it is earlier than the I/O timeout.
func TestNoStaleConnEarlierReadDeadline(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()

	c := newNoStaleConn(a, time.Second)

	if err := c.SetReadDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	_, err := c.Read(make([]byte, 1))
	elapsed := time.Since(start)

	expectTimeout(t, err)

	if elapsed > 200*time.Millisecond {
		t.Fatalf("Read ignored earlier deadline: %v", elapsed)
	}
}

// TestNoStaleConnLaterReadDeadline checks that the configured I/O timeout
// takes precedence when an explicitly configured read deadline is later.
func TestNoStaleConnLaterReadDeadline(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()

	c := newNoStaleConn(a, 50*time.Millisecond)

	if err := c.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	_, err := c.Read(make([]byte, 1))
	elapsed := time.Since(start)

	expectTimeout(t, err)

	if elapsed > 200*time.Millisecond {
		t.Fatalf("Read ignored I/O timeout: %v", elapsed)
	}
}

// TestNoStaleConnIndependentDeadlines checks that setting a read deadline
// does not affect write operations.
func TestNoStaleConnIndependentDeadlines(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()

	c := newNoStaleConn(a, time.Second)

	if err := c.SetReadDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}

	go func() {
		buf := make([]byte, 1)
		b.Read(buf)
	}()

	if _, err := c.Write([]byte("x")); err != nil {
		t.Fatalf("Write unexpectedly failed: %v", err)
	}
}

// TestNoStaleConnNoTimeout checks that a zero I/O timeout disables
// the additional timeout restriction.
func TestNoStaleConnNoTimeout(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()

	c := newNoStaleConn(a, 0)

	go func() {
		time.Sleep(150 * time.Millisecond)
		b.Write([]byte("x"))
	}()

	start := time.Now()
	n, err := c.Read(make([]byte, 1))
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("unexpected read count: %d", n)
	}
	if elapsed < 100*time.Millisecond {
		t.Fatalf("Read completed unexpectedly early: %v", elapsed)
	}
}

// TestNoStaleConnSetDeadline checks that SetDeadline applies the
// explicitly configured deadline to both read and write operations.
func TestNoStaleConnSetDeadline(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()

	c := newNoStaleConn(a, time.Second)

	if err := c.SetDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}

	_, err := c.Read(make([]byte, 1))
	expectTimeout(t, err)
}

// TestNoStaleConnWriteToReader checks that a write of multiple bytes
// succeeds when the peer continuously reads the data within the
// configured I/O timeout.
func TestNoStaleConnWriteToReader(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()

	c := newNoStaleConn(a, 200*time.Millisecond)

	go func() {
		buf := make([]byte, 1024)
		for {
			if _, err := b.Read(buf); err != nil {
				return
			}
		}
	}()

	data := []byte("hello, world")

	n, err := c.Write(data)
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	if n != len(data) {
		t.Fatalf("unexpected write count: got %d, want %d", n, len(data))
	}
}
