/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Tests for the program configuration
 */

package main

import (
	"testing"
)

// TestConfMatchName tests confMatchName
func TestConfMatchName(t *testing.T) {
	testData := []struct {
		name, pattern string
		match         bool
	}{
		// Exact match
		{"network", "network", true},
		{"auth uid", "auth uid", true},
		{"max-file-size", "max-file-size", true},

		// Letter case matters
		{"Network", "network", false},
		{"Auth UID", "auth uid", false},
		{"AUTH UID", "auth uid", false},
		{"Max-File-Size", "max-file-size", false},

		// Amount of space between the words doesn't matter,
		// leading and trailing space is ignored
		{"auth  uid", "auth uid", true},
		{"  auth\tuid  ", "auth uid", true},

		// Space in the pattern still has to be matched by space
		{"authuid", "auth uid", false},

		// A name that only shares a prefix with the pattern,
		// in either direction, is not a match
		{"auth", "auth uid", false},
		{"auth uid rules", "auth uid", false},
		{"net", "network", false},
		{"networking", "network", false},
		{"", "network", false},

		// Different names
		{"logging", "network", false},
	}

	for _, data := range testData {
		match := confMatchName(data.name, data.pattern)
		if match != data.match {
			t.Errorf("confMatchName(%q,%q): expected %v got %v",
				data.name, data.pattern, data.match, match)
		}
	}
}
