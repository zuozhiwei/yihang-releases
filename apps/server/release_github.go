package main

import (
	"allstack/internal/desktopupdate"
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The two existing GitHub tags predate Intel support. Never accept a
// missing Intel package on any newer tag, even during a re-import.
func platformsForRelease(version string) []string {
	platforms := []string{"windows-x64", "windows-x64-portable", "macos-arm64"}
	if version == "26.12.25-beta.1" || version == bridgeVersion {
		return platforms
	}
	return append(platforms, "macos-x64")
}

type githubReleaseAsset struct {
	Name, State, Digest string
	Size, ID            int64
	URL                 string `json:"browser_download_url"`
}

type githubReleaseInfo struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Body              string
	Assets            []githubReleaseAsset
}

func readReleaseTag(w http.ResponseWriter, r *http.Request) (string, error) {
	var input struct {
		Tag string `json:"tag"`
	}
	if err := decode(w, r, &input); err != nil {
		return "", err
	}
	version := strings.TrimPrefix(strings.TrimSpace(input.Tag), "v")
	if desktopupdate.GitHubFilename("windows-x64", version) == "" {
		return "", bad("请输入 GitHub 标签，例如 v26.12.25-beta.2。")
	}
	return version, nil
}

// Only administrators fetch metadata by tag. Reading the public feed, loading
// the homepage and checking for updates never consume GitHub API requests.
func (a *app) githubRelease(ctx context.Context, version string) (githubReleaseInfo, error) {
	var release githubReleaseInfo
	if desktopupdate.GitHubFilename("windows-x64", version) == "" {
		return release, bad("无效的发布版本。")
	}
	path := githubAPI + "/repos/" + desktopupdate.GitHubRepo + "/releases/tags/v" + version
	if err := a.github.requestLimit(ctx, "GET", path, a.github.token, nil, &release, 512<<10); err != nil {
		return release, failure{502, "RELEASE_UNAVAILABLE", "无法读取 GitHub Release。请核对标签、公开状态和网络，再重试。"}
	}
	if release.Draft || release.Tag != "v"+version || release.Prerelease != strings.Contains(version, "-beta.") {
		return release, conflict("GitHub 标签或预发布状态与版本号不符。")
	}
	return release, nil
}

func (release githubReleaseInfo) asset(platform, suffix string) (githubReleaseAsset, error) {
	version := strings.TrimPrefix(release.Tag, "v")
	name := desktopupdate.GitHubFilename(platform, version) + suffix
	target := desktopupdate.GitHubURL(platform, version) + suffix
	var found githubReleaseAsset
	for _, asset := range release.Assets {
		if asset.Name != name {
			continue
		}
		if found.Name != "" || asset.State != "uploaded" || asset.URL != target || asset.Size < 1 ||
			asset.Size > desktopupdate.MaxSize || !strings.HasPrefix(asset.Digest, "sha256:") {
			return found, conflict("请核对 GitHub 上的文件、下载地址和校验值。")
		}
		found = asset
	}
	if found.Name == "" {
		return found, conflict("GitHub Release 缺少 " + name + "。")
	}
	return found, nil
}

// The server downloads only the small detached signature. GitHub hashes the
// installer on upload. Verify its digest, size, platform and version together.
func (a *app) githubPackage(ctx context.Context, release githubReleaseInfo, platform string) (desktopRelease, error) {
	var item desktopRelease
	pkg, err := release.asset(platform, "")
	if err != nil {
		return item, err
	}
	sig, err := release.asset(platform, ".sig")
	if err != nil {
		return item, err
	}
	if sig.ID <= 0 || sig.Size < 88 || sig.Size > 89 {
		return item, conflict("GitHub 更新签名文件大小不正确。")
	}
	// Use the public API for the small file too. No site or GitHub credentials
	// accompany this request or its redirect to GitHub storage.
	assetURL := fmt.Sprintf("%s/repos/%s/releases/assets/%d", githubAPI, desktopupdate.GitHubRepo, sig.ID)
	req, err := http.NewRequestWithContext(ctx, "GET", assetURL, nil)
	if err != nil {
		return item, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Accept", "application/octet-stream")
	client := &http.Client{Transport: a.github.client.Transport, Timeout: 10 * time.Second, CheckRedirect: desktopupdate.AssetRedirect}
	res, err := client.Do(req)
	unavailable := failure{502, "SIGNATURE_UNAVAILABLE", "无法读取 GitHub 更新签名，请检查附件和网络后重试。"}
	if err != nil {
		return item, unavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return item, unavailable
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 90))
	if err != nil || int64(len(raw)) != sig.Size || fmt.Sprintf("sha256:%x", sha256.Sum256(raw)) != sig.Digest {
		return item, conflict("GitHub 签名文件摘要不匹配。")
	}
	item = desktopRelease{
		Platform: platform, Version: strings.TrimPrefix(release.Tag, "v"), Filename: pkg.Name,
		URL: pkg.URL, GitHub: true, Size: pkg.Size, SHA256: strings.TrimPrefix(pkg.Digest, "sha256:"),
		Signature: strings.TrimSpace(string(raw)), Notes: strings.TrimSpace(release.Body),
	}
	if item.Signature == "" || !item.signatureValid(a.releaseKey) {
		return item, conflict("安装包签名无效，请核对平台、版本和文件。")
	}
	return item, nil
}

