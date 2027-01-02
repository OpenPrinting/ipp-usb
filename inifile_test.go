/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Tests for .INI reader
 */

package main

import (
	"io"
	"os"
	"testing"
)

// Don't forget to update testData when ipp-ini.conf changes
var testData = []struct{ section, key, value string }{
	{"network", "http-min-port", "60000"},
	{"network", "http-max-port", "65535"},
	{"network", "dns-sd", "enable"},
	{"network", "interface", "loopback"},
	{"network", "ipv6", "enable"},
	{"logging", "device-log", "all"},
	{"logging", "main-log", "debug"},
	{"logging", "console-log", "debug"},
	{"logging", "max-file-size", "256K"},
	{"logging", "max-backup-files", "5"},
	{"logging", "console-color", "enable"},
}

// Test .INI reader
func TestIniReader(t *testing.T) {
	// Open ipp-usb.conf
	ini, err := OpenIniFile("testdata/ipp-usb.conf")
	if err != nil {
		t.Fatalf("%s", err)
	}

	defer ini.Close()

	// Read record by record
	var rec *IniRecord
	current := 0
	for err == nil {
		rec, err = ini.Next()
		if err != nil {
			break
		}

		if current >= len(testData) {
			t.Errorf("unexpected record: [%s] %s = %s", rec.Section, rec.Key, rec.Value)
		} else if rec.Section != testData[current].section ||
			rec.Key != testData[current].key ||
			rec.Value != testData[current].value {
			t.Errorf("data mismatch:")
			t.Errorf("  expected: [%s] %s = %s", testData[current].section, testData[current].key, testData[current].value)
			t.Errorf("  present:  [%s] %s = %s", rec.Section, rec.Key, rec.Value)
		} else {
			current++
		}
	}

	if err != io.EOF {
		t.Fatalf("%s", err)
	}
}

// TestLoadFileMode tests IniRecord.LoadFileMode
func TestLoadFileMode(t *testing.T) {
	testData := []struct {
		value string      // Value, as written in the file
		mode  os.FileMode // Expected mode, if no error
		err   bool        // Error expected
	}{
		// The value is octal, with or without the leading zero
		{value: "0644", mode: 0644},
		{value: "644", mode: 0644},
		{value: "0640", mode: 0640},
		{value: "0600", mode: 0600},

		// Owner read/write is implicitly added, execute
		// permissions are implicitly dropped
		{value: "0", mode: 0600},
		{value: "0044", mode: 0644},
		{value: "0711", mode: 0600},
		{value: "0777", mode: 0666},

		// Invalid values
		{value: "", err: true},
		{value: "0888", err: true},
		{value: "1000", err: true},
		{value: "rw-r--r--", err: true},
	}

	for _, data := range testData {
		rec := &IniRecord{Key: "file-mode", Value: data.value}
		mode := os.FileMode(0)
		err := rec.LoadFileMode(&mode)

		switch {
		case err != nil && !data.err:
			t.Errorf("LoadFileMode(%q): %s", data.value, err)
		case err == nil && data.err:
			t.Errorf("LoadFileMode(%q): expected an error, got %#o",
				data.value, mode)
		case err == nil && mode != data.mode:
			t.Errorf("LoadFileMode(%q): expected %#o, got %#o",
				data.value, data.mode, mode)
		}
	}
}
