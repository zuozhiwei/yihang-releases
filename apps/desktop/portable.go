package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var portable *portableBundle
var startupAlert func(string)

type portableBundle struct {
	catalog, runner, runnerID, endpoint string
}

func (b *portableBundle) open(ctx context.Context, dir string) (*Desktop, error) {
	root := learningDir(dir, "数据")
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	writeError := func(err error) error {
		return fmt.Errorf("无法在程序旁保存学习记录。请把便携版和已有的「%s」数据文件夹一起移到可写的文件夹，再重新打开。\n\n%w", filepath.Base(root), err)
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, writeError(err)
	}
	// SQLite needs a real file for the immutable snapshot. Read it once and
	// remove it before showing the window. Never replace a learner's database.
	snapshot, err := os.CreateTemp(root, ".catalog-*.db")
	if err != nil {
		return nil, writeError(err)
	}
	defer os.Remove(snapshot.Name())
	_, writeErr := snapshot.WriteString(b.catalog)
	if err := errors.Join(writeErr, snapshot.Close()); err != nil {
		return nil, writeError(err)
	}
	endpoint := strings.TrimSpace(b.endpoint)
	if endpoint == "" {
		endpoint = defaultServer
	}
	d, err := configuredDesktop(ctx, root, endpoint, os.Getenv("ALLSTACK_API"), os.Getenv("ALLSTACK_RUNNER"))
	if err != nil {
		return nil, fmt.Errorf("无法打开便携版学习记录，请检查数据文件夹及剩余空间。\n\n%w", err)
	}
	if err := d.loadResources(ctx, snapshot.Name(), !officialBuild); err != nil {
		d.close()
		return nil, fmt.Errorf("读取内置离线课程库失败：%w", err)
	}
	d.portableCache = filepath.Join(cache, "AllstackPortable")
	if d.runner.RunnerDir == "" {
		d.runner.PrepareRunner = func(ctx context.Context) (string, error) {
			dir, err := b.prepareRunner(ctx, d.portableCache)
			if err != nil {
				return "", fmt.Errorf("无法准备网页验收组件，请检查本机缓存目录和剩余空间。%w", err)
			}
			return dir, nil
		}
	}
	return d, nil
}

// Keep the large, replaceable browser binaries off the learner's drive.
// Only a completed extraction is ever visible under the versioned path.
func (b *portableBundle) prepareRunner(ctx context.Context, cache string) (string, error) {
	archive, err := zip.NewReader(strings.NewReader(b.runner), int64(len(b.runner)))
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(b.runnerID)
	if len(id) != 64 || strings.Trim(id, "0123456789abcdef") != "" {
		return "", errors.New("网页验收组件版本无效")
	}
	target := filepath.Join(cache, "runner-"+id[:16])
	for _, f := range archive.File {
		if !fs.ValidPath(f.Name) || !filepath.IsLocal(f.Name) || !f.Mode().IsRegular() || strings.Contains(f.Name, "\\") {
			return "", errors.New("网页验收组件路径无效")
		}
	}
	complete := func(dir string) bool {
		for _, f := range archive.File {
			info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(f.Name)))
			if err != nil || !info.Mode().IsRegular() || uint64(info.Size()) != f.UncompressedSize64 {
				return false
			}
		}
		return len(archive.File) > 0
	}
	if complete(target) {
		return target, nil
	}
	if err := os.MkdirAll(cache, 0700); err != nil {
		return "", err
	}
	temp, err := os.MkdirTemp(cache, ".runner-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temp)
	fresh := filepath.Join(temp, "files")
	if err := os.CopyFS(fresh, archive); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !complete(fresh) {
		return "", errors.New("网页验收组件不完整")
	}
	// Another instance may have finished while we were unpacking.
	if complete(target) {
		return target, nil
	}
	if err := os.Rename(target, filepath.Join(temp, "incomplete")); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if err := os.Rename(fresh, target); err != nil && !complete(target) {
		return "", err
	}
	return target, nil
}