func (a *app) importGitHubRelease(w http.ResponseWriter, r *http.Request, actor user) error {
	version, err := readReleaseTag(w, r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	release, err := a.githubRelease(ctx, version)
	if err != nil {
		return err
	}
	if utf8.RuneCountInString(release.Body) > 2000 || strings.ContainsRune(release.Body, 0) {
		return bad("请把 GitHub 更新说明控制在 2000 字以内。")
	}
	platforms := platformsForRelease(version)
	items := make([]desktopRelease, len(platforms))
	var group sync.WaitGroup
	errs := make([]error, len(items))
	for i, platform := range platforms {
		group.Go(func() {
			items[i], errs[i] = a.githubPackage(ctx, release, platform)
		})
	}
	group.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	err = mutation(ctx, a.db, func(tx *sql.Tx) error {
		for i, item := range items {
			id, err := identifier()
			if err != nil {
				return err
			}
			// An exact local match keeps its immutable ID and local bytes for
			// old updaters. Re-import never changes live links or replaces bytes.
			row := tx.QueryRowContext(ctx, `INSERT INTO desktop_releases
				(id,platform,version,filename,size,sha256,signature,notes,github,local_copy)
				VALUES(?,?,?,?,?,?,?,?,1,0)
				ON CONFLICT(platform,version) DO UPDATE SET github=1,filename=excluded.filename,
					notes=CASE WHEN published=1 THEN desktop_releases.notes ELSE excluded.notes END
				WHERE desktop_releases.sha256=excluded.sha256 AND desktop_releases.size=excluded.size
					AND desktop_releases.signature=excluded.signature AND (published=0 OR github=1)
				RETURNING id,platform,version,filename,size,sha256,signature,notes,published,created_at,github,local_copy`,
				id, item.Platform, item.Version, item.Filename, item.Size, item.SHA256, item.Signature, item.Notes)
			stored, err := scanRelease(row)
			if err == missing() {
				return conflict("同版本的本地文件正在发布或与 GitHub 的签名不一致，未改动版本记录。")
			}
			if err != nil {
				return err
			}
			items[i] = stored
			if err := audited(ctx, tx, actor, "release.github.import", stored.ID, stored.auditDetail()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return writeList(w, items)
}

// Recheck the public tag before switching any live links. No network calls
// occur inside the SQLite transaction. Existing verified signatures are pinned.
func (a *app) checkGitHubAssets(ctx context.Context, items []desktopRelease) error {
	release, err := a.githubRelease(ctx, items[0].Version)
	if err != nil {
		return err
	}
	for _, item := range items {
		asset, err := release.asset(item.Platform, "")
		if err != nil {
			return err
		}
		if !item.GitHub || item.Version != items[0].Version || item.URL != asset.URL || asset.Size != item.Size ||
			asset.Digest != "sha256:"+item.SHA256 {
			return conflict("GitHub 附件与已导入的记录不一致，请检查版本。")
		}
	}
	return nil
}

func (a *app) publishGitHubRelease(w http.ResponseWriter, r *http.Request, actor user) error {
	version, err := readReleaseTag(w, r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	items, err := readRows(ctx, a.db, selectRelease+" WHERE github=1 AND version=?", func(rows *sql.Rows) (desktopRelease, error) {
		return scanRelease(rows)
	}, version)
	if err != nil {
		return err
	}
	platforms := platformsForRelease(version)
	if len(items) != len(platforms) {
		return conflict("请先导入此版本的全部安装包。")
	}
	if err := a.checkGitHubAssets(ctx, items); err != nil {
		return err
	}
	for _, item := range items {
		if err := a.verifyRelease(item); err != nil {
			return err
		}
	}
	err = mutation(ctx, a.db, func(tx *sql.Tx) error {
		for _, item := range items {
			if err := publishRelease(ctx, tx, actor, item, true); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
