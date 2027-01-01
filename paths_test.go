/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Tests for paths.go
 */

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathsInitAndDefaults(t *testing.T) {
	if PathControlSocket != DefaultPathControlSocket {
		t.Errorf("PathControlSocket = %q, want %q", PathControlSocket, DefaultPathControlSocket)
	}
	if PathLockFile != DefaultPathLockFile {
		t.Errorf("PathLockFile = %q, want %q", PathLockFile, DefaultPathLockFile)
	}
	if PathLogDir != DefaultPathLogDir {
		t.Errorf("PathLogDir = %q, want %q", PathLogDir, DefaultPathLogDir)
	}
	if PathDevStateDir != DefaultPathDevStateDir {
		t.Errorf("PathDevStateDir = %q, want %q", PathDevStateDir, DefaultPathDevStateDir)
	}

	if err := PathsInit(); err != nil {
		t.Fatalf("PathsInit() failed: %v", err)
	}
	firstExe := PathExecutableFile
	firstDir := PathExecutableDir
	firstConf := PathConfDirList
	firstQuirks := PathQuirksDirList

	if firstExe == "" || firstDir == "" {
		t.Fatalf("expected non-empty executable paths: file=%q dir=%q", firstExe, firstDir)
	}
	if filepath.Dir(firstExe) != firstDir {
		t.Errorf("PathExecutableDir = %q, want %q", firstDir, filepath.Dir(firstExe))
	}

	sep := string(filepath.ListSeparator)
	wantConf := strings.Join([]string{DefaultPathConfDir, firstDir}, sep)
	if firstConf != wantConf {
		t.Errorf("PathConfDirList = %q, want %q", firstConf, wantConf)
	}

	wantQuirks := strings.Join([]string{
		DefaultPathLocalQuirksDir,
		DefaultPathGlobalQuirksDir,
		filepath.Join(firstDir, "ipp-usb-quirks"),
	}, sep)
	if firstQuirks != wantQuirks {
		t.Errorf("PathQuirksDirList = %q, want %q", firstQuirks, wantQuirks)
	}

	// Idempotency across repeated calls
	if err := PathsInit(); err != nil {
		t.Fatalf("second PathsInit() failed: %v", err)
	}
	if PathExecutableFile != firstExe || PathExecutableDir != firstDir ||
		PathConfDirList != firstConf || PathQuirksDirList != firstQuirks {
		t.Errorf("PathsInit() is not idempotent")
	}
}

func TestMakeDirectoryHelpers(t *testing.T) {
	base := t.TempDir()

	nested := filepath.Join(base, "a", "b", "c")
	MakeDirectory(nested)
	info, err := os.Stat(nested)
	if err != nil || !info.IsDir() {
		t.Fatalf("MakeDirectory(%q) did not create directory: err=%v", nested, err)
	}

	filePath := filepath.Join(base, "parent", "sub", "state.txt")
	MakeParentDirectory(filePath)
	parent := filepath.Dir(filePath)
	info, err = os.Stat(parent)
	if err != nil || !info.IsDir() {
		t.Fatalf("MakeParentDirectory(%q) did not create parent %q: err=%v", filePath, parent, err)
	}
}
