/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Tests for HTTP proxy
 */

package main

import (
	"io"
	"io/ioutil"
	"net"
	"net/http"
	"strings"
	"testing"
)

// TestHTTPProxyLoopbackRedirect tests that HTTPProxy, listening on
// the loopback address, redirects requests with non-localhost Host
// header to the localhost for all methods (308 for POST, 302 for
// others; this also protects against DNS rebinding), and forwards
// requests with localhost Host header to the device
func TestHTTPProxyLoopbackRedirect(t *testing.T) {
	type testData struct {
		method string // Request method
		host   string // Host header, without port
		path   string // Request URL path
		status int    // Expected HTTP status
	}

	const (
		sent  = http.StatusServiceUnavailable // See transport below
		found = http.StatusFound              // GET and HEAD
		moved = http.StatusPermanentRedirect  // All another
	)

	tests := []testData{
		// localhost: forwarded to device
		{"GET", "localhost", "/", sent},
		{"HEAD", "localhost", "/", sent},
		{"GET", "LocalHost", "/", sent},
		{"POST", "localhost", "/ipp/print", sent},
		{"POST", "localhost", "/eSCL/ScanJobs", sent},
		{"PUT", "localhost", "/", sent},
		{"DELETE", "localhost", "/eSCL/ScanJobs/1", sent},

		// Other names: redirected to localhost, whatever the method
		{"GET", "127.0.0.1", "/", found},
		{"HEAD", "attacker.example", "/", found},
		{"GET", "attacker.example", "/", found},
		{"POST", "attacker.example", "/ipp/print", moved},
		{"POST", "attacker.example", "/eSCL/ScanJobs", moved},
		{"POST", "localhost.attacker.example", "/ipp/print", moved},
		{"PUT", "attacker.example", "/", moved},
		{"DELETE", "attacker.example", "/eSCL/ScanJobs/1", moved},
		{"POST", "127.0.0.1", "/ipp/print", moved},
		{"POST", "localhost.localdomain", "/ipp/print", moved},
	}

	saved := Conf
	defer func() { Conf = saved }()
	Conf.ConfAuthUID = nil // Everything is allowed

	// The transport has no device and is shut down, so
	// RoundTripWithSession fails with ErrShutdown (and HTTPProxy
	// responds with 503) exactly where the request would be sent
	// to the device.
	//
	// FIXME. This test assumes too much about the UsbTransport
	// internals.
	transport := &UsbTransport{
		log:      NewLogger().ToNowhere(),
		quirks:   NewQuirks(),
		shutdown: true,
	}

	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %s", err)
	}

	proxy := NewHTTPProxy(NewLogger().ToNowhere(), l, transport)
	proxy.Enable()
	defer proxy.Close()

	addr := l.Addr().String()
	_, port, _ := net.SplitHostPort(addr)

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	for _, test := range tests {
		var body io.Reader
		if test.method != "GET" && test.method != "HEAD" {
			body = strings.NewReader("test")
		}

		rq, err := http.NewRequest(test.method,
			"http://"+addr+test.path, body)
		if err != nil {
			t.Fatalf("%s %s: %s", test.method, test.path, err)
		}

		rq.Host = test.host + ":" + port

		rsp, err := client.Do(rq)
		if err != nil {
			t.Fatalf("%s %s (Host %s): %s",
				test.method, test.path, rq.Host, err)
		}

		data, _ := ioutil.ReadAll(rsp.Body)
		rsp.Body.Close()

		location := rsp.Header.Get("Location")

		switch {
		case rsp.StatusCode != test.status:
			t.Errorf("%s %s (Host %s): status %d, expected %d",
				test.method, test.path, test.host,
				rsp.StatusCode, test.status)

		case test.status == sent && test.method != "HEAD" &&
			!strings.Contains(string(data), ErrShutdown.Error()):
			t.Errorf("%s %s (Host %s): not forwarded to device",
				test.method, test.path, test.host)

		case test.status != sent &&
			location != "http://localhost:"+port+test.path:
			t.Errorf("%s %s (Host %s): redirected to %q",
				test.method, test.path, test.host, location)
		}
	}
}
