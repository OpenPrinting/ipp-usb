/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * HTTP proxy
 */

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
)

var (
	httpSessionID int32
)

// HTTPProxy represents HTTP protocol proxy backed by the
// specified http.RoundTripper. It implements http.Handler
// interface
type HTTPProxy struct {
	log       *Logger       // Logger instance
	server    *http.Server  // HTTP server
	enabled   int32         // If not 0, proxy can handle incoming requests
	transport *UsbTransport // Transport for outgoing requests
	closeWait chan struct{} // Closed at server close
}

// NewHTTPProxy creates new HTTP proxy
func NewHTTPProxy(logger *Logger,
	listener net.Listener, transport *UsbTransport) *HTTPProxy {

	proxy := &HTTPProxy{
		log:       logger,
		transport: transport,
		closeWait: make(chan struct{}),
	}

	proxy.server = &http.Server{
		Handler:     proxy,
		ErrorLog:    log.New(logger.LineWriter(LogError, '!'), "", 0),
		IdleTimeout: HTTPConnectionIdleTimeout,
		ConnState: func(conn net.Conn, state http.ConnState) {
			if c, ok := conn.(*noStaleConn); ok {
				switch state {
				case http.StateIdle:
					c.SetIdle(true)
				case http.StateActive:
					c.SetIdle(false)
				}
			}
		},
	}

	listener = newNoStaleListener(listener, HTTPConnectionStaleTimeout)

	go func() {
		proxy.server.Serve(listener)
		close(proxy.closeWait)
	}()

	return proxy
}

// Close the proxy
func (proxy *HTTPProxy) Close() {
	proxy.server.Close()
	<-proxy.closeWait
}

// Enable indicates that initialization is completed and
// incoming requests can be handled
func (proxy *HTTPProxy) Enable() {
	atomic.StoreInt32(&proxy.enabled, 1)
}

// Handle HTTP request
func (proxy *HTTPProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Catch panics to log
	defer func() {
		v := recover()
		if v != nil {
			Log.Panic(v)
		}
	}()

	session := int(atomic.AddInt32(&httpSessionID, 1)-1) % 1000

	// Perform sanity checking
	if atomic.LoadInt32(&proxy.enabled) == 0 {
		proxy.httpError(session, w, r, http.StatusServiceUnavailable,
			errors.New("ipp-usb is not ready for this device"))
		return
	}

	if r.Method == "CONNECT" {
		proxy.httpError(session, w, r, http.StatusMethodNotAllowed,
			errors.New("CONNECT not allowed"))
		return
	}

	if httpHasUpgrade(r.Header) {
		proxy.httpError(session, w, r, http.StatusServiceUnavailable,
			errors.New("Protocol upgrade is not implemented"))
		return
	}

	if r.URL.IsAbs() {
		proxy.httpError(session, w, r, http.StatusServiceUnavailable,
			errors.New("Absolute URL not allowed"))
		return
	}

	// Obtain request's client and server addresses
	var clientAddr, serverAddr *net.TCPAddr

	clientAddr, err := net.ResolveTCPAddr("tcp", r.RemoteAddr)
	if err != nil {
		proxy.httpError(session, w, r, http.StatusInternalServerError,
			errors.New("Unable to get client address for request"))
		return
	}

	if v := r.Context().Value(http.LocalAddrContextKey); v != nil {
		if v != nil {
			serverAddr, _ = v.(*net.TCPAddr)
		}
	}

	if serverAddr == nil {
		proxy.httpError(session, w, r, http.StatusInternalServerError,
			errors.New("Unable to get server address for request"))
		return
	}

	// Authenticate
	if status, err := AuthHTTPRequest(proxy.log,
		clientAddr, serverAddr, r); err != nil {
		proxy.httpError(session, w, r, status, err)
		return
	}

	// Adjust request headers
	httpRemoveHopByHopHeaders(r.Header)

	if r.Host == "" {
		if serverAddr.IP.IsLoopback() {
			r.Host = fmt.Sprintf("localhost:%d", serverAddr.Port)
		} else {
			r.Host = serverAddr.String()
		}
	}

	r.URL.Scheme = "http"
	r.URL.Host = r.Host

	// If request is ordered to the loopback address, and r.Host is not
	// "localhost" or "localhost:port", redirect request to the localhost
	//
	// Note, IPP over USB specification requires Host: to be always
	// "localhost" or "localhost:port". Although most of the printers
	// accept any syntactically correct Host: header, some of the OKI
	// printers doesn't, and reject requests that violate this rule
	//
	// This redirection fixes compatibility with these printers for
	// clients that follow redirects (i.e., web browser and sane-airscan;
	// CUPS unfortunately doesn't follow redirects)
	//
	// It is done for all methods, not only GET and HEAD, because it
	// also protects against DNS rebinding: a web page that resolves
	// its own domain name to the loopback address sends its domain
	// name in the Host: header, and redirect to the localhost makes
	// the request cross-origin, so the page can't read the response
	//
	// POST is redirected with 308, so the client repeats the request
	// with the same method and body (with 302, POST becomes GET)
	if serverAddr.IP.IsLoopback() {
		host := strings.ToLower(r.Host)
		if host != "localhost" &&
			!strings.HasPrefix(host, "localhost:") {

			url := *r.URL
			url.Host = fmt.Sprintf("localhost:%d", serverAddr.Port)

			status := http.StatusFound
			if r.Method != "GET" && r.Method != "HEAD" {
				status = http.StatusPermanentRedirect
			}

			proxy.httpRedirect(session, w, r, status, &url)
			return
		}
	}

	// Send request and obtain response status and header
	resp, err := proxy.transport.RoundTripWithSession(session, r)
	if err != nil {
		proxy.httpError(session, w, r, http.StatusServiceUnavailable, err)
		return
	}

	httpRemoveHopByHopHeaders(resp.Header)
	httpCopyHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)

	// Obtain response body, if any
	_, err = io.Copy(w, resp.Body)

	if err != nil {
		proxy.log.HTTPError('!', session, "%s", err)
	}

	resp.Body.Close()
}

