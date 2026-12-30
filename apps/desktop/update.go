package main

import (
	"allstack/internal/desktopupdate"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/semver"
)

//go:embed frontend/package.json
var packageJSON []byte

var desktopVersion = func() string {
	var p struct{ Version string }
	if json.Unmarshal(packageJSON, &p) != nil || !desktopupdate.ValidVersion(p.Version) {
		panic("无效的客户端版本")
	}
	return p.Version
}()
var platformUpdateHelper func() (bool, error)

func currentPlatform() string {
	switch {
	case runtime.GOOS == "darwin" && runtime.GOARCH == "arm64":
		return "macos-arm64"
	case runtime.GOOS == "darwin" && runtime.GOARCH == "amd64":
		return "macos-x64"
	case runtime.GOOS == "windows" && runtime.GOARCH == "amd64":
		if portable != nil {
			return "windows-x64-portable"
		}
		return "windows-x64"
	default:
		return ""
	}
}

// Only Beta installations can opt into subsequent signed Betas. A rollback never
// downgrades an existing client. Build metadata alone is not an upgrade.
func isNewerVersion(version, current string) bool {
	return desktopupdate.ValidVersion(version) && desktopupdate.ValidVersion(current) &&
		(semver.Prerelease("v"+version) == "" || isBeta(version) && isBeta(current)) && semver.Compare("v"+version, "v"+current) > 0
}

func isBeta(version string) bool {
	pre := semver.Prerelease("v" + version)
	n, ok := strings.CutPrefix(pre, "-beta.")
	return ok && n != "" && n != "0" && strings.Trim(n, "0123456789") == ""
}

func verifyUpdateFile(file, version, digest string) error {
	if !isNewerVersion(version, desktopVersion) {
		return errUpdateIntegrity
	}
	a, err := desktopupdate.ReadArtifact(file, currentPlatform(), version)
	if err != nil || a.SHA256 != digest {
		return errUpdateIntegrity
	}
	sig, err := os.Open(file + ".sig")
	if err != nil {
		return errUpdateIntegrity
	}
	defer sig.Close()
	bytes, err := io.ReadAll(io.LimitReader(sig, 90))
	if err != nil || len(bytes) > 89 || !a.Verify(desktopupdate.PublicKey, strings.TrimSpace(string(bytes))) {
		return errUpdateIntegrity
	}
	return nil
}

var errUpdateIntegrity = errors.New("安装包校验未通过，已停止更新。请重新检查版本或联系老师。")
var errUpdateOffline = errors.New("暂时无法连接更新服务，请检查网络后重试。")

type updateState struct {
	Enabled  bool   `json:"enabled"`
	Current  string `json:"current"`
	Platform string `json:"platform"`
	Status   string `json:"status"`
	Version  string `json:"version,omitempty"`
	Notes    string `json:"notes,omitempty"`
	Size     int64  `json:"size,omitempty"`
	Received int64  `json:"received,omitempty"`
	Message  string `json:"message,omitempty"`
}
type clientRelease struct {
	desktopupdate.Artifact
	ID        string `json:"id"`
	Filename  string `json:"filename"`
	URL       string `json:"url"`
	Published bool   `json:"published"`
	Signature string `json:"signature"`
	Notes     string `json:"notes"`
}

type clientUpdater struct {
	mu                sync.Mutex
	state             updateState
	target            clientRelease
	cancel            context.CancelFunc
	origin, publicKey string
	http              *http.Client
	launch            func(string, string, string) error
	quit              func()
}

