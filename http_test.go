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
	"net/url"
	"os"
	"path/filepath"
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

	transport := NewTestingUsbTransport()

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
			!strings.Contains(string(data), ErrTesting.Error()):
			t.Errorf("%s %s (Host %s): not forwarded to device",
				test.method, test.path, test.host)

		case test.status != sent &&
			location != "http://localhost:"+port+test.path:
			t.Errorf("%s %s (Host %s): redirected to %q",
				test.method, test.path, test.host, location)
		}
	}
}

// TestHTTPRemoveHopByHopHeaders tests that httpRemoveHopByHopHeaders
// drops every hop-by-hop header, including Upgrade and the headers
// named in a repeated Connection header
func TestHTTPRemoveHopByHopHeaders(t *testing.T) {
	type testData struct {
		name    string      // Test name
		hdr     http.Header // Headers to filter
		removed []string    // Headers that must be gone
		kept    []string    // Headers that must survive
	}

	tests := []testData{
		{
			name: "options in a single Connection header",
			hdr: http.Header{
				"Connection":   {"close, X-Hop-1"},
				"X-Hop-1":      {"1"},
				"X-End-To-End": {"1"},
			},
			removed: []string{"Connection", "X-Hop-1"},
			kept:    []string{"X-End-To-End"},
		},
		{
			name: "options split across Connection headers",
			hdr: http.Header{
				"Connection":   {"close", "X-Hop-1, X-Hop-2"},
				"X-Hop-1":      {"1"},
				"X-Hop-2":      {"1"},
				"X-End-To-End": {"1"},
			},
			removed: []string{"Connection", "X-Hop-1", "X-Hop-2"},
			kept:    []string{"X-End-To-End"},
		},
		{
			name: "Upgrade is hop-by-hop",
			hdr: http.Header{
				"Upgrade":      {"websocket"},
				"X-End-To-End": {"1"},
			},
			removed: []string{"Upgrade"},
			kept:    []string{"X-End-To-End"},
		},
	}

	for _, test := range tests {
		httpRemoveHopByHopHeaders(test.hdr)

		for _, k := range test.removed {
			if _, found := test.hdr[k]; found {
				t.Errorf("%s: %s not removed", test.name, k)
			}
		}

		for _, k := range test.kept {
			if _, found := test.hdr[k]; !found {
				t.Errorf("%s: %s removed", test.name, k)
			}
		}
	}
}

// TestHTTPProxyUpgradeRejected tests that HTTPProxy rejects requests
// that ask for a protocol upgrade, including the requests that hide
// the Upgrade value behind an empty one
func TestHTTPProxyUpgradeRejected(t *testing.T) {
	type testData struct {
		name    string   // Test name
		upgrade []string // Upgrade header values
		reject  bool     // Request must be rejected
	}

	tests := []testData{
		{name: "no Upgrade", upgrade: nil, reject: false},
		{name: "empty Upgrade", upgrade: []string{""}, reject: false},
		{name: "Upgrade", upgrade: []string{"websocket"}, reject: true},
		{
			name:    "Upgrade behind an empty value",
			upgrade: []string{"", "websocket"},
			reject:  true,
		},
	}

	saved := Conf
	defer func() { Conf = saved }()
	Conf.ConfAuthUID = nil // Everything is allowed

	transport := NewTestingUsbTransport()

	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %s", err)
	}

	proxy := NewHTTPProxy(NewLogger().ToNowhere(), l, transport)
	proxy.Enable()
	defer proxy.Close()

	addr := l.Addr().String()
	_, port, _ := net.SplitHostPort(addr)

	client := &http.Client{}

	for _, test := range tests {
		rq, err := http.NewRequest("GET", "http://"+addr+"/", nil)
		if err != nil {
			t.Fatalf("%s: %s", test.name, err)
		}

		rq.Host = "localhost:" + port
		if test.upgrade != nil {
			rq.Header["Upgrade"] = test.upgrade
		}

		rsp, err := client.Do(rq)
		if err != nil {
			t.Fatalf("%s: %s", test.name, err)
		}

		data, _ := ioutil.ReadAll(rsp.Body)
		rsp.Body.Close()

		rejected := strings.Contains(string(data),
			"Protocol upgrade is not implemented")

		if rejected != test.reject {
			t.Errorf("%s: rejected %v, expected %v (%q)",
				test.name, rejected, test.reject,
				strings.TrimSpace(string(data)))
		}
	}
}

