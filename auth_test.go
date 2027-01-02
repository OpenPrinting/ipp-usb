/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Tests for UID authentication
 */

package main

import (
	"net"
	"net/http"
	"testing"
)

// TestAuthUIDrequiresUID tests authUIDrequiresUID
func TestAuthUIDrequiresUID(t *testing.T) {
	type testData struct {
		name  string
		rules []*AuthUIDRule
		need  bool
	}

	tests := []testData{
		{
			name:  "not configured",
			rules: nil,
			need:  false,
		},
		{
			name: "wildcards only",
			rules: []*AuthUIDRule{
				{Name: "*", Allowed: AuthOpsAll},
				{Name: "@*", Allowed: AuthOpsPrint},
			},
			need: false,
		},
		{
			// Default ipp-usb.conf: admin rules apply to the
			// control socket only, so HTTP doesn't need the UID
			name: "default config",
			rules: []*AuthUIDRule{
				{Name: "*", Allowed: AuthOpsAll},
				{Name: "root", Allowed: AuthOpsAdmin},
				{Name: "@lpadmin", Allowed: AuthOpsAdmin},
			},
			need: false,
		},
		{
			name: "user rule for HTTP operation",
			rules: []*AuthUIDRule{
				{Name: "alice", Allowed: AuthOpsScan},
			},
			need: true,
		},
		{
			name: "group rule for HTTP operation",
			rules: []*AuthUIDRule{
				{Name: "*", Allowed: AuthOpsPrint},
				{Name: "@lpadmin", Allowed: AuthOpsConfig},
			},
			need: true,
		},
		{
			name: "admin combined with HTTP operation",
			rules: []*AuthUIDRule{
				{Name: "root", Allowed: AuthOpsAdmin | AuthOpsConfig},
			},
			need: true,
		},
	}

	saved := Conf
	defer func() { Conf = saved }()

	// The shipped ipp-usb.conf must not require the client UID for
	// HTTP requests (it can't be obtained under snap confinement)
	if err := confLoadInternal("ipp-usb.conf"); err != nil {
		t.Fatalf("ipp-usb.conf: %s", err)
	}
	if Conf.ConfAuthUID == nil {
		t.Fatalf("ipp-usb.conf: no [auth uid] rules loaded")
	}
	if authUIDrequiresUID() {
		t.Errorf("ipp-usb.conf: authUIDrequiresUID() = true, expected false")
	}

	for _, test := range tests {
		Conf.ConfAuthUID = test.rules
		need := authUIDrequiresUID()
		if need != test.need {
			t.Errorf("%s: authUIDrequiresUID() = %v, expected %v",
				test.name, need, test.need)
		}
	}
}

