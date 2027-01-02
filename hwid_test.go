/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2026 and up by Susmita Bhattacharya (sb2318@it.jgec.ac.in)
 * See LICENSE for license terms and conditions
 *
 * Tests for USB HWID pattern parsing and matching
 */

package main

import "testing"

// TestParseHWIDPattern verifies parsing of valid exact and wildcard HWID
// patterns as well as rejection of malformed inputs.
func TestParseHWIDPattern(t *testing.T) {
	valid := []struct {
		pattern string
		vid     uint16
		pid     uint16
		anypid  bool
	}{
		{"03f0:1234", 0x03f0, 0x1234, false},
		{"04A9:27D1", 0x04a9, 0x27d1, false},
		{"03f0:*", 0x03f0, 0, true},
		{"0000:0000", 0x0000, 0x0000, false},
		{"ffff:ffff", 0xffff, 0xffff, false},
	}

	for _, tt := range valid {
		got := ParseHWIDPattern(tt.pattern)
		if got == nil {
			t.Fatalf("ParseHWIDPattern(%q) = nil, want non-nil", tt.pattern)
		}
		if got.vid != tt.vid || got.pid != tt.pid || got.anypid != tt.anypid {
			t.Errorf("ParseHWIDPattern(%q) = %+v, want vid=%#x pid=%#x anypid=%v",
				tt.pattern, got, tt.vid, tt.pid, tt.anypid)
		}
	}

	invalid := []string{
		"",
		"03f:1234",
		"03f0:12345",
		"03f0-1234",
		"03f0/1234",
		"zzzz:1234",
		"03f0:gggg",
		"*:1234",
		" 03f0:1234",
		"03f0:1234 ",
		"03f0:**",
	}

	for _, pat := range invalid {
		if got := ParseHWIDPattern(pat); got != nil {
			t.Errorf("ParseHWIDPattern(%q) = %+v, want nil", pat, got)
		}
	}
}

// TestHWIDPatternMatch verifies VID/PID matching and match-weight
// prioritization for exact and wildcard HWID patterns.
func TestHWIDPatternMatch(t *testing.T) {
	exact := ParseHWIDPattern("03f0:1234")
	wild := ParseHWIDPattern("03f0:*")

	if got := exact.Match(0x03f0, 0x1234); got != 1000 {
		t.Errorf("exact.Match(0x03f0, 0x1234) = %d, want 1000", got)
	}
	if got := exact.Match(0x03f0, 0x9999); got != -1 {
		t.Errorf("exact.Match(0x03f0, 0x9999) = %d, want -1", got)
	}
	if got := wild.Match(0x03f0, 0x9999); got != 1 {
		t.Errorf("wild.Match(0x03f0, 0x9999) = %d, want 1", got)
	}
	if got := wild.Match(0x04a9, 0x1234); got != -1 {
		t.Errorf("wild.Match(0x04a9, 0x1234) = %d, want -1", got)
	}

	minPat := ParseHWIDPattern("0000:0000")
	maxPat := ParseHWIDPattern("ffff:ffff")
	if got := minPat.Match(0x0000, 0x0000); got != 1000 {
		t.Errorf("minPat.Match(0x0000, 0x0000) = %d, want 1000", got)
	}
	if got := maxPat.Match(0xffff, 0xffff); got != 1000 {
		t.Errorf("maxPat.Match(0xffff, 0xffff) = %d, want 1000", got)
	}
}