// TestHTTPRedactedURL tests that httpRedactedURL hides credentials and
// parameter values, preserves everything else and doesn't modify its
// argument
func TestHTTPRedactedURL(t *testing.T) {
	type testData struct {
		in  string // Input URL
		out string // Expected output
	}

	tests := []testData{
		// Nothing to redact
		{"/", "/"},
		{"*", "*"},
		{"/a%20b/%2F/c", "/a%20b/%2F/c"},
		{"/page?", "/page?"},
		{"/page?name", "/page?name"},
		{"/page?a=&b&&=", "/page?a=&b&&="},
		{"http://localhost:60000/page", "http://localhost:60000/page"},
		{"/page#top", "/page#top"},

		// Parameter values
		{"/page?a=secret", "/page?a=[REDACTED]"},
		{
			"/page?z=secret&%61b=secret&z=secret&a",
			"/page?z=[REDACTED]&%61b=[REDACTED]&z=[REDACTED]&a",
		},
		{"/page?a=secret#top", "/page?a=[REDACTED]#top"},
		{"/page?=secret", "/page?=[REDACTED]"},
		{"/page?a=secret=secret==", "/page?a=[REDACTED]"},
		{"/page?a=secret;b=secret", "/page?a=[REDACTED]"},
		{"/page?a=secret?b=secret", "/page?a=[REDACTED]"},
		{"/page??a=secret", "/page??a=[REDACTED]"},
		{"/page?a=%zzsecret&%=secret", "/page?a=[REDACTED]&%=[REDACTED]"},

		// User name and password. Note, url.URL escapes brackets here
		{"http://user@host/", "http://%5BREDACTED%5D@host/"},
		{
			"http://user:secret@host/page?a=secret",
			"http://%5BREDACTED%5D@host/page?a=[REDACTED]",
		},
	}

	for _, test := range tests {
		u, err := url.Parse(test.in)
		if err != nil {
			t.Fatalf("%q: %s", test.in, err)
		}

		out := httpRedactedURL(u).String()
		if out != test.out {
			t.Errorf("%q:\nexpected: %q\npresent:  %q",
				test.in, test.out, out)
		}

		if u.String() != test.in {
			t.Errorf("%q: source modified: %q", test.in, u)
		}
	}

	if u := httpRedactedURL(nil); u != nil {
		t.Errorf("nil: unexpected output: %q", u)
	}
}

// TestHTTPLogRedactedURL tests that parameter values don't reach the
// log on any way of the request through the HTTPProxy, and logging
// doesn't modify the request
func TestHTTPLogRedactedURL(t *testing.T) {
	saved := Conf
	defer func() { Conf = saved }()
	Conf.ConfAuthUID = nil // Everything is allowed

	dir, err := ioutil.TempDir("", "ipp-usb-test")
	if err != nil {
		t.Fatalf("ioutil.TempDir: %s", err)
	}
	defer os.RemoveAll(dir)

	file := filepath.Join(dir, "test.log")
	log := NewLogger().ToFile(file).SetLevels(LogAll)
	defer log.Close()

	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %s", err)
	}

	proxy := NewHTTPProxy(log, l, NewTestingUsbTransport())
	proxy.Enable()
	defer proxy.Close()

	addr := l.Addr().String()
	_, port, _ := net.SplitHostPort(addr)

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// The first request is sent to device, the second is redirected
	const path = "/login?user=secret&password=secret"
	for _, host := range []string{"localhost", "127.0.0.1"} {
		rq, err := http.NewRequest("GET", "http://"+addr+path, nil)
		if err != nil {
			t.Fatalf("%s: %s", host, err)
		}

		rq.Host = host + ":" + port

		rsp, err := client.Do(rq)
		if err != nil {
			t.Fatalf("%s: %s", host, err)
		}
		rsp.Body.Close()

		location := rsp.Header.Get("Location")
		if host != "localhost" &&
			location != "http://localhost:"+port+path {
			t.Errorf("%s: redirected to %q", host, location)
		}
	}

	// Response needs a real device, so log it directly
	rq, err := http.NewRequest("GET", "http://localhost"+path, nil)
	if err != nil {
		t.Fatalf("http.NewRequest: %s", err)
	}

	log.Begin().
		HTTPRequest(LogTraceHTTP, '>', 2, rq).
		HTTPRspStatus(LogDebug, '<', 2, rq,
			&http.Response{Status: "200 OK"}).
		Commit()

	if s := rq.URL.String(); s != "http://localhost"+path {
		t.Errorf("request modified by logging: %q", s)
	}

	// Check the log
	data, err := ioutil.ReadFile(file)
	if err != nil {
		t.Fatalf("ioutil.ReadFile: %s", err)
	}

	text := string(data)
	if strings.Contains(text, "secret") {
		t.Errorf("parameter values found in the log:\n%s", text)
	}

	const redacted = "/login?user=[REDACTED]&password=[REDACTED]"
	for _, s := range []string{
		"(HTTP GET " + redacted + ")",
		"]: GET http://localhost:" + port + redacted,
		"  GET " + redacted + " HTTP/1.1",
		"redirected to http://localhost:" + port + redacted,
		"]: GET http://localhost" + redacted + " - 200 OK",
	} {
		if !strings.Contains(text, s) {
			t.Errorf("%q not found in the log:\n%s", s, text)
		}
	}
}
