package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsBrandRenamesOnlyOwnedShortcuts(t *testing.T) {
	// Use the Windows shell to create real links in an isolated directory,
	// without touching the user's registered installation or desktop.
	dir := t.TempDir()
	old := filepath.Join(dir, "全栈学徒营.lnk")
	current := filepath.Join(dir, "一行.lnk")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `
		$ErrorActionPreference = "Stop"
		$shell = New-Object -ComObject WScript.Shell
		$link = $shell.CreateShortcut($env:OLD_LINK)
		$link.TargetPath = $env:TEST_EXE
		$link.Save()
		$link = $shell.CreateShortcut($env:CUSTOM_LINK)
		$link.TargetPath = $env:TEST_EXE
		$link.Arguments = "-custom"
		$link.Save()
	`)
	custom := filepath.Join(dir, "custom.lnk")
	cmd.Env = append(os.Environ(), "OLD_LINK="+old, "CUSTOM_LINK="+custom, "TEST_EXE="+exe)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("creating shortcut fixtures: %v\n%s", err, out)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		t.Fatal(err)
	}
	defer windows.CoUninitialize()

	original, err := os.ReadFile(old)
	if err != nil {
		t.Fatal(err)
	}
	renameOwnedShortcut(dir, filepath.Join(dir, "other.exe"))
	if _, err := os.Stat(current); !os.IsNotExist(err) {
		t.Fatal("renamed an unrelated shortcut")
	}
	if err := os.WriteFile(current, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	renameOwnedShortcut(dir, exe)
	if got, err := os.ReadFile(current); err != nil || string(got) != "existing" {
		t.Fatal("overwrote an existing file")
	}
	if err := os.Remove(current); err != nil {
		t.Fatal(err)
	}
	renameOwnedShortcut(dir, exe)
	if got, err := os.ReadFile(current); err != nil || !bytes.Equal(got, original) {
		t.Fatal("failed to preserve the installed shortcut")
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("legacy shortcut remains")
	}
	if err := os.Remove(current); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(custom, old); err != nil {
		t.Fatal(err)
	}
	renameOwnedShortcut(dir, exe)
	if _, err := os.Stat(old); err != nil {
		t.Fatal("renamed a custom shortcut with arguments")
	}
}
