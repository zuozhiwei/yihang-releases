package main

import (
	"allstack/internal/desktopupdate"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

const adminReleasePath = "/api/admin/releases"

var releaseTestKey = ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))

func setupReleaseKey(a *app) {
	a.releaseKey = base64.StdEncoding.EncodeToString(releaseTestKey.Public().(ed25519.PublicKey))
}
func sendPackage(t *testing.T, h http.Handler, token, platform, version, filename string, data []byte, override ...string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mp := multipart.NewWriter(&body)
	part, err := mp.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	record := desktopupdate.Artifact{Platform: platform, Version: strings.TrimPrefix(version, "v"), Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
	signature := base64.StdEncoding.EncodeToString(ed25519.Sign(releaseTestKey, record.Message()))
	if len(override) > 0 {
		signature = override[0]
	}
	if signature != "" {
		if err := mp.WriteField("signature", signature); err != nil {
			t.Fatal(err)
		}
	}
	for name, value := range map[string]string{"platform": platform, "version": version, "notes": "更新说明"} {
		if err := mp.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := mp.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", adminReleasePath, &body)
	req.Header.Set("Content-Type", mp.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// Minimal test headers for the three files produced by our packaging scripts.
func samplePackage(platform string) []byte {
	b := make([]byte, 1536)
	if platform == "macos-arm64" || platform == "macos-x64" {
		copy(b[1024:], "koly")
		binary.BigEndian.PutUint32(b[1024+8:], 512)
		binary.BigEndian.PutUint64(b[1024+32:], 1024)
		return b
	}
	le := binary.LittleEndian
	copy(b, "MZ")
	le.PutUint32(b[60:], 128)
	pe := b[128:]
	copy(pe, "PE")
	le.PutUint16(pe[4:], 0x8664)
	le.PutUint16(pe[6:], 1)
	le.PutUint16(pe[20:], 240)
	le.PutUint16(pe[24:], 0x20b)
	le.PutUint16(pe[24+68:], 2)
	le.PutUint32(pe[24+240+16:], 512)
	le.PutUint32(pe[24+240+20:], 512)
	if platform == "windows-x64" {
		le.PutUint16(pe[4:], 0x14c)
		le.PutUint16(pe[24:], 0x10b)
		copy(b[600:], "x\x006\x004\x00")
		le.PutUint32(b[1024+4:], 0xdeadbeef)
		copy(b[1024+8:], "NullsoftInst")
		le.PutUint32(b[1024+24:], 512)
	}
	return b
}

func TestDesktopReleaseLifecycle(t *testing.T) {
	t.Setenv("APP_RELEASE_DIR", t.TempDir())
	a, h := testApp(t)
	setupReleaseKey(a)
	admin, student := adminAccount(t, h).Token, account(t, h, "release-student").Token
	platform := "windows-x64-portable"
	name := "一行 Portable.exe"
	data := samplePackage(platform)
	upload := func(version string) desktopRelease {
		return expect[desktopRelease](t, sendPackage(t, h, admin, platform, version, name, data), 201)
	}
	public := func() []desktopRelease {
		return expect[struct{ Items []desktopRelease }](t, api(h, "GET", "/api/releases", "", nil), 200).Items
	}
	set := func(id, action string, status int) {
		t.Helper()
		expect[any](t, api(h, "POST", adminReleasePath+"/"+id+"/"+action, admin, struct{}{}), status)
	}
	expect[failure](t, sendPackage(t, h, student, platform, "1.0.0", name, data), 403)
	item := upload("v1.0.0")
	if !item.signatureValid(a.releaseKey) || item.Signature == "" || item.Published || item.Version != "1.0.0" || item.Size != int64(len(data)) || item.SHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) || len(public()) != 0 || item.URL != "" {
		t.Fatalf("unexpected staged release %#v", item)
	}
	target := adminReleasePath + "/" + item.ID
	path := "/downloads/" + item.ID + "/" + url.PathEscape(name)
	expect[failure](t, api(h, "GET", path, "", nil), 404)
	expect[failure](t, api(h, "GET", target+"/download", "", nil), 401)
	expect[failure](t, api(h, "GET", target+"/download", student, nil), 403)
	expect[failure](t, api(h, "GET", adminReleasePath, student, nil), 403)
	expect[failure](t, api(h, "POST", target+"/publish", student, nil), 403)
	expect[failure](t, api(h, "DELETE", target, student, nil), 403)
	if res := api(h, "GET", target+"/download", admin, nil); res.Code != 200 || !bytes.Equal(res.Body.Bytes(), data) {
		t.Fatal("private download failed")
	}
	expect[failure](t, sendPackage(t, h, admin, platform, "1.0.0", name, data), 409)
	set(item.ID, "publish", 204)
	if got := public(); len(got) != 1 || got[0].URL != path || got[0].Signature != item.Signature || !got[0].Published {
		t.Fatalf("public list %#v", got)
	}
	expect[failure](t, api(h, "GET", path+".exe", "", nil), 404)
	expect[failure](t, api(h, "DELETE", target, admin, nil), 409)
	head := api(h, "HEAD", path, "", nil)
	media, params, err := mime.ParseMediaType(head.Header().Get("Content-Disposition"))
	if err != nil || media != "attachment" || params["filename"] != name || head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("ETag") != "\""+item.SHA256+"\"" {
		t.Fatalf("HEAD response %d: %v", head.Code, head.Header())
	}
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("Range", "bytes=128-137")
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != 206 || !bytes.Equal(res.Body.Bytes(), data[128:138]) {
		t.Fatal("broken range download")
	}

	beta := upload("26.12.25-beta.1")
	set(beta.ID, "publish", 204)
	checkChannel := func(channel string, count int) {
		t.Helper()
		items := expect[struct{ Items []desktopRelease }](t, api(h, "GET", "/api/releases?channel="+channel, "", nil), 200).Items
		if len(items) != count {
			t.Fatal(channel, len(items))
		}
	}
	checkChannel("beta", 1)
	checkChannel("all", 1)
	checkChannel("stable", 0)
	if res := api(h, "GET", "/beta/", "", nil); res.Code != 302 || res.Header().Get("Location") != "/#download" {
		t.Fatal("old tester links must go to the homepage")
	}
	verifyHome := func(current, old desktopRelease, preview bool) {
		t.Helper()
		page := api(h, "GET", "/", "", nil)
		body := page.Body.String()
		if page.Code != 200 || !strings.Contains(body, current.ID) || strings.Contains(body, old.ID) || strings.Contains(body, "Beta 测试版") != preview || strings.Contains(body, "返回常规下载") {
			t.Fatal("homepage does not match the currently published package", current.Version)
		}
		if got := public(); len(got) != 1 || got[0].ID != current.ID {
			t.Fatal("public feed differs from homepage")
		}
		if api(h, "HEAD", "/downloads/"+old.ID+"/"+url.PathEscape(old.Filename), "", nil).Code != 404 {
			t.Fatal("replaced download still visible")
		}
	}
	verifyHome(beta, item, true)
	second := upload("26.12.25-beta.2")
	verifyHome(beta, item, true) // Uploading a draft never changes the live release.
	set(second.ID, "publish", 204)
	verifyHome(second, beta, true)
	set(second.ID, "unpublish", 204)
	checkChannel("beta", 0)
	if len(public()) != 0 {
		t.Fatal("unpublishing unexpectedly restored an old version")
	}
	set(item.ID, "publish", 204)
	verifyHome(item, second, false)
	for _, id := range []string{beta.ID, second.ID} {
		expect[any](t, api(h, "DELETE", adminReleasePath+"/"+id, admin, nil), 204)
	}

	next := upload("1.1.0+build-one")
	if err := os.WriteFile(a.releasePath(next), make([]byte, len(data)), 0600); err != nil {
		t.Fatal(err)
	}
	set(next.ID, "publish", 409)
	if current := public(); len(current) != 1 || current[0].ID != item.ID {
		t.Fatal("bad replacement took old version offline")
	}
	if err := os.WriteFile(a.releasePath(next), data, 0600); err != nil {
		t.Fatal(err)
	}
	set(next.ID, "publish", 204)
	expect[failure](t, api(h, "GET", path, "", nil), 404)
	if got := public(); len(got) != 1 || got[0].ID != next.ID {
		t.Fatal("upgrade failed")
	}
	// Restoring a legacy, unsigned version remains possible for manual downloads.
	if _, err := a.db.Exec("UPDATE desktop_releases SET signature='' WHERE id=?", item.ID); err != nil {
		t.Fatal(err)
	}
	set(item.ID, "publish", 204)
	if got := public(); len(got) != 1 || got[0].Signature != "" || got[0].ID != item.ID {
		t.Fatal("rollback failed")
	}
	mac := expect[desktopRelease](t, sendPackage(t, h, admin, "macos-arm64", "1.0.0", "应用.dmg", samplePackage("macos-arm64")), 201)
	set(mac.ID, "publish", 204)
	win := expect[desktopRelease](t, sendPackage(t, h, admin, "windows-x64", "1.0.0", "Windows-x64.exe", samplePackage("windows-x64")), 201)
	set(win.ID, "publish", 204)
	if len(public()) != 3 {
		t.Fatal("independent channels")
	}
	set(item.ID, "unpublish", 204)
	expect[failure](t, api(h, "GET", path, "", nil), 404)
	expect[any](t, api(h, "DELETE", target, admin, nil), 204)
	if _, err := os.Stat(a.releasePath(item)); !os.IsNotExist(err) {
		t.Fatalf("file retained after delete: %v", err)
	}
	if active := public(); len(active) != 2 {
		t.Fatal("other channels lost")
	}
	if versions := expect[struct{ Items []desktopRelease }](t, api(h, "GET", adminReleasePath, admin, nil), 200); len(versions.Items) != 3 {
		t.Fatal("admin history incomplete")
	}
	var actions int
	if err := a.db.QueryRow("SELECT count(DISTINCT action) FROM audit WHERE target=?", item.ID).Scan(&actions); err != nil || actions != 4 {
		t.Fatalf("audit count=%d error=%v", actions, err)
	}
}

func TestDesktopReleaseValidation(t *testing.T) {
	t.Setenv("APP_RELEASE_DIR", t.TempDir())
	a, h := testApp(t)
	setupReleaseKey(a)
	admin := adminAccount(t, h).Token
	const win = "windows-x64-portable"
	data := samplePackage(win)
	for _, sig := range []string{"", strings.Repeat("A", 86) + "=="} {
		expect[failure](t, sendPackage(t, h, admin, win, "1.2.3", "foo.exe", data, sig), 400)
	}
	for _, tc := range []struct {
		platform, version, name string
		data                    []byte
	}{
		{win, "1.2.3", "../foo.exe", data},
		{win, "1.2.3", "foo.exe", nil},
		{win, "1.2.3", "foo.exe", []byte("MZ")},
		{win, "1.2.3", "foo.exe", samplePackage("windows-x64")},
		{win, "1.2.3", "foo.dmg", data},
		{win, "1.2.3", "foo.exe", samplePackage("macos-arm64")},
		{win, "latest", "foo.exe", data},
		{"linux", "1.2.3", "foo.exe", data},
		{"macos-arm64", "1.2.3", "foo.dmg", data},
		{"macos-arm64", "1.2.3", "foo-x64.dmg", samplePackage("macos-arm64")},
		{"macos-x64", "1.2.3", "foo-arm64.dmg", samplePackage("macos-x64")},
		{"macos-x64", "1.2.3", "foo-x64.dmg", data},
		{"windows-x64", "1.2.3", "foo-Portable.exe", data},
	} {
		expect[failure](t, sendPackage(t, h, admin, tc.platform, tc.version, tc.name, tc.data), 400)
	}
	req := httptest.NewRequest("POST", adminReleasePath, strings.NewReader(""))
	req.ContentLength = maxUploadBody + 1
	req.Header.Set("Authorization", "Bearer "+admin)
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	expect[failure](t, res, 413)
	if entries, err := os.ReadDir(a.releaseDir); err != nil || len(entries) != 0 {
		t.Fatalf("upload cleanup: %v, %v", entries, err)
	}
}

func TestSinglePublicReleaseMigration(t *testing.T) {
	a, _ := testApp(t)
	// Recreate the exact two-channel layout of the previous release.
	if _, err := a.db.Exec(`DROP INDEX desktop_release_current;
		CREATE UNIQUE INDEX desktop_release_current ON desktop_releases(platform,preview) WHERE published=1;
		DELETE FROM platform_migrations WHERE version='021_single_public_release.sql';`); err != nil {
		t.Fatal(err)
	}
	add := func(i int, platform, version string, published bool) error {
		_, err := a.db.Exec(`INSERT INTO desktop_releases(id,platform,version,filename,size,sha256,notes,published)
			VALUES(?,?,?,'file',1,?,'',?)`, fmt.Sprintf("%032x", i), platform, version, strings.Repeat("a", 64), published)
		return err
	}
	for i, row := range []struct {
		platform, version string
		active            bool
	}{
		{"windows-x64", "0.3.1", true}, {"windows-x64", "26.12.25-beta.1", true},
		{"windows-x64", "26.12.25-beta.2", false}, {"macos-arm64", "0.3.1", true},
		{"windows-x64-portable", "26.12.25-beta.1", true},
	} {
		if err := add(i, row.platform, row.version, row.active); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := migrate(t.Context(), a.db); err != nil {
			t.Fatal(err)
		}
	}
	var total, active, betas int
	if err := a.db.QueryRow("SELECT count(*),sum(published),sum(published*preview) FROM desktop_releases").Scan(&total, &active, &betas); err != nil || total != 5 || active != 3 || betas != 2 {
		t.Fatal("incorrect history or public package counts", total, active, betas, err)
	}
	if err := add(6, "windows-x64", "26.12.25", true); err == nil {
		t.Fatal("a second public release was accepted")
	}
}
