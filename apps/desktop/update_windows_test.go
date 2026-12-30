package main

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsUpdateRejectsUntrustedPayload(t *testing.T) {
	dir, err := os.MkdirTemp("", "allstack-update-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if !winHelperPath(filepath.Join(dir, winHelper)) ||
		winHelperPath(filepath.Join(dir, "other.exe")) ||
		winHelperPath(filepath.Join(t.TempDir(), winHelper)) {
		t.Fatal("unexpected helper location accepted or rejected")
	}
	file := filepath.Join(dir, "update.exe")
	if err := os.WriteFile(file, []byte("not a release"), 0600); err != nil {
		t.Fatal(err)
	}
	digest, err := winDigest(file)
	if err != nil {
		t.Fatal(err)
	}
	locked, err := winLockImage(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(file, file+".new"); err == nil {
		t.Fatal("locked executable renamed")
	}
	if err := os.WriteFile(file, []byte("write"), 0600); err == nil {
		t.Fatal("locked executable changed")
	}
	windows.CloseHandle(locked)
	stage := t.TempDir()
	if err := stageWindowsPackage(file, stage, "9999.0.0", digest, []string{"app.exe"}); err != errUpdateIntegrity {
		t.Fatalf("unsigned package was not rejected: %v", err)
	}
	if files, err := os.ReadDir(stage); err != nil || len(files) > 0 {
		t.Fatal("unsigned installation started")
	}
}
