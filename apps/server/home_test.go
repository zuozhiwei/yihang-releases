package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHomepageShowsOnlyPublishedDownloads(t *testing.T) {
	t.Setenv("APP_RELEASE_DIR", t.TempDir())
	a, h := testApp(t)
	setupReleaseKey(a)
	admin := adminAccount(t, h).Token
	item := expect[desktopRelease](t, sendPackage(t, h, admin, "macos-arm64", "1.1.0", "学习器 1.dmg", samplePackage("macos-arm64")), 201)
	if _, err := a.db.Exec("UPDATE desktop_releases SET notes=? WHERE id=?", "<em>新版说明</em>", item.ID); err != nil {
		t.Fatal(err)
	}
	home := func() string {
		t.Helper()
		w := api(h, "GET", "/", "", nil)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), "/learn/") {
			t.Fatalf("home HTTP %d", w.Code)
		}
		return w.Body.String()
	}
	if strings.Contains(home(), item.ID) {
		t.Fatal("staged file is visible")
	}
	set := func(action string) {
		expect[any](t, api(h, "POST", adminReleasePath+"/"+item.ID+"/"+action, admin, struct{}{}), 204)
	}
	set("publish")
	page := home()
	for _, value := range []string{
		"<title>一行 · 从第一行代码开始</title>",
		"/downloads/" + item.ID + "/" + url.PathEscape(item.Filename), item.SHA256,
		"&lt;em&gt;新版说明&lt;/em&gt;", "电脑基本使用与配置", "Windows", "macOS",
	} {
		if !strings.Contains(page, value) {
			t.Errorf("missing %s", value)
		}
	}
	set("unpublish")
	if strings.Contains(home(), item.ID) {
		t.Fatal("withdrawn file is visible")
	}
	for _, path := range []string{"/home/index.html", "/home/", "/server.db", "/releases/" + item.ID + ".bin", "/_apprentice"} {
		if w := api(h, "GET", path, "", nil); w.Code != 404 {
			t.Errorf("unexpectedly exposed %s", path)
		}
	}
	for _, path := range []string{"/home/home.css", "/home/home.js", "/home/brand.svg", "/home/" + heroImage} {
		if w := api(h, "GET", path, "", nil); w.Code != 200 {
			t.Errorf("missing %s", path)
		}
	}
}

func TestAdminBuildOnlyWhenConfigured(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("后台"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ADMIN_DIR", "")
	_, h := testApp(t)
	if w := api(h, "GET", "/admin/", "", nil); w.Code != 404 {
		t.Fatal("unexpected admin mount")
	}
	t.Setenv("APP_ADMIN_DIR", dir)
	_, h = testApp(t)
	if w := api(h, "GET", "/admin/", "", nil); w.Code != 200 || w.Body.String() != "后台" {
		t.Fatal("missing admin site")
	}
	if w := api(h, "GET", "/api/admin/releases", "", nil); w.Code != 401 {
		t.Fatal("missing admin auth")
	}
}
