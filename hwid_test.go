/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Tests for hwid.go
 */

package main

import "testing"

func TestParseHWIDPattern(t *testing.T) {
	valid := []struct {
		pattern string
		vid     uint16
		pid     uint16
		anypid  bool
	}{
		{"03f0:1234", 0x03f0, 0x1234, false},
		{"03F0:ABCD", 0x03f0, 0xabcd, false},
		{"0000:0000", 0x0000, 0x0000, false},
		{"ffff:ffff", 0xffff, 0xffff, false},
		{"04a9:*", 0x04a9, 0x0000, true},
	}

	for _, tc := range valid {
		p := ParseHWIDPattern(tc.pattern)
		if p == nil {
			t.Fatalf("ParseHWIDPattern(%q) returned nil", tc.pattern)
		}
		if p.vid != tc.vid || p.pid != tc.pid || p.anypid != tc.anypid {
			t.Errorf("ParseHWIDPattern(%q) = %+v, want vid=%#x pid=%#x anypid=%v",
				tc.pattern, p, tc.vid, tc.pid, tc.anypid)
		}
	}

	invalid := []string{
		"",
		"03f0",
		"03f0:123",
		"03f0:12345",
		"03f:1234",
		"03f0-1234",
		"03fz:1234",
		"03f0:123g",
		"*:1234",
		"****:*",
		"03f0:**",
		" 03f0:1234",
		"03f0:1234 ",
	}

	for _, pat := range invalid {
		if p := ParseHWIDPattern(pat); p != nil {
			t.Errorf("ParseHWIDPattern(%q) = %+v, want nil", pat, p)
		}
	}
}

func TestHWIDPatternMatch(t *testing.T) {
	exact := ParseHWIDPattern("03f0:1234")
	wildcard := ParseHWIDPattern("03f0:*")

	if got := exact.Match(0x03f0, 0x1234); got <= wildcard.Match(0x03f0, 0x1234) {
		t.Errorf("exact match weight (%d) should exceed wildcard match weight (%d)",
			got, wildcard.Match(0x03f0, 0x1234))
	}
	if got := exact.Match(0x03f0, 0x9999); got != -1 {
		t.Errorf("exact mismatch = %d, want -1", got)
	}
	if got := wildcard.Match(0x03f0, 0x9999); got != 1 {
		t.Errorf("wildcard match = %d, want 1", got)
	}
	if got := wildcard.Match(0x04a9, 0x1234); got != -1 {
		t.Errorf("wildcard VID mismatch = %d, want -1", got)
	}
}
