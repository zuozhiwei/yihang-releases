package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMacUpdateDownloadPath(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	dir, err := os.MkdirTemp("", "allstack-update-")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "update.dmg")
	for _, path := range []string{file, file + ".sig"} {
		if err := os.WriteFile(path, []byte("bogus"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if !macDownloadPath(file) {
		t.Fatal("rejected private download")
	}
	if err := os.Remove(file + ".sig"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, file+".sig"); err != nil {
		t.Fatal(err)
	}
	if macDownloadPath(file) {
		t.Fatal("accepted symlink")
	}
}

func TestMacUpdateLocation(t *testing.T) {
	base := t.TempDir()
	for _, folder := range []string{"本机.app", "AppTranslocation/临时.app", "无效目录"} {
		app := filepath.Join(base, folder)
		exe := filepath.Join(app, "Contents", "MacOS", macExecutable)
		if err := os.MkdirAll(filepath.Dir(exe), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(exe, nil, 0700); err != nil {
			t.Fatal(err)
		}
		path, err := macInstalledBundle(exe)
		if folder == "本机.app" {
			resolved, _ := filepath.EvalSymlinks(app)
			if err != nil || path != resolved {
				t.Fatalf("installation path: %s, %v", path, err)
			}
		} else if err == nil {
			t.Fatalf("unexpectedly approved %q", app)
		}
	}
}

func TestMacUpdateSymlinks(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "课.app")
	if err := os.MkdirAll(filepath.Join(app, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "cli.js"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../cli.js", filepath.Join(app, "bin", "cli")); err != nil {
		t.Fatal(err)
	}
	if err := checkMacTree(app); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "outside"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../outside", filepath.Join(app, "escape")); err != nil {
		t.Fatal(err)
	}
	if checkMacTree(app) == nil {
		t.Fatal("accepted symlink escaping bundle")
	}
}

func TestMacUpdateSwap(t *testing.T) {
	for _, scenario := range []string{"success", "rollback", "swap-failure"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			app := filepath.Join(root, "原始名字.app")
			staged := filepath.Join(root, ".allstack-update-0", "原始名字.app")
			record := filepath.Join(root, "学习记录", "personal.db")
			write := func(path, value string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(value), 0600); err != nil {
					t.Fatal(err)
				}
			}
			read := func(path string) string {
				t.Helper()
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
			write(record, "未同步练习")
			write(filepath.Join(app, "version"), "old")
			if scenario != "swap-failure" {
				write(filepath.Join(staged, "version"), "new")
			}
			var launches []string
			cleanup, err := swapMacApp(app, staged, func(path string) error {
				if path != app {
					t.Fatalf("unexpected launch path %q", path)
				}
				launches = append(launches, read(filepath.Join(path, "version")))
				if scenario == "rollback" && len(launches) == 1 {
					return errors.New("simulated launch failure")
				}
				return nil
			})
			want := "old"
			if scenario == "success" {
				want = "new"
			}
			if !cleanup || (err == nil) != (scenario == "success") || len(launches) == 0 || launches[len(launches)-1] != want {
				t.Fatalf("cleanup=%v err=%v launches=%v", cleanup, err, launches)
			}
			if read(record) != "未同步练习" || read(filepath.Join(app, "version")) != want {
				t.Fatal("unexpected app or learner state")
			}
		})
	}
}

// Opt-in real DMG test. Mount read-only, copy into temporary storage, never
// launch either app and never access the user's installed learning data.
func TestMacUpdateImage(t *testing.T) {
	image, version := os.Getenv("ALLSTACK_TEST_MAC_DMG"), os.Getenv("ALLSTACK_TEST_MAC_VERSION")
	if image == "" || version == "" {
		t.Skip("set ALLSTACK_TEST_MAC_DMG and ALLSTACK_TEST_MAC_VERSION")
	}
	staged := filepath.Join(t.TempDir(), "一行.app")
	if err := stageMacUpdate(image, version, staged); err != nil {
		t.Fatal(err)
	}
	if checkMacApp(staged, version+".wrong") == nil {
		t.Fatal("accepted a mislabeled release")
	}
	icon := filepath.Join(staged, "Contents", "Resources", "AppIcon.icns")
	if err := os.WriteFile(icon, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if checkMacApp(staged, version) == nil {
		t.Fatal("accepted a modified application")
	}
}

func TestMacUpdateArchitecture(t *testing.T) {
	want := map[string]string{"amd64": "macos-x64", "arm64": "macos-arm64"}[runtime.GOARCH]
	if got := currentPlatform(); want == "" || got != want {
		t.Fatalf("unexpected update channel for %s: %s", runtime.GOARCH, got)
	}
}
