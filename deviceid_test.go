/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2026 and up by Susmita Bhattacharya (sb2318@it.jgec.ac.in)
 * See LICENSE for license terms and conditions
 *
 * Tests for IEEE-1284 Device ID parsing
 */

package main

import (
	"reflect"
	"testing"
)

// TestDeviceIDParse verifies parsing of IEEE-1284 Device ID strings,
// including whitespace, empty segments, missing colons, and multi-values.
func TestDeviceIDParse(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantRecs []DeviceIDRecord
	}{
		{
			name:  "standard HP IEEE-1284 string",
			input: "MFG:Hewlett-Packard;CMD:PJL,POSTSCRIPT;MDL:HP LaserJet 4000;CLS:PRINTER;SERN:CN123456;",
			wantRecs: []DeviceIDRecord{
				{Key: "MFG", RawData: "Hewlett-Packard", Values: []string{"Hewlett-Packard"}},
				{Key: "CMD", RawData: "PJL,POSTSCRIPT", Values: []string{"PJL", "POSTSCRIPT"}},
				{Key: "MDL", RawData: "HP LaserJet 4000", Values: []string{"HP LaserJet 4000"}},
				{Key: "CLS", RawData: "PRINTER", Values: []string{"PRINTER"}},
				{Key: "SERN", RawData: "CN123456", Values: []string{"CN123456"}},
			},
		},
		{
			name:  "extra whitespace and empty semicolon segments",
			input: "  MFG : HP ; ; MDL: LaserJet ; ",
			wantRecs: []DeviceIDRecord{
				{Key: "MFG", RawData: "HP", Values: []string{"HP"}},
				{Key: "MDL", RawData: "LaserJet", Values: []string{"LaserJet"}},
			},
		},
		{
			name:  "key without colon",
			input: "PRINTER;MFG:Canon;",
			wantRecs: []DeviceIDRecord{
				{Key: "PRINTER", RawData: "", Values: []string{""}},
				{Key: "MFG", RawData: "Canon", Values: []string{"Canon"}},
			},
		},
		{
			name:  "colon inside value",
			input: "DES:HP Color LaserJet: Pro;",
			wantRecs: []DeviceIDRecord{
				{Key: "DES", RawData: "HP Color LaserJet: Pro", Values: []string{"HP Color LaserJet: Pro"}},
			},
		},
		{
			name:  "comma-separated values with whitespace",
			input: "CMD:PJL, POSTSCRIPT, PDF;",
			wantRecs: []DeviceIDRecord{
				{Key: "CMD", RawData: "PJL, POSTSCRIPT, PDF", Values: []string{"PJL", "POSTSCRIPT", "PDF"}},
			},
		},
		{
			name:     "empty input string",
			input:    "",
			wantRecs: []DeviceIDRecord{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DeviceIDParse(tt.input)
			if got == nil {
				t.Fatalf("DeviceIDParse(%q) returned nil", tt.input)
			}
			if got.RawData != tt.input {
				t.Errorf("RawData = %q, want %q", got.RawData, tt.input)
			}
			if !reflect.DeepEqual(got.Records, tt.wantRecs) {
				t.Errorf("Records = %#v, want %#v", got.Records, tt.wantRecs)
			}
		})
	}
}

// TestDeviceIDLookup verifies case-insensitive key lookups and missing-key
// handling on a parsed DeviceID.
func TestDeviceIDLookup(t *testing.T) {
	devid := DeviceIDParse("MFG:Epson;MDL:ET-2750;SERN:ABC123;MFG:Duplicate;")

	if rec := devid.Get("mfg"); rec == nil || rec.RawData != "Epson" {
		t.Errorf("Get(\"mfg\") = %#v, want RawData \"Epson\"", rec)
	}
	if got := devid.GetString("mdl"); got != "ET-2750" {
		t.Errorf("GetString(\"mdl\") = %q, want %q", got, "ET-2750")
	}
	if rec := devid.Get("NONEXISTENT"); rec != nil {
		t.Errorf("Get(\"NONEXISTENT\") = %#v, want nil", rec)
	}
	if got := devid.GetString("NONEXISTENT"); got != "" {
		t.Errorf("GetString(\"NONEXISTENT\") = %q, want \"\"", got)
	}
	if got := devid.Manufacturer(); got != "Epson" {
		t.Errorf("Manufacturer() = %q, want %q", got, "Epson")
	}
	if got := devid.Model(); got != "ET-2750" {
		t.Errorf("Model() = %q, want %q", got, "ET-2750")
	}

	// Long-form MANUFACTURER and MODEL keys
	longID := DeviceIDParse("MANUFACTURER:Brother;MODEL:HL-L2350DW;SERN:U64964;")
	if got := longID.Manufacturer(); got != "Brother" {
		t.Errorf("long-form Manufacturer() = %q, want %q", got, "Brother")
	}
	if got := longID.Model(); got != "HL-L2350DW" {
		t.Errorf("long-form Model() = %q, want %q", got, "HL-L2350DW")
	}
	if got := longID.GetString("SERN"); got != "U64964" {
		t.Errorf("GetString(\"SERN\") = %q, want %q", got, "U64964")
	}
}
