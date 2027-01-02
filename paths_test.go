/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2026 and up by Susmita Bhattacharya (sb2318@it.jgec.ac.in)
 * See LICENSE for license terms and conditions
 *
 * Tests for common path initialization and defaults
 */

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestPathsInit verifies that PathsInit populates executable paths,
// preserves directory ordering, and is idempotent across repeated calls.
func TestPathsInit(t *testing.T) {
	if err := PathsInit(); err != nil {
		t.Fatalf("PathsInit() error = %v", err)
	}

	if PathExecutableFile == "" {
		t.Fatal("PathExecutableFile is empty")
	}
	if PathExecutableDir != filepath.Dir(PathExecutableFile) {
		t.Errorf("PathExecutableDir = %q, want %q",
			PathExecutableDir, filepath.Dir(PathExecutableFile))
	}

	sep := string(filepath.ListSeparator)

	confDirs := strings.Split(PathConfDirList, sep)
	wantConfDirs := []string{DefaultPathConfDir, PathExecutableDir}
	if len(confDirs) != len(wantConfDirs) ||
		confDirs[0] != wantConfDirs[0] || confDirs[1] != wantConfDirs[1] {
		t.Errorf("PathConfDirList = %q, want %v", PathConfDirList, wantConfDirs)
	}

	quirksDirs := strings.Split(PathQuirksDirList, sep)
	wantQuirksDirs := []string{
		DefaultPathLocalQuirksDir,
		DefaultPathGlobalQuirksDir,
		filepath.Join(PathExecutableDir, "ipp-usb-quirks"),
	}
	if len(quirksDirs) != len(wantQuirksDirs) ||
		quirksDirs[0] != wantQuirksDirs[0] ||
		quirksDirs[1] != wantQuirksDirs[1] ||
		quirksDirs[2] != wantQuirksDirs[2] {
		t.Errorf("PathQuirksDirList = %q, want %v", PathQuirksDirList, wantQuirksDirs)
	}

	// Idempotency check
	prevConf := PathConfDirList
	prevQuirks := PathQuirksDirList
	if err := PathsInit(); err != nil {
		t.Fatalf("second PathsInit() error = %v", err)
	}
	if PathConfDirList != prevConf {
		t.Errorf("PathConfDirList changed after second PathsInit(): %q vs %q",
			PathConfDirList, prevConf)
	}
	if PathQuirksDirList != prevQuirks {
		t.Errorf("PathQuirksDirList changed after second PathsInit(): %q vs %q",
			PathQuirksDirList, prevQuirks)
	}
}

// TestDefaultPaths verifies that default path variables are initialized
// to their expected DefaultPath* constants.
func TestDefaultPaths(t *testing.T) {
	if PathControlSocket != DefaultPathControlSocket {
		t.Errorf("PathControlSocket = %q, want %q",
			PathControlSocket, DefaultPathControlSocket)
	}
	if PathLockFile != DefaultPathLockFile {
		t.Errorf("PathLockFile = %q, want %q",
			PathLockFile, DefaultPathLockFile)
	}
	if PathLogDir != DefaultPathLogDir {
		t.Errorf("PathLogDir = %q, want %q",
			PathLogDir, DefaultPathLogDir)
	}
	if PathDevStateDir != DefaultPathDevStateDir {
		t.Errorf("PathDevStateDir = %q, want %q",
			PathDevStateDir, DefaultPathDevStateDir)
	}
	if !strings.HasPrefix(PathLockFile, DefaultPathLockDir) {
		t.Errorf("PathLockFile = %q, want prefix %q",
			PathLockFile, DefaultPathLockDir)
	}
	if !strings.HasPrefix(PathControlSocket, DefaultPathProgState) {
		t.Errorf("PathControlSocket = %q, want prefix %q",
			PathControlSocket, DefaultPathProgState)
	}
}
