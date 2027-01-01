/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Tests for makemodel.go
 */

package main

import "testing"

func TestCUPSManufacturer(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"Hewlett-Packard", "HP"},
		{"hewlett-packard", "HP"},
		{"HEWLETT-PACKARD", "HP"},
		{"Lexmark International", "Lexmark"},
		{"lexmark international", "Lexmark"},
		{"Canon", "Canon"},
		{"EPSON", "EPSON"},
		{"", ""},
	}

	for _, tc := range tests {
		if got := CUPSManufacturer(tc.in); got != tc.want {
			t.Errorf("CUPSManufacturer(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMakeAndModel(t *testing.T) {
	tests := []struct {
		mfg  string
		mdl  string
		want string
	}{
		{"HP", "LaserJet 4000", "HP LaserJet 4000"},
		{"HP", "HP LaserJet 4000", "HP LaserJet 4000"},
		{"", "Generic Printer", "Generic Printer"},
		{"Canon", "", "Canon "},
		{"", "", ""},
		{"Brother", "My Brother HL-L2350DW", "Brother My Brother HL-L2350DW"},
	}

	for _, tc := range tests {
		if got := MakeAndModel(tc.mfg, tc.mdl); got != tc.want {
			t.Errorf("MakeAndModel(%q, %q) = %q, want %q", tc.mfg, tc.mdl, got, tc.want)
		}
	}
}
