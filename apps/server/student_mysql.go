package main

import (
	"context"
	"encoding/json"
	"time"

	"allstack/internal/replaydb"
	"allstack/internal/worktree"
)

// No address, connection string, password or database result is needed here.
// Read only selected, immutable Git blobs. Never run submitted SQL on the API.
func (g *github) checkStudentMySQL(ctx context.Context, v verification, digest string, rule json.RawMessage) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	base, manifest, err := g.pinnedTree(ctx, v, digest)
	if err != nil {
		return err
	}
	actual, err := manifest.Digest()
	if err != nil {
		return failure{422, "WORKTREE_MISMATCH", err.Error()}
	}
	if digest == actual {
		return failure{422, "SELF_TEST_OUTDATED", "请使用新版桌面端重新验收 MySQL 练习库和提交文件，再同步后提交。"}
	}
	if replaydb.StudentDigest(actual) != digest {
		return failure{422, "WORKTREE_MISMATCH", "GitHub 文件与本次 MySQL 验收的作品目录不一致。请核对目录和提交版本，重新验收后提交。"}
	}
	cache := map[string][]byte{}
	read := func(b worktree.Blob) ([]byte, error) {
		if data, ok := cache[b.SHA]; ok && int64(len(data)) == b.Size {
			return data, nil
		}
		data, err := g.readBlob(ctx, base, b)
		if err == nil {
			cache[b.SHA] = data
		}
		return data, err
	}
	if err = checkPinnedFiles(ctx, rule, manifest, read); err != nil {
		return err
	}
	scripts := map[string][]byte{}
	for name, limit := range replaydb.StudentScripts(rule) {
		blob, ok := manifest.File(name)
		if !ok {
			continue
		}
		if blob.Size > limit {
			return failure{422, "REMOTE_CHECK_FAILED", name + " 超出练习脚本的大小限制。"}
		}
		scripts[name], err = read(blob)
		if err != nil {
			return err
		}
	}
	if err := replaydb.CheckStudentFiles(rule, scripts); err != nil {
		return failure{422, "REMOTE_CHECK_FAILED", err.Error()}
	}
	return nil
}