func newUpdater(quit func()) *clientUpdater {
	return &clientUpdater{
		state:  updateState{Enabled: officialBuild && currentPlatform() != "", Current: desktopVersion, Platform: currentPlatform(), Status: "idle"},
		origin: defaultServer, publicKey: desktopupdate.PublicKey, quit: quit, launch: launchPlatformUpdate,
		http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

// The WebView may choose an action only. No callback, URL, package name,
// install destination, version, digest or signature comes from its requests.
func (d *Desktop) updateAction(ctx context.Context, action string) (updateState, error) {
	u := d.updater
	if u == nil || !u.state.Enabled {
		return updateState{Status: "idle"}, nil
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if action == "updateStatus" || u.state.Status == "installing" {
		return u.state, nil
	}
	if action == "cancelUpdate" {
		if u.cancel != nil {
			u.cancel()
		}
		if u.state.Status == "downloading" {
			u.state.Status = "available"
			u.state.Received = 0
			u.cancel = nil
		}
		return u.state, nil
	}
	if u.state.Status == "checking" || u.state.Status == "downloading" {
		return u.state, nil
	}
	if d.offlineMode.Load() {
		return u.state, errors.New("请先关闭离线练习，再检查更新。")
	}
	switch action {
	case "checkUpdate":
		u.state.Status = "checking"
		u.state.Message = ""
		u.state.Version = ""
		u.state.Notes = ""
		u.state.Size = 0
		u.state.Received = 0
		u.target = clientRelease{}
		platform, current := u.state.Platform, u.state.Current
		u.mu.Unlock()
		release, err := u.check(ctx, platform, current)
		u.mu.Lock()
		switch {
		case err != nil:
			u.state.Status = "error"
			u.state.Message = err.Error()
		case release.Version == "":
			u.state.Status = "latest"
		default:
			u.target = release
			u.state.Status = "available"
			u.state.Version = release.Version
			u.state.Notes = release.Notes
			u.state.Size = release.Size
		}
	case "installUpdate":
		if u.state.Status != "available" {
			return u.state, errors.New("请先检查更新。")
		}
		d.checkMu.Lock()
		busy := d.cancel != nil
		d.checkMu.Unlock()
		if busy {
			return u.state, errors.New("请等待本地验收完成后再更新。")
		}
		// A bridge request ends before the download. Give this transfer its own
		// lifetime, cancellable from the dialog or on application shutdown.
		download, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		u.cancel = cancel
		u.state.Status = "downloading"
		u.state.Received = 0
		go u.install(download, cancel, u.target)
	}
	return u.state, nil
}

func (r clientRelease) localPath() string {
	return "/downloads/" + r.ID + "/" + url.PathEscape(r.Filename)
}

func (r clientRelease) validSource() bool {
	return r.URL == "" || r.URL == r.localPath() || r.URL == desktopupdate.GitHubURL(r.Platform, r.Version)
}

func getUpdate(ctx context.Context, client *http.Client, target string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, errUpdateOffline
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Cache-Control", "no-cache")
	res, err := client.Do(req)
	if err != nil {
		return nil, errUpdateOffline
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		if res.StatusCode == 404 {
			return nil, errors.New("这个版本已下架，请重新检查更新。")
		}
		return nil, errUpdateOffline
	}
	return res, nil
}
func (u *clientUpdater) check(ctx context.Context, platform, current string) (clientRelease, error) {
	var empty clientRelease
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	path := "/api/releases?delivery=github"
	if isBeta(current) {
		path += "&channel=all"
	}
	res, err := getUpdate(ctx, u.http, u.origin+path)
	if err != nil {
		return empty, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 128*1024+1))
	if err != nil {
		return empty, errUpdateOffline
	}
	var feed struct {
		Items []clientRelease `json:"items"`
	}
	if len(body) > 128*1024 || json.Unmarshal(body, &feed) != nil || feed.Items == nil {
		return empty, errors.New("更新信息不完整，请稍后重试。")
	}
	best := empty
	for _, pkg := range feed.Items {
		if !pkg.Published || pkg.Platform != platform || !isNewerVersion(pkg.Version, current) {
			continue
		}
		if len(pkg.ID) != 32 || strings.Trim(pkg.ID, "0123456789abcdef") != "" || len(pkg.Filename) > 240 || !filepath.IsLocal(pkg.Filename) || strings.ContainsAny(pkg.Filename, "/\\") || pkg.Filename == "." ||
			!pkg.validSource() || !pkg.Verify(u.publicKey, pkg.Signature) {
			return empty, errUpdateIntegrity
		}
		if best.Version == "" || semver.Compare("v"+pkg.Version, "v"+best.Version) > 0 {
			best = pkg
		}
	}
	return best, nil
}

func (u *clientUpdater) download(ctx context.Context, r clientRelease, path string) error {
	if !r.validSource() || !r.Verify(u.publicKey, r.Signature) {
		return errUpdateIntegrity
	}
	target, client := u.origin+r.localPath(), u.http
	if r.URL != "" && r.URL != r.localPath() {
		target = desktopupdate.GitHubURL(r.Platform, r.Version)
		// Never share cookies, authorization, or the feed's redirect policy.
		client = &http.Client{Transport: u.http.Transport, CheckRedirect: desktopupdate.AssetRedirect}
	}
	res, err := getUpdate(ctx, client, target)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.ContentLength >= 0 && res.ContentLength != r.Size {
		return errUpdateIntegrity
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errors.New("无法创建更新文件，请检查临时目录的写入权限。")
	}
	hash := sha256.New()
	writer := io.MultiWriter(f, hash)
	src := io.LimitReader(res.Body, r.Size+1)
	var total int64
	buf := make([]byte, 256<<10)
	for {
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, err := writer.Write(buf[:n]); err != nil {
				f.Close()
				return errors.New("无法保存更新，请检查磁盘剩余空间。")
			}
			total += int64(n)
			u.mu.Lock()
			if ctx.Err() == nil {
				u.state.Received = total
			}
			u.mu.Unlock()
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil || ctx.Err() != nil {
			f.Close()
			return errUpdateOffline
		}
	}
	if errors.Join(f.Sync(), f.Close()) != nil {
		return errors.New("写入更新失败，请检查磁盘剩余空间。")
	}
	if total != r.Size || hex.EncodeToString(hash.Sum(nil)) != r.SHA256 || !r.Verify(u.publicKey, r.Signature) {
		return errUpdateIntegrity
	}
	return os.WriteFile(path+".sig", []byte(r.Signature), 0600)
}

func (u *clientUpdater) install(ctx context.Context, cancel context.CancelFunc, r clientRelease) {
	defer cancel()
	dir, err := os.MkdirTemp("", "allstack-update-")
	if err != nil {
		err = errors.New("无法创建更新目录，请检查可用空间和写入权限。")
	}
	name := "update.exe"
	if r.Platform == "macos-arm64" || r.Platform == "macos-x64" {
		name = "update.dmg"
	}
	file := filepath.Join(dir, name)
	handedOff := false
	defer func() {
		if dir != "" && !handedOff {
			_ = os.RemoveAll(dir)
		}
	}()
	if err == nil {
		err = u.download(ctx, r, file)
	}
	if err == nil {
		latest, e := u.check(ctx, r.Platform, desktopVersion)
		if e != nil {
			err = e
		} else if latest.ID != r.ID || latest.Artifact != r.Artifact || latest.URL != r.URL {
			err = errors.New("发布版本已变更，请重新检查更新。")
		}
	}
	u.mu.Lock()
	if ctx.Err() == context.Canceled {
		u.mu.Unlock()
		return
	}
	if ctx.Err() != nil {
		err = errUpdateOffline
	}
	u.cancel = nil
	if err == nil {
		u.state.Status = "installing"
		u.mu.Unlock()
		err = u.launch(file, r.Version, r.SHA256)
		if err == nil {
			handedOff = true
			u.quit()
			return
		}
		u.mu.Lock()
	}
	u.state.Status = "error"
	u.state.Message = err.Error()
	u.mu.Unlock()
}
func (u *clientUpdater) shutdown() {
	if u == nil {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.cancel != nil {
		u.cancel()
	}
}
