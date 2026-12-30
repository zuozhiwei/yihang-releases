package main

import (
	"allstack/internal/desktopupdate"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/mod/semver"
)

type desktopRelease struct {
	ID        string `json:"id"`
	Platform  string `json:"platform"`
	Version   string `json:"version"`
	Filename  string `json:"filename"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Signature string `json:"signature,omitempty"`
	Notes     string `json:"notes"`
	Published bool   `json:"published"`
	CreatedAt string `json:"createdAt"`
	URL       string `json:"url"`
	GitHub    bool   `json:"github,omitempty"`
	LocalCopy bool   `json:"localCopy,omitempty"`
}

func (a *app) releaseRoutes(m *http.ServeMux) {
	route(m, "GET /api/releases", func(w http.ResponseWriter, r *http.Request) error {
		return a.listReleases(w, r, true)
	})
	route(m, "GET /downloads/{id}/{filename}", func(w http.ResponseWriter, r *http.Request) error {
		return a.downloadRelease(w, r, true)
	})
	route(m, "GET /api/admin/releases", a.admin(func(w http.ResponseWriter, r *http.Request, _ user) error {
		return a.listReleases(w, r, false)
	}))
	route(m, "GET /api/admin/releases/{id}/download", a.admin(func(w http.ResponseWriter, r *http.Request, _ user) error {
		return a.downloadRelease(w, r, false)
	}))
	route(m, "POST /api/admin/releases", a.admin(a.uploadRelease))
	route(m, "POST /api/admin/releases/github/import", a.admin(a.importGitHubRelease))
	route(m, "POST /api/admin/releases/github/publish", a.admin(a.publishGitHubRelease))
	route(m, "POST /api/admin/releases/{id}/publish", a.admin(a.setReleasePublished(true)))
	route(m, "POST /api/admin/releases/{id}/unpublish", a.admin(a.setReleasePublished(false)))
	route(m, "DELETE /api/admin/releases/{id}", a.admin(a.deleteRelease))
}

const selectRelease = `SELECT id,platform,version,filename,size,sha256,signature,notes,published,created_at,github,local_copy FROM desktop_releases`

func scanRelease(row interface{ Scan(...any) error }) (desktopRelease, error) {
	var item desktopRelease
	err := row.Scan(&item.ID, &item.Platform, &item.Version, &item.Filename, &item.Size, &item.SHA256, &item.Signature, &item.Notes, &item.Published, &item.CreatedAt, &item.GitHub, &item.LocalCopy)
	if item.GitHub {
		item.URL = desktopupdate.GitHubURL(item.Platform, item.Version)
	} else if item.Published {
		item.URL = "/downloads/" + item.ID + "/" + url.PathEscape(item.Filename)
	}
	return item, databaseError(err)
}

func (a *app) release(ctx context.Context, id string) (desktopRelease, error) {
	return scanRelease(a.db.QueryRowContext(ctx, selectRelease+" WHERE id=?", id))
}

// Never resolve a client-supplied filename or URL as a filesystem path.
func (a *app) releasePath(item desktopRelease) string {
	return filepath.Join(a.releaseDir, item.ID+".bin")
}

func (a *app) hasReleaseFile(item desktopRelease) bool {
	info, err := os.Lstat(a.releasePath(item))
	return err == nil && info.Mode().IsRegular() && info.Size() == item.Size
}

func (a *app) releaseList(ctx context.Context, public bool, channel string) ([]desktopRelease, error) {
	query := selectRelease
	if public {
		query += " WHERE published=1"
		switch channel {
		case "stable":
			query += " AND preview=0"
		case "beta":
			query += " AND preview=1"
		case "", "all": // Released Beta clients request ?channel=all. Both see the homepage packages.
		default:
			return nil, bad("未知版本渠道。")
		}
	}
	items, err := readRows(ctx, a.db, query+" ORDER BY created_at DESC,rowid DESC",
		func(rows *sql.Rows) (desktopRelease, error) { return scanRelease(rows) })
	if err != nil {
		return nil, err
	}
	if public {
		available := items[:0]
		for _, item := range items {
			if item.GitHub && item.URL != "" && item.Signature != "" && item.signatureValid(a.releaseKey) ||
				!item.GitHub && a.hasReleaseFile(item) {
				available = append(available, item)
			}
		}
		items = available
	}
	return items, nil
}

func (a *app) listReleases(w http.ResponseWriter, r *http.Request, public bool) error {
	items, err := a.releaseList(r.Context(), public, r.URL.Query().Get("channel"))
	if err != nil {
		return err
	}
	// Beta.1 always asks for channel=all and constructs its own same-origin
	// download path. A later remote-only release must not strand these clients.
	if public && r.URL.Query().Get("channel") == "all" && r.URL.Query().Get("delivery") == "" {
		legacy := items[:0]
		for _, active := range items {
			if active.LocalCopy {
				legacy = append(legacy, active)
			} else if bridge, ok := a.legacyRelease(r.Context(), active); ok {
				legacy = append(legacy, bridge)
			}
		}
		items = legacy
	}
	return writeList(w, items)
}

const bridgeVersion = "26.12.25-beta.2"

// Only a later active version enables the signed Beta.1 -> Beta.2 bridge.
// Withdrawing the platform or rolling back below it disables it immediately.
func (a *app) legacyRelease(ctx context.Context, active desktopRelease) (desktopRelease, bool) {
	if !active.Published || !active.GitHub || active.LocalCopy || semver.Compare("v"+active.Version, "v"+bridgeVersion) <= 0 {
		return desktopRelease{}, false
	}
	item, err := scanRelease(a.db.QueryRowContext(ctx, selectRelease+" WHERE platform=? AND version=? AND github=1 AND local_copy=1", active.Platform, bridgeVersion))
	if err != nil || item.Signature == "" || !item.signatureValid(a.releaseKey) || !a.hasReleaseFile(item) {
		return desktopRelease{}, false
	}
	item.Published = true
	return item, true
}

func (a *app) downloadRelease(w http.ResponseWriter, r *http.Request, public bool) error {
	item, err := a.release(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	if public {
		if item.Filename != r.PathValue("filename") {
			return missing()
		}
		if !item.Published {
			if item.Version != bridgeVersion || !item.GitHub || !item.LocalCopy {
				return missing()
			}
			active, err := scanRelease(a.db.QueryRowContext(r.Context(), selectRelease+" WHERE platform=? AND published=1", item.Platform))
			bridge, ok := a.legacyRelease(r.Context(), active)
			if err != nil || !ok || bridge.ID != item.ID {
				return missing()
			}
		}
	}
	if !item.LocalCopy {
		if !public || !item.GitHub || item.URL == "" {
			return missing()
		}
		http.Redirect(w, r, item.URL, http.StatusFound)
		return nil
	}
	if !a.hasReleaseFile(item) {
		return missing()
	}
	file, err := os.Open(a.releasePath(item))
	if err != nil {
		if os.IsNotExist(err) {
			return missing()
		}
		return err
	}
	defer file.Close()
	// The JSON API has a short write timeout. Give large downloads their own
	// deadline and let ServeContent handle HEAD, conditional and range requests.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Hour))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": item.Filename}))
	w.Header().Set("ETag", `"`+item.SHA256+`"`)
	http.ServeContent(w, r, item.Filename, time.Time{}, file)
	return nil
}

func (item desktopRelease) signatureValid(key string) bool {
	// Older packages can still be downloaded manually or restored on the homepage.
	if item.Signature == "" {
		return true
	}
	artifact := desktopupdate.Artifact{Platform: item.Platform, Version: item.Version, Size: item.Size, SHA256: item.SHA256}
	return artifact.Verify(key, item.Signature)
}

func (a *app) verifyRelease(item desktopRelease) error {
	if (item.GitHub && item.Signature == "") || !item.signatureValid(a.releaseKey) {
		return conflict("更新签名无效，请重新上传与安装包匹配的签名。")
	}
	if !item.LocalCopy && item.GitHub {
		return nil
	}
	if !a.hasReleaseFile(item) {
		return conflict("安装包缺失或大小不一致，请核对存储目录。")
	}
	file, err := os.Open(a.releasePath(item))
	if err != nil {
		return err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return err
	}
	if hex.EncodeToString(digest.Sum(nil)) != item.SHA256 {
		return conflict("安装包校验失败，请重新上传。")
	}
	return nil
}

func (item desktopRelease) auditDetail() string {
	return fmt.Sprintf("%s v%s SHA-256 %s", item.Platform, item.Version, item.SHA256)
}

func publishRelease(ctx context.Context, tx *sql.Tx, actor user, item desktopRelease, publish bool) error {
	action := "release.unpublish"
	if publish {
		action = "release.publish"
		if _, err := tx.ExecContext(ctx, "UPDATE desktop_releases SET published=0 WHERE platform=? AND published=1", item.Platform); err != nil {
			return err
		}
	}
	var id string
	if err := tx.QueryRowContext(ctx, "UPDATE desktop_releases SET published=? WHERE id=? AND github=? RETURNING id", publish, item.ID, item.GitHub).Scan(&id); err != nil {
		return databaseError(err)
	}
	return audited(ctx, tx, actor, action, item.ID, item.auditDetail())
}

func (a *app) setReleasePublished(publish bool) actorEndpoint {
	return func(w http.ResponseWriter, r *http.Request, actor user) error {
		ctx := r.Context()
		item, err := a.release(ctx, r.PathValue("id"))
		if err != nil {
			return err
		}
		if publish {
			// Verify before taking the SQLite transaction. The immutable ID
			// cannot be reused, and a concurrent deletion rolls back the swap.
			if item.GitHub {
				if err := a.checkGitHubAssets(ctx, []desktopRelease{item}); err != nil {
					return err
				}
			}
			if err := a.verifyRelease(item); err != nil {
				return err
			}
		}
		err = mutation(ctx, a.db, func(tx *sql.Tx) error {
			return publishRelease(ctx, tx, actor, item, publish)
		})
		if err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

func (a *app) deleteRelease(w http.ResponseWriter, r *http.Request, actor user) error {
	ctx := r.Context()
	item, err := a.release(ctx, r.PathValue("id"))
	if err != nil {
		return err
	}
	err = mutation(ctx, a.db, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "DELETE FROM desktop_releases WHERE id=? AND published=0", item.ID)
		if err != nil {
			return err
		}
		if count, err := result.RowsAffected(); err != nil {
			return err
		} else if count != 1 {
			return conflict("请先下架要删除的版本。")
		}
		return audited(ctx, tx, actor, "release.delete", item.ID, item.auditDetail())
	})
	if err != nil {
		return err
	}
	// Once unreferenced, a file cannot be served, even if cleanup needs retrying.
	if item.LocalCopy {
		if err := os.Remove(a.releasePath(item)); err != nil && !os.IsNotExist(err) {
			log.Printf("请清理已删除版本的安装包 %s: %v", item.ID, err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
