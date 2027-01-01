/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Tests for deviceid.go
 */

package main

import (
	"reflect"
	"testing"
)

func TestDeviceIDParseAndAccessors(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantMfg   string
		wantModel string
		wantCmd   []string
		wantSN    string
	}{
		{
			name:      "hp_standard",
			input:     "MFG:Hewlett-Packard;CMD:PJL,POSTSCRIPT;MDL:HP LaserJet 4000;CLS:PRINTER;SN:CN12345;",
			wantMfg:   "Hewlett-Packard",
			wantModel: "HP LaserJet 4000",
			wantCmd:   []string{"PJL", "POSTSCRIPT"},
			wantSN:    "CN12345",
		},
		{
			name:      "canon_long_keys",
			input:     "MANUFACTURER:Canon;MODEL:iR-ADV C3530;COMMAND SET:PDF, UFR2, PS;SERIALNUMBER:ABC9876;",
			wantMfg:   "Canon",
			wantModel: "iR-ADV C3530",
			wantCmd:   []string{"PDF", "UFR2", "PS"},
			wantSN:    "ABC9876",
		},
		{
			name:      "epson_extra_whitespace_and_empty_segments",
			input:     " ; MFG : EPSON ; ; MDL : ET-2850 ; CMD : ESCPL2 , BDC ; SERN : X99Y88 ; ; ",
			wantMfg:   "EPSON",
			wantModel: "ET-2850",
			wantCmd:   []string{"ESCPL2", "BDC"},
			wantSN:    "X99Y88",
		},
		{
			name:      "empty_input",
			input:     "",
			wantMfg:   "",
			wantModel: "",
			wantCmd:   nil,
			wantSN:    "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			devid := DeviceIDParse(tc.input)
			if devid.RawData != tc.input {
				t.Errorf("RawData = %q, want %q", devid.RawData, tc.input)
			}
			if got := devid.Manufacturer(); got != tc.wantMfg {
				t.Errorf("Manufacturer() = %q, want %q", got, tc.wantMfg)
			}
			if got := devid.Model(); got != tc.wantModel {
				t.Errorf("Model() = %q, want %q", got, tc.wantModel)
			}
			if got := devid.CommandSet(); !reflect.DeepEqual(got, tc.wantCmd) {
				t.Errorf("CommandSet() = %#v, want %#v", got, tc.wantCmd)
			}
			if got := devid.SerialNumber(); got != tc.wantSN {
				t.Errorf("SerialNumber() = %q, want %q", got, tc.wantSN)
			}
		})
	}
}

func TestDeviceIDEdgeCases(t *testing.T) {
	devid := DeviceIDParse("mfg:HP;DES:Laser:Jet:Pro;NOCOLON;:emptykey;MFG:Duplicate;")

	if got := devid.Get("MFG"); got == nil || got.RawData != "HP" {
		t.Errorf("case-insensitive Get(MFG) = %#v, want RawData \"HP\"", got)
	}
	if got := devid.GetString("des"); got != "Laser:Jet:Pro" {
		t.Errorf("GetString(des) with colons in value = %q, want %q", got, "Laser:Jet:Pro")
	}
	if got := devid.Get("nocolon"); got == nil || got.RawData != "" {
		t.Errorf("Get(nocolon) = %#v, want empty RawData", got)
	}
	if got := devid.Get(""); got == nil || got.RawData != "emptykey" {
		t.Errorf("Get(\"\") = %#v, want RawData \"emptykey\"", got)
	}
	if got := devid.Get("MISSING"); got != nil {
		t.Errorf("Get(MISSING) = %#v, want nil", got)
	}
	if got := devid.GetString("MISSING"); got != "" {
		t.Errorf("GetString(MISSING) = %q, want \"\"", got)
	}
}
