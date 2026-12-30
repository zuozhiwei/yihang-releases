package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"allstack/internal/content"
	"allstack/internal/worktree"
)

const (
	maxReplayObjects  = 128
	maxReplayBytes    = 40 << 20
	replayBlobReaders = 4
)

// downloadWorktree returns a read-only in-memory snapshot of the selected
// commit subtree. Duplicate paths are rejected by readWorktree, and files
// backed by the same object share their bytes. No host checkout is created.
func (g *github) downloadWorktree(ctx context.Context, v verification, digest string, task content.Record) (map[string][]byte, error) {
	ctx, stop := context.WithTimeout(ctx, 45*time.Second)
	defer stop()
	base, manifest, err := g.pinnedTree(ctx, v, digest, worktree.BuildOutputs(task.ID)...)
	if err != nil {
		return nil, err
	}
	// Reject stale or incomplete evidence before spending requests on blobs.
	if err := checkPinnedDigest(manifest, digest); err != nil {
		return nil, err
	}

	type object struct {
		blob worktree.Blob
		data []byte
	}
	objects := make(map[string]*object)
	var total int64
	paths := manifest.Paths()
	for _, name := range paths {
		b, _ := manifest.File(name)
		total += b.Size
		if prev, ok := objects[b.SHA]; ok {
			if prev.blob.Size != b.Size {
				return nil, verificationPending
			}
		} else {
			objects[b.SHA] = &object{blob: b}
		}
		// Count repeated data toward the expanded size as well.
		if len(objects) > maxReplayObjects || total > maxReplayBytes {
			return nil, failure{422, "GITHUB_WORKTREE_INVALID", "隔离复验支持最多 128 份不同的文件内容、合计 40 MiB。请只保留本关源码、依赖清单和必要的练习数据，重新验收后提交。"}
		}
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	jobs := make(chan *object, len(objects))
	for _, obj := range objects {
		jobs <- obj
	}
	close(jobs)
	var readers sync.WaitGroup
	for range min(replayBlobReaders, len(objects)) {
		readers.Go(func() {
			for obj := range jobs {
				if ctx.Err() != nil {
					return
				}
				data, err := g.readBlob(ctx, base, obj.blob)
				if err != nil {
					cancel(err)
					return
				}
				obj.data = data
			}
		})
	}
	readers.Wait()
	if err := context.Cause(ctx); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, verificationPending
		}
		return nil, err
	}
	if len(task.Rule) > 0 {
		err := checkPinnedFiles(ctx, task.Rule, manifest, func(b worktree.Blob) ([]byte, error) { return objects[b.SHA].data, nil })
		if err != nil {
			return nil, err
		}
	}
	result := make(map[string][]byte, len(paths))
	for _, name := range paths {
		b, _ := manifest.File(name)
		result[name] = objects[b.SHA].data
	}
	return result, nil
}