// TestAuthHTTPRequestOperation tests the operation, guessed by
// AuthHTTPRequest from the URL path
func TestAuthHTTPRequestOperation(t *testing.T) {
	type testData struct {
		method  string  // Request method
		path    string  // Request URL path
		allowed AuthOps // Allowed operations
		status  int     // Expected HTTP status
	}

	tests := []testData{
		// Plain paths
		{"GET", "/eSCL", AuthOpsScan, http.StatusOK},
		{"GET", "/eSCL/", AuthOpsScan, http.StatusOK},
		{"GET", "/eSCL/ScannerCapabilities", AuthOpsScan, http.StatusOK},
		{"POST", "/ipp/print", AuthOpsPrint, http.StatusOK},
		{"POST", "/ipp/faxout", AuthOpsFax, http.StatusOK},
		{"GET", "/index.html", AuthOpsConfig, http.StatusOK},

		// The prefix must end at the path segment boundary
		{"GET", "/eSCLx", AuthOpsScan, http.StatusForbidden},
		{"GET", "/eSCLx", AuthOpsConfig, http.StatusOK},
		{"POST", "/ipp/printout", AuthOpsPrint, http.StatusForbidden},
		{"POST", "/ipp/printout", AuthOpsConfig, http.StatusOK},

		// Dot-segments must not change the operation
		{"GET", "/eSCL/../index.html", AuthOpsScan, http.StatusForbidden},
		{"GET", "/eSCL/../index.html", AuthOpsConfig, http.StatusOK},
		{"GET", "/eSCL/./../index.html", AuthOpsScan, http.StatusForbidden},
		{"GET", "/eSCL/..", AuthOpsScan, http.StatusForbidden},
		{"POST", "/ipp/print/../faxout", AuthOpsPrint, http.StatusForbidden},
		{"POST", "/ipp/print/../faxout", AuthOpsFax, http.StatusOK},
		{"GET", "/eSCL/./ScannerCapabilities", AuthOpsScan, http.StatusOK},

		// ".." is only a dot-segment on its own
		{"GET", "/eSCL/..x/ScannerCapabilities", AuthOpsScan,
			http.StatusOK},
	}

	saved := Conf
	defer func() { Conf = saved }()

	log := NewLogger().ToNowhere()
	client := &net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 12345}
	server := &net.TCPAddr{IP: net.ParseIP("192.0.2.2"), Port: 60000}

	for _, test := range tests {
		// The connection is not local, so the client UID is
		// not needed and the "*" rule applies
		Conf.ConfAuthUID = []*AuthUIDRule{
			{Name: "*", Allowed: test.allowed},
		}

		rq, err := http.NewRequest(test.method,
			"http://localhost:60000"+test.path, nil)
		if err != nil {
			t.Fatalf("%s %s: %s", test.method, test.path, err)
		}

		status, _ := AuthHTTPRequest(log, client, server, rq)
		if status != test.status {
			t.Errorf("%s %s (allowed %s): status %d, expected %d",
				test.method, test.path, test.allowed,
				status, test.status)
		}
	}
}

// TestAuthUIDEmptyRuleList tests that an [auth uid] record that lists
// no users and groups is rejected. Otherwise an empty list would
// disable authentication instead of denying access, because AuthUID
// allows everything to everybody when no rules are loaded
func TestAuthUIDEmptyRuleList(t *testing.T) {
	type testData struct {
		name  string  // Test name
		key   string  // Record key (list of operations)
		value string  // Record value (list of users and groups)
		fail  bool    // Record expected to be rejected
		count int     // Expected count of loaded rules
		allow AuthOps // Expected AuthUID answer for unknown UID
	}

	tests := []testData{
		{
			name:  "empty list of users",
			key:   "all",
			value: "",
			fail:  true,
		},
		{
			name:  "group name is missed",
			key:   "all",
			value: "@",
			fail:  true,
		},
		{
			name:  "separators only",
			key:   "all",
			value: ",,",
			fail:  true,
		},
		{
			name:  "everybody is allowed",
			key:   "all",
			value: "*",
			count: 1,
			allow: AuthOpsAll,
		},
		{
			name:  "named user is allowed",
			key:   "scan",
			value: "alice",
			count: 1,
			allow: AuthOpsNone,
		},
	}

	saved := Conf
	defer func() { Conf = saved }()

	for _, test := range tests {
		rec := &IniRecord{
			Section: "auth uid",
			Key:     test.key,
			Value:   test.value,
			Type:    IniRecordKeyVal,
		}

		var rules []*AuthUIDRule
		err := rec.LoadAuthUIDRules(&rules)

		if test.fail {
			if err == nil {
				t.Errorf("%s: no error, expected one",
					test.name)
			}
			continue
		}

		if err != nil {
			t.Errorf("%s: %s", test.name, err)
			continue
		}

		if len(rules) != test.count {
			t.Errorf("%s: %d rules loaded, expected %d",
				test.name, len(rules), test.count)
			continue
		}

		Conf.ConfAuthUID = rules

		info, err := AuthUIDinfoLookup(-1)
		if err != nil {
			t.Errorf("%s: %s", test.name, err)
			continue
		}

		if allow := AuthUID(info); allow != test.allow {
			t.Errorf("%s: allowed %s, expected %s",
				test.name, allow, test.allow)
		}
	}
}
