package main

import (
	"allstack/internal/desktopupdate"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type updateTransport func(*http.Request) (*http.Response, error)

func (f updateTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGitHubUpdateDownloads(t *testing.T) {
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	payload := []byte("signed package")
	u := newUpdater(func() { t.Error("unexpected restart") })
	u.publicKey = base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	item := clientRelease{Artifact: desktopupdate.Artifact{Platform: "windows-x64", Version: "27.1.2-beta.4", Size: int64(len(payload)), SHA256: fmt.Sprintf("%x", sha256.Sum256(payload))}}
	item.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, item.Message()))
	item.Filename = desktopupdate.GitHubFilename(item.Platform, item.Version)
	item.URL = desktopupdate.GitHubURL(item.Platform, item.Version)
	for _, target := range []string{
		"https://github.com/another/repo/releases/download/v27.1.2-beta.4/app.exe",
		item.URL + "?mirror=1", item.URL + ".sig", strings.Replace(item.URL, "https:", "http:", 1),
		desktopupdate.GitHubURL("macos-arm64", item.Version), desktopupdate.GitHubURL(item.Platform, "27.1.2"),
	} {
		other := item
		other.URL = target
		if other.validSource() {
			t.Fatal("accepted arbitrary URL", target)
		}
	}
	for _, tc := range []struct {
		location string
		accept   bool
	}{
		{"https://release-assets.githubusercontent.com/blob?token=signed", true},
		{"https://objects.githubusercontent.com/file", true},
		{"https://release-assets.githubusercontent.com.example.org/attack", false},
		{"http://objects.githubusercontent.com/attack", false},
		{"https://user:secret@objects.githubusercontent.com/attack", false},
		{"https://objects.githubusercontent.com:1234/attack", false},
		{"https://github.com/other/repo", false},
	} {
		count := 0
		u.http.Transport = updateTransport(func(r *http.Request) (*http.Response, error) {
			count++
			if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Referer") != "" {
				t.Fatal("unexpected header")
			}
			if count == 1 && r.URL.String() == item.URL {
				return &http.Response{StatusCode: 302, Header: http.Header{"Location": {tc.location}}, Body: http.NoBody}, nil
			}
			if !tc.accept || r.URL.String() != tc.location || count != 2 {
				t.Fatal("unsafe redirect")
			}
			return &http.Response{StatusCode: 200, ContentLength: item.Size, Body: io.NopCloser(bytes.NewReader(payload))}, nil
		})
		target := filepath.Join(t.TempDir(), "package.exe")
		err := u.download(t.Context(), item, target)
		if (err == nil) != tc.accept {
			t.Fatalf("unexpected redirect result: %v", err)
		}
		if tc.accept {
			saved, err := os.ReadFile(target)
			if err != nil || !bytes.Equal(saved, payload) {
				t.Fatal("invalid payload")
			}
		}
	}
}

// Download live artifacts to temporary storage without running an installer
// or changing a profile. The optional setting is a platform, "all", or "1"
// for the Mac-only smoke test.
func TestPublishedGitHubDownload(t *testing.T) {
	platform := os.Getenv("ALLSTACK_VERIFY_GITHUB_DOWNLOAD")
	if !officialBuild || platform == "" {
		t.Skip("opt-in network transfer")
	}
	if platform == "1" {
		platform = "macos-arm64"
	}
	platforms := []string{platform}
	if platform == "all" {
		platforms = []string{"windows-x64", "windows-x64-portable", "macos-arm64", "macos-x64"}
	}
	for _, targetPlatform := range platforms {
		t.Run(targetPlatform, func(t *testing.T) {
			u := newUpdater(func() { t.Fatal("unexpected restart") })
			item, err := u.check(t.Context(), targetPlatform, "26.12.25-beta.1")
			if err != nil || item.Version == "" || item.URL == "" || item.URL != desktopupdate.GitHubURL(item.Platform, item.Version) {
				t.Fatalf("no GitHub release: %s %v", item.Version, err)
			}
			target := filepath.Join(t.TempDir(), "signed-package")
			if err := u.download(t.Context(), item, target); err != nil {
				t.Fatal(err)
			}
			t.Logf("verified signed GitHub download v%s (%d bytes)", item.Version, item.Size)
		})
	}
}
