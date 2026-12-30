package main

import (
	"allstack/internal/desktopupdate"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestGitHubReleaseLifecycle(t *testing.T) {
	t.Setenv("APP_RELEASE_DIR", t.TempDir())
	a, h := testApp(t)
	setupReleaseKey(a)
	admin := adminAccount(t, h).Token
	var hits atomic.Int32
	var fault string
	a.github.client.Transport = fixtureTransport(func(req *http.Request) (*http.Response, error) {
		hits.Add(1)
		if req.Method != "GET" || req.URL.Scheme != "https" || req.URL.Host != "api.github.com" || req.Header.Get("Authorization") != "" {
			t.Errorf("unexpected request to %s", req.URL)
		}
		route := strings.TrimPrefix(req.URL.Path, "/repos/"+desktopupdate.GitHubRepo+"/releases/")
		var body []byte
		for seq, version := range []string{bridgeVersion, "26.12.25-beta.3"} {
			release := githubReleaseInfo{Tag: "v" + version, Prerelease: true, Body: "修复 <script> 显示问题"}
			for i, platform := range platformsForRelease(version) {
				if fault == "missingIntel" && platform == "macos-x64" {
					continue
				}
				data := samplePackage(platform)
				artifact := desktopupdate.Artifact{Platform: platform, Version: version, Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
				sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(releaseTestKey, artifact.Message())) + "\n")
				if fault == "signature" && i == 2 {
					sig[0] ^= 1
				}
				id := int64(100*seq + 2*i + 1)
				if route == fmt.Sprint("assets/", id+1) {
					if req.Header.Get("Accept") != "application/octet-stream" {
						t.Error("expected binary signature")
					}
					body = sig
				}
				name := desktopupdate.GitHubFilename(platform, version)
				link := desktopupdate.GitHubURL(platform, version)
				if i == 1 && fault == "external" {
					link = "https://untrusted.invalid/" + name
				}
				if i == 1 && fault == "missing" {
					continue
				}
				if i == 1 && fault == "digest" {
					artifact.SHA256 = strings.Repeat("0", 64)
				}
				release.Assets = append(release.Assets,
					githubReleaseAsset{ID: id, Name: name, URL: link, State: "uploaded", Size: artifact.Size, Digest: "sha256:" + artifact.SHA256},
					githubReleaseAsset{ID: id + 1, Name: name + ".sig", URL: link + ".sig", State: "uploaded", Size: int64(len(sig)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(sig))})
			}
			if route == "tags/"+release.Tag {
				release.Draft = fault == "draft"
				body, _ = json.Marshal(release)
			}
		}
		if len(body) == 0 {
			t.Errorf("unwanted network call %q", route)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body)), Header: make(http.Header)}, nil
	})
	type feed struct{ Items []desktopRelease }
	records := func(query string) []desktopRelease {
		t.Helper()
		return expect[feed](t, api(h, "GET", "/api/releases"+query, "", nil), 200).Items
	}
	call := func(action, version string, status int) {
		t.Helper()
		w := api(h, "POST", adminReleasePath+"/github/"+action, admin, map[string]string{"tag": "v" + version})
		if w.Code != status {
			t.Fatalf("%s %s: got %d %s", action, version, w.Code, w.Body.String())
		}
	}
	expect[failure](t, api(h, "POST", adminReleasePath+"/github/import", "", nil), 401)
	call("import", "../../external", 400)
	if hits.Load() != 0 {
		t.Fatal("unsafe tag was used")
	}
	for _, fault = range []string{"draft", "missing", "external", "signature", "digest"} {
		call("import", bridgeVersion, 409)
		if len(expect[feed](t, api(h, "GET", adminReleasePath, admin, nil), 200).Items) != 0 {
			t.Fatal("partial import")
		}
	}
	fault = ""
	for _, platform := range platformsForRelease(bridgeVersion) {
		expect[desktopRelease](t, sendPackage(t, h, admin, platform, bridgeVersion, desktopupdate.GitHubFilename(platform, bridgeVersion), samplePackage(platform)), 201)
	}
	call("import", bridgeVersion, 200)
	call("import", bridgeVersion, 200)
	if len(records("")) != 0 {
		t.Fatal("import changed public feed")
	}
	call("publish", bridgeVersion, 204)
	legacy := records("?channel=all")
	if len(legacy) != 3 {
		t.Fatal("missing bridge")
	}
	for _, item := range legacy {
		if !item.GitHub || !item.LocalCopy || item.URL != desktopupdate.GitHubURL(item.Platform, bridgeVersion) {
			t.Fatal(item)
		}
	}
	newer := "26.12.25-beta.3"
	fault = "missingIntel"
	call("import", newer, 409)
	fault = ""
	call("import", newer, 200)
	fault = "digest"
	call("publish", newer, 409)
	for _, item := range records("") {
		if item.Version != bridgeVersion {
			t.Fatal("partial release")
		}
	}
	fault = ""
	call("publish", newer, 204)
	before := hits.Load()
	home := api(h, "GET", "/", "", nil).Body.String()
	if !strings.Contains(home, "Intel") || !strings.Contains(home, "macOS-x64.dmg") || !strings.Contains(home, "&lt;script&gt;") || strings.Contains(home, "/downloads/") {
		t.Fatal("invalid download page")
	}
	current := records("?delivery=github&channel=all")
	if len(current) != 4 || len(records("")) != 4 || len(records("?channel=all")) != 3 {
		t.Fatal("wrong number of downloads")
	}
	for _, item := range current {
		if item.LocalCopy || item.Version != newer || !strings.Contains(home, item.URL) || a.hasReleaseFile(item) {
			t.Fatal("wrong GitHub item")
		}
	}
	for _, item := range records("?channel=all") {
		path := "/downloads/" + item.ID + "/" + item.Filename
		if item.Version != bridgeVersion || !item.Published || api(h, "GET", path, "", nil).Code != 200 {
			t.Fatal("legacy installer cannot use bridge")
		}
	}
	if before != hits.Load() {
		t.Fatal("public requests consumed GitHub API quota")
	}
	for _, item := range current {
		expect[any](t, api(h, "POST", adminReleasePath+"/"+item.ID+"/unpublish", admin, nil), 204)
	}
	for _, item := range legacy {
		if api(h, "GET", "/downloads/"+item.ID+"/"+item.Filename, "", nil).Code != 404 {
			t.Fatal("withdrawn platform still served")
		}
	}
	call("publish", bridgeVersion, 204)
	if len(records("")) != 3 {
		t.Fatal("rollback failed")
	}
	expect[any](t, api(h, "DELETE", adminReleasePath+"/"+current[0].ID, admin, nil), 204)
	call("publish", newer, 409)
}

func TestHeroImageCache(t *testing.T) {
	_, h := testApp(t)
	w := api(h, "GET", "/home/"+heroImage, "", nil)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/webp" || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") ||
		!strings.Contains(heroImage, fmt.Sprintf("%x", sha256.Sum256(w.Body.Bytes()))[:12]) || w.Body.Len() > 500000 {
		t.Fatal("image or cache fingerprint mismatch")
	}
	if !strings.Contains(api(h, "GET", "/", "", nil).Body.String(), "/home/"+heroImage) {
		t.Fatal("homepage is using another image")
	}
}