// Reject request with a error
func (proxy *HTTPProxy) httpError(session int, w http.ResponseWriter, r *http.Request,
	status int, err error) {

	proxy.log.Begin().
		HTTPRqParams(LogDebug, '>', session, r).
		HTTPRequest(LogTraceHTTP, '>', session, r).
		Commit()

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	httpNoCache(w)
	w.WriteHeader(status)

	w.Write([]byte(err.Error()))
	w.Write([]byte("\n"))

	if err != context.Canceled {
		proxy.log.HTTPError('!', session, "%s", err.Error())
	} else {
		proxy.log.HTTPDebug(' ', session, "request canceled by impatient client")
	}
}

// Respond to request with the HTTP redirect
func (proxy *HTTPProxy) httpRedirect(session int, w http.ResponseWriter, r *http.Request,
	status int, location *url.URL) {

	proxy.log.Begin().
		HTTPRqParams(LogDebug, '>', session, r).
		HTTPRequest(LogTraceHTTP, '>', session, r).
		Commit()

	w.Header().Set("Location", location.String())
	w.WriteHeader(status)

	proxy.log.HTTPDebug(' ', session, "redirected to %s",
		httpRedactedURL(location))
}

// Set response headers to disable cacheing
func httpNoCache(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
}

// httpHasUpgrade reports if the header set asks for a protocol upgrade.
//
// Upgrade is a comma-separated list and may be split across several
// header lines, so all of them have to be inspected: http.Header.Get
// returns the first line only, and that one can be empty.
func httpHasUpgrade(hdr http.Header) bool {
	for _, v := range hdr["Upgrade"] {
		if strings.TrimSpace(v) != "" {
			return true
		}
	}

	return false
}

// Remove HTTP hop-by-hop headers, RFC 7230, section 6.1
func httpRemoveHopByHopHeaders(hdr http.Header) {
	// Connection is a comma-separated list and may be split across
	// several header lines, each of them naming hop-by-hop headers
	for _, c := range hdr["Connection"] {
		for _, f := range strings.Split(c, ",") {
			if f = strings.TrimSpace(f); f != "" {
				hdr.Del(f)
			}
		}
	}

	for _, c := range []string{"Connection", "Keep-Alive",
		"Proxy-Authenticate", "Proxy-Connection",
		"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding",
		"Upgrade"} {
		hdr.Del(c)
	}
}

// Copy HTTP headers
func httpCopyHeaders(dst, src http.Header) {
	for k, v := range src {
		dst[k] = v
	}
}

// httpRedactedHeader returns a copy of src with sensitive headers redacted
// for safe logging.
//
// The returned map is newly allocated, so adding, deleting, or replacing
// headers via standard http.Header methods does not affect src. However,
// underlying value slices for non-redacted headers are shared with src and
// must not be modified in place.
func httpRedactedHeader(src http.Header) http.Header {
	if src == nil {
		return nil
	}

	dst := make(http.Header, len(src))
	for k, vv := range src {
		// Normalize key casing to catch non-canonical entries
		// like "authorization".
		switch http.CanonicalHeaderKey(k) {
		case "Authorization",
			"Proxy-Authorization",
			"Cookie",
			"Set-Cookie",
			"X-Csrf-Token",
			"X-Xsrf-Token":
			dst[k] = []string{"[REDACTED]"}
		default:
			dst[k] = vv
		}
	}

	return dst
}

// httpRedactedURL returns a copy of src with user name, password and
// values of the query parameters redacted for safe logging.
//
// Path and parameter names are preserved, in their original order and
// spelling. The query is not decoded, so it doesn't need to be valid.
// Only '&' separates parameters: ';' may be a part of the value.
func httpRedactedURL(src *url.URL) *url.URL {
	if src == nil {
		return nil
	}

	dst := *src
	if dst.User != nil {
		dst.User = url.User("[REDACTED]")
	}

	params := strings.Split(dst.RawQuery, "&")
	for i, param := range params {
		eq := strings.IndexByte(param, '=')
		if eq >= 0 && param[eq+1:] != "" {
			params[i] = param[:eq+1] + "[REDACTED]"
		}
	}
	dst.RawQuery = strings.Join(params, "&")

	return &dst
}
