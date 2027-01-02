/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Tests for logging
 */

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLogFileMode tests that the log file and its rotated backup
// copies are created with the configured access mode
func TestLogFileMode(t *testing.T) {
	// Rotate on the second write. 0600 is used as the test mode,
	// because unlike the 0644 default it survives any reasonable
	// umask
	maxFileSize := Conf.LogMaxFileSize
	fileMode := Conf.LogFileMode

	defer func() {
		Conf.LogMaxFileSize = maxFileSize
		Conf.LogFileMode = fileMode
	}()

	Conf.LogMaxFileSize = 1
	Conf.LogFileMode = 0600

	path := filepath.Join(t.TempDir(), "test.log")

	l := NewLogger().ToFile(path)
	defer l.Close()

	l.Error('!', "first")  // Creates test.log
	l.Error('!', "second") // Rotates it into test.log.0.gz

	for _, file := range []string{path, path + ".0.gz"} {
		fi, err := os.Stat(file)
		if err != nil {
			t.Fatalf("os.Stat(%q): %s", file, err)
		}

		if mode := fi.Mode().Perm(); mode != Conf.LogFileMode {
			t.Errorf("%s: mode is %#o, expected %#o",
				filepath.Base(file), mode, Conf.LogFileMode)
		}
	}
}
