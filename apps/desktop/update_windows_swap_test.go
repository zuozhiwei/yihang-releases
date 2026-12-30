package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsUpdateSwap(t *testing.T) {
	for _, tc := range []struct {
		name                                string
		portable, missingFile, startFailure bool
	}{
		{"installed", false, false, false},
		{"portable with custom name", true, false, false},
		{"incomplete payload after replacing runner", false, true, false},
		{"installed restart failure", false, false, true},
		{"portable restart failure", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			exe := filepath.Join(root, "App", "AllstackDesktop.exe")
			if tc.portable {
				exe = filepath.Join(root, "学习 123.exe")
			}
			dir, names, err := windowsPayload(exe, tc.portable)
			if err != nil || dir != root || filepath.Join(dir, names[len(names)-1]) != exe {
				t.Fatalf("destination %q %q %v", dir, names, err)
			}
			stage, err := os.MkdirTemp(root, ".allstack-upgrade-")
			if err != nil {
				t.Fatal(err)
			}
			write := func(dir, name, body string) {
				t.Helper()
				path := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			read := func(file, want string) {
				t.Helper()
				got, err := os.ReadFile(filepath.Join(root, file))
				if err != nil || string(got) != want {
					t.Fatalf("%s: got %q want %q, %v", file, got, want, err)
				}
			}
			keep := []string{"个人作品.txt", "全栈学徒营数据/personal.db", "全栈学徒营数据/content.db", "全栈学徒营数据/personal.db-wal", "App/WebView2/preferences", "Resources/我的文件.txt"}
			for _, name := range keep {
				write(root, name, "unchanged")
			}
			payload := append([]string{}, names...)
			for i, name := range payload {
				if name == filepath.Join("Resources", "test-runner") {
					name = filepath.Join(name, "node.exe")
					payload[i] = name
				}
				write(root, name, "original")
				if !tc.missingFile || i != len(payload)-1 {
					write(stage, name, "next")
				}
			}
			started := false
			safe, err := switchWindowsPayload(root, stage, names, func() error {
				started = true
				for _, name := range payload {
					read(name, "next")
				}
				if tc.startFailure {
					return errors.New("start failed")
				}
				return nil
			})
			failed := tc.startFailure || tc.missingFile
			if !safe || (err != nil) != failed || started == tc.missingFile {
				t.Fatalf("safe %v, started %v, err %v", safe, started, err)
			}
			if err := os.RemoveAll(stage); err != nil {
				t.Fatal(err)
			}
			want := "next"
			if failed {
				want = "original"
			}
			for _, name := range payload {
				read(name, want)
			}
			for _, name := range keep {
				read(name, "unchanged")
			}
		})
	}
}

func TestWindowsUpdateRejectsInvalidTarget(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		exe      string
		portable bool
	}{
		{"relative.exe", true},
		{filepath.Join(root, "App", "AllstackTrial.exe"), false},
		{filepath.Join(root, "AllstackDesktop.exe"), false},
		{filepath.Join(root, "全栈学徒营数据", "personal.db"), true},
	} {
		if _, _, err := windowsPayload(tc.exe, tc.portable); err == nil {
			t.Fatal("accepted", tc)
		}
	}
}

func TestWindowsUpdateKeepsBackupWhenRollbackBlocked(t *testing.T) {
	root := t.TempDir()
	stage := filepath.Join(root, "stage")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	name := "portable.exe"
	for dir, body := range map[string]string{root: "old", stage: "new"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	safe, err := switchWindowsPayload(root, stage, []string{name}, func() error {
		if e := os.Mkdir(filepath.Join(stage, name), 0700); e != nil {
			t.Fatal(e)
		}
		return errors.New("unexpected conflict")
	})
	if err == nil || safe {
		t.Fatal("unsafe to discard original")
	}
	old, e := os.ReadFile(filepath.Join(stage, "old-0"))
	if e != nil || string(old) != "old" {
		t.Fatalf("lost backup: %q %v", old, e)
	}
}
