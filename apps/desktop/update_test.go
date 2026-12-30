package main

import (
	"allstack/internal/desktopupdate"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUpdateVersionOrder(t *testing.T) {
	for _, tc := range []struct {
		to, from string
		yes      bool
	}{
		{"26.12.25-beta.1", "0.3.1", false}, {"26.12.25-beta.2", "26.12.25-beta.1", true},
		{"26.12.25-beta.10", "26.12.25-beta.9", true}, {"26.12.25-beta.2", "26.12.25-beta.10", false},
		{"26.12.26-rc.1", "26.12.25-beta.1", false}, {"26.12.25", "26.12.25-beta.1", true},
		{"27.1.1-beta.1", "26.12.25-beta.1", true}, {"26.12.25-beta.3", "26.12.25", false},
		{"0.10.0", "0.9.9", true}, {"0.3.0", "0.3.0-beta.1", true},
		{"1.0.0-beta.1", "0.3.0", false}, {"0.9.0", "1.0.0", false},
		{"1.0.0+build2", "1.0.0", false}, {"1.1", "1.0.0", false},
		{"01.0.0", "0.3.0", false}, {"1.0.0", "0.9.9", true}, {"broken", "1.0.0", false},
	} {
		if isNewerVersion(tc.to, tc.from) != tc.yes {
			t.Errorf("unexpected %s -> %s", tc.from, tc.to)
		}
	}
}

// Use a separate TLS origin and signing key in each case. Neither can be
// supplied through the production desktop bridge. No test launches an EXE.
func TestDesktopUpdateProtocol(t *testing.T) {
	for _, scenario := range []string{"success", "offline", "unpublished", "otherChannel", "sameVersion", "badSignature", "badPath", "unsigned", "tamper", "truncated", "withdrawn", "redirect", "cancel", "inUse", "stageFailure"} {
		t.Run(scenario, func(t *testing.T) {
			platform := "windows-x64-portable"
			payload := []byte("an inert release for the test")
			pub, priv, err := ed25519.GenerateKey(nil)
			if err != nil {
				t.Fatal(err)
			}
			item := clientRelease{ID: strings.Repeat("a", 32), Published: true, Filename: "测试.exe", Notes: "新增示例",
				Artifact: desktopupdate.Artifact{Version: "99.0.0", Platform: platform, Size: int64(len(payload)), SHA256: fmt.Sprintf("%x", sha256.Sum256(payload))}}
			item.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, item.Message()))
			switch scenario {
			case "unpublished":
				item.Published = false
			case "otherChannel":
				item.Platform = "windows-x64"
			case "sameVersion":
				item.Version = desktopVersion
			case "badSignature":
				item.Version = "99.1.0"
			case "badPath":
				item.Filename = "../test.exe"
			case "unsigned":
				item.Signature = ""
			}
			var checks, gets, launches atomic.Int32
			waiting := make(chan struct{})
			quit := make(chan struct{})
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" || r.Method != "GET" {
					t.Error("unexpected authenticated request")
				}
				switch r.URL.Path {
				case "/api/releases":
					release := item
					if checks.Add(1) > 1 && scenario == "withdrawn" {
						release.Published = false
					}
					json.NewEncoder(w).Encode(map[string]any{"items": []clientRelease{release}})
				case "/downloads/" + item.ID + "/测试.exe":
					gets.Add(1)
					switch scenario {
					case "tamper":
						w.Write([]byte(strings.Repeat("!", len(payload))))
					case "truncated":
						w.Write(payload[1:])
					case "redirect":
						http.Redirect(w, r, "/untrusted", 302)
					case "cancel":
						close(waiting)
						<-r.Context().Done()
					default:
						w.Write(payload)
					}
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			u := newUpdater(func() { close(quit) })
			u.origin = server.URL
			u.publicKey = base64.StdEncoding.EncodeToString(pub)
			u.http.Transport = server.Client().Transport
			u.state.Enabled = true
			u.state.Platform = platform
			u.launch = func(file, version, digest string) error {
				launches.Add(1)
				if scenario == "stageFailure" {
					return fmt.Errorf("stage failed")
				}
				defer os.RemoveAll(filepath.Dir(file))
				body, err := os.ReadFile(file)
				sig, sigErr := os.ReadFile(file + ".sig")
				if err != nil || sigErr != nil || string(body) != string(payload) || string(sig) != item.Signature ||
					filepath.Base(file) != "update.exe" || digest != item.SHA256 || version != item.Version {
					t.Error("unexpected installer")
				}
				return nil
			}
			defer u.shutdown()
			d := &Desktop{updater: u}
			act := func(name string) updateState {
				t.Helper()
				value, err := d.Request(t.Context(), operation{Action: name, Path: "https://ignored.invalid"})
				if err != nil {
					t.Fatal(err)
				}
				return value.(updateState)
			}
			if scenario == "offline" {
				d.offlineMode.Store(true)
				if _, err := d.updateAction(t.Context(), "checkUpdate"); err == nil || checks.Load() != 0 {
					t.Fatal("unexpected check offline")
				}
				return
			}
			state := act("checkUpdate")
			switch scenario {
			case "otherChannel", "unpublished", "sameVersion":
				if state.Status != "latest" {
					t.Fatal(state)
				}
				return
			case "badSignature", "unsigned", "badPath":
				if state.Status != "error" || gets.Load() != 0 {
					t.Fatal(state)
				}
				return
			case "inUse":
				d.cancel = func() {}
				if _, err := d.updateAction(context.Background(), "installUpdate"); err == nil {
					t.Fatal("interrupted assessment")
				}
				return
			}
			if state.Status != "available" || state.Notes != item.Notes || gets.Load() != 0 {
				t.Fatal(state)
			}
			if state = act("installUpdate"); state.Status != "downloading" {
				t.Fatal(state)
			}
			if scenario == "cancel" {
				select {
				case <-waiting:
				case <-time.After(4 * time.Second):
					t.Fatal("transfer did not start")
				}
				if state = act("cancelUpdate"); state.Status != "available" || state.Received != 0 {
					t.Fatal(state)
				}
				return
			}
			if scenario == "success" {
				select {
				case <-quit:
				case <-time.After(4 * time.Second):
					t.Fatal(act("updateStatus"))
				}
				if state = act("updateStatus"); state.Status != "installing" || state.Received != item.Size || gets.Load() != 1 || checks.Load() != 2 || launches.Load() != 1 {
					t.Fatal(state)
				}
				return
			}
			deadline := time.Now().Add(4 * time.Second)
			for time.Now().Before(deadline) {
				if state = act("updateStatus"); state.Status == "error" {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
			if state.Status != "error" || state.Message == "" || launches.Load() > 0 && scenario != "stageFailure" {
				t.Fatal(state)
			}
			select {
			case <-quit:
				t.Fatal("closed app after error")
			default:
			}
		})
	}
}

// Opt-in read-only verification of the live release feed after publishing.
// This test does not start a transfer, install a package or use an account.
func TestPublishedUpdateChannels(t *testing.T) {
	if !officialBuild || os.Getenv("ALLSTACK_VERIFY_PUBLISHED") != "1" {
		t.Skip("opt in with an official build to verify the live feed")
	}
	u := newUpdater(func() { t.Error("read-only check must not restart the desktop") })
	firstUpdatableVersion := "0.3.0"
	if isBeta(desktopVersion) {
		firstUpdatableVersion = "0.3.0-beta.1"
	}
	for _, platform := range []string{"windows-x64", "windows-x64-portable", "macos-arm64", "macos-x64"} {
		offer, err := u.check(t.Context(), platform, firstUpdatableVersion)
		if err != nil || offer.Version != desktopVersion || offer.Platform != platform {
			t.Fatalf("%s published %q, wanted %s: %v", platform, offer.Version, desktopVersion, err)
		}
		same, err := u.check(t.Context(), platform, desktopVersion)
		if err != nil || same.Version != "" {
			t.Fatalf("unexpected offer for %s: %s %v", platform, same.Version, err)
		}
		t.Logf("validated %s v%s, %d bytes", platform, offer.Version, offer.Size)
	}
}
