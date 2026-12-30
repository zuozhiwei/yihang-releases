package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"allstack/internal/acceptance"
	"allstack/internal/content"
	"allstack/internal/worktree"
)

// The caller has already resolved a PR or commit and walked the chosen
// directory at that commit. Never resolve a branch or PR again while reading.
func (g *github) pinnedTree(ctx context.Context, v verification, digest string, excludeDirs ...string) (string, *worktree.Manifest, error) {
	if !worktree.ValidDigest(digest) {
		return "", nil, failure{422, "WORKTREE_MISMATCH", "缺少本次验收的作品版本，请在桌面端重新验收并同步。"}
	}
	ref, err := parseGitHub(v.Repository, v.CommitSHA)
	if err != nil || v.Repository != githubRoot+ref.name() || !fullSHA.MatchString(v.treeSHA) || !fullSHA.MatchString(v.CommitSHA) {
		return "", nil, verificationPending
	}
	base := githubAPI + "/repos/" + ref.name() + "/git/"
	files, err := g.readWorktree(ctx, base, v.treeSHA, excludeDirs...)
	return base, files, err
}

func (g *github) readBlob(ctx context.Context, base string, b worktree.Blob) ([]byte, error) {
	var blob struct {
		SHA      string `json:"sha"`
		Encoding string `json:"encoding"`
		Size     *int64 `json:"size"`
		Content  []byte `json:"content"`
	}
	// The manifest bounds the byte size. Allow room for the base64 JSON with
	// GitHub's line breaks and envelope while keeping tiny objects cheap.
	limit := b.Size*3/2 + 8192
	if err := g.requestLimit(ctx, http.MethodGet, base+"blobs/"+b.SHA, g.token, nil, &blob, limit); err != nil {
		return nil, err
	}
	if blob.Encoding != "base64" || blob.Content == nil || blob.Size == nil || *blob.Size != b.Size || int64(len(blob.Content)) != b.Size ||
		!strings.EqualFold(blob.SHA, b.SHA) || worktree.BlobID(blob.Content) != b.SHA {
		return nil, verificationPending
	}
	return blob.Content, nil
}

func checkPinnedFiles(ctx context.Context, rule json.RawMessage, files *worktree.Manifest, load func(worktree.Blob) ([]byte, error)) error {
	result, err := acceptance.CheckCommittedFiles(ctx, rule, files, load)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return verificationPending
	}
	if err != nil {
		return err
	}
	if result.Status != acceptance.Passed {
		return failure{422, "REMOTE_CHECK_FAILED", "GitHub 提交未通过复查（" + result.CaseID + "）：" + result.Message + "。请修正后重新验收，并推送对应版本。"}
	}
	return nil
}

func checkPinnedDigest(files *worktree.Manifest, digest string) error {
	actual, err := files.Digest()
	if err != nil {
		return failure{422, "WORKTREE_MISMATCH", err.Error()}
	}
	if actual != digest {
		return failure{422, "WORKTREE_MISMATCH", "GitHub 版本和本地验收目录的文件不一致。请核对目录、遗漏文件和换行符，保存后重新验收，推送并粘贴对应的提交链接。"}
	}
	return nil
}

// Static checks read only the files that a declarative rule inspects.
func (g *github) verifyWorktree(ctx context.Context, verified verification, task content.Record, digest string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	base, files, err := g.pinnedTree(ctx, verified, digest, worktree.BuildOutputs(task.ID)...)
	if err != nil {
		return err
	}
	cache := map[string][]byte{}
	err = checkPinnedFiles(ctx, task.Rule, files, func(b worktree.Blob) ([]byte, error) {
		if data, ok := cache[b.SHA]; ok {
			if int64(len(data)) != b.Size {
				return nil, verificationPending
			}
			return data, nil
		}
		data, err := g.readBlob(ctx, base, b)
		if err == nil {
			cache[b.SHA] = data
		}
		return data, err
	})
	if err != nil {
		return err
	}
	return checkPinnedDigest(files, digest)
}

func (g *github) readWorktree(ctx context.Context, base, tree string, excludeDirs ...string) (*worktree.Manifest, error) {
	var data struct {
		SHA       string `json:"sha"`
		Truncated bool   `json:"truncated"`
		Tree      []struct {
			Path, Mode, Type, SHA string
			Size                  *int64 `json:"size"`
		} `json:"tree"`
	}
	if err := g.request(ctx, http.MethodGet, base+"trees/"+tree+"?recursive=1", g.token, nil, &data); err != nil {
		return nil, err
	}
	if !strings.EqualFold(data.SHA, tree) || data.Tree == nil {
		return nil, verificationPending
	}
	if data.Truncated || len(data.Tree) > worktree.MaxEntries {
		return nil, failure{422, "GITHUB_WORKTREE_INVALID", "目录过大，无法完整核对。请只提交本关作品目录后重试。"}
	}
	files := worktree.Manifest{ExcludedDirs: excludeDirs}
	seen := make(map[string]bool, len(data.Tree))
	for _, e := range data.Tree {
		if !worktree.SafePath(e.Path) || seen[e.Path] {
			return nil, failure{422, "GITHUB_WORKTREE_INVALID", "提交中含无效或重复路径，请整理作品目录后重新提交。"}
		}
		seen[e.Path] = true
		if !fullSHA.MatchString(e.SHA) {
			return nil, verificationPending
		}
		switch {
		case e.Type == "tree" && e.Mode == "040000":
			// An explicit tree entry alone is not proof of a non-empty directory.
		case e.Type == "blob" && (e.Mode == "100644" || e.Mode == "100755"):
			if e.Size == nil {
				return nil, verificationPending
			}
			if err := files.Add(e.Path, worktree.Blob{SHA: e.SHA, Size: *e.Size}); err != nil {
				return nil, failure{422, "GITHUB_WORKTREE_INVALID", err.Error()}
			}
		default:
			return nil, failure{422, "GITHUB_WORKTREE_INVALID", "作品中含符号链接、子模块或特殊文件。请改用普通文件后重新验收并提交。"}
		}
	}
	return &files, nil
}
