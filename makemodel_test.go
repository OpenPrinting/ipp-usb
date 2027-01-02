/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2026 and up by Susmita Bhattacharya (sb2318@it.jgec.ac.in)
 * See LICENSE for license terms and conditions
 *
 * Tests for make and model normalization
 */

package main

import "testing"

// TestCUPSManufacturer verifies case-insensitive CUPS manufacturer alias
// normalization and pass-through for unaliased or empty names.
func TestCUPSManufacturer(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Hewlett-Packard", "HP"},
		{"hewlett-packard", "HP"},
		{"HEWLETT-PACKARD", "HP"},
		{"Lexmark International", "Lexmark"},
		{"lexmark international", "Lexmark"},
		{"Canon", "Canon"},
		{"", ""},
	}

	for _, tt := range tests {
		if got := CUPSManufacturer(tt.input); got != tt.want {
			t.Errorf("CUPSManufacturer(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

// TestMakeAndModel verifies combining manufacturer and model names
// without duplicating an existing manufacturer prefix.
func TestMakeAndModel(t *testing.T) {
	tests := []struct {
		mfg  string
		mdl  string
		want string
	}{
		{"HP", "HP LaserJet M426fdn", "HP LaserJet M426fdn"},
		{"HP", "LaserJet M426fdn", "HP LaserJet M426fdn"},
		{"", "LaserJet M426fdn", "LaserJet M426fdn"},
		{"Canon", "", "Canon"},
		{"", "", ""},
		{"Epson", "Epson ET-2750", "Epson ET-2750"},
		{"HP", "Color HP LaserJet", "HP Color HP LaserJet"},
	}

	for _, tt := range tests {
		if got := MakeAndModel(tt.mfg, tt.mdl); got != tt.want {
			t.Errorf("MakeAndModel(%q, %q) = %q, want %q", tt.mfg, tt.mdl, got, tt.want)
		}
	}
}
