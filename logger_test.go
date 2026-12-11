/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Tests for logging
 */

package main

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
)

// TestLogFileMode tests that the log file and its rotated backup
// copies are created with the LogFileMode access mode
func TestLogFileMode(t *testing.T) {
	dir, err := ioutil.TempDir("", "ipp-usb-log")
	if err != nil {
		t.Fatalf("ioutil.TempDir(): %s", err)
	}

	defer os.RemoveAll(dir)

	// Make the second write to rotate the log
	maxFileSize := Conf.LogMaxFileSize
	Conf.LogMaxFileSize = 1
	defer func() { Conf.LogMaxFileSize = maxFileSize }()

	path := filepath.Join(dir, "test.log")

	l := NewLogger().ToFile(path)
	defer l.Close()

	l.Error('!', "first")  // Creates test.log
	l.Error('!', "second") // Rotates it into test.log.0.gz

	for _, file := range []string{path, path + ".0.gz"} {
		fi, err := os.Stat(file)
		if err != nil {
			t.Fatalf("os.Stat(%q): %s", file, err)
		}

		if mode := fi.Mode().Perm(); mode != LogFileMode {
			t.Errorf("%s: mode is %#o, expected %#o",
				filepath.Base(file), mode, LogFileMode)
		}
	}
}

// TestLogFileModeExisting tests that the mode of the log file, left
// by a version of ipp-usb that created it world-readable, is fixed
// when the file is opened for appending
func TestLogFileModeExisting(t *testing.T) {
	dir, err := ioutil.TempDir("", "ipp-usb-log")
	if err != nil {
		t.Fatalf("ioutil.TempDir(): %s", err)
	}

	defer os.RemoveAll(dir)

	path := filepath.Join(dir, "test.log")

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0644)
	if err != nil {
		t.Fatalf("os.OpenFile(%q): %s", path, err)
	}

	file.Close()

	l := NewLogger().ToFile(path)
	defer l.Close()

	l.Error('!', "test")

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("os.Stat(%q): %s", path, err)
	}

	if mode := fi.Mode().Perm(); mode != LogFileMode {
		t.Errorf("%s: mode is %#o, expected %#o",
			filepath.Base(path), mode, LogFileMode)
	}
}
