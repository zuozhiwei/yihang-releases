package acceptance

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"allstack/internal/worktree"
	"allstack/internal/zipcheck"
)

func checkLocalZIP(ctx context.Context, c rule, dir string, files *worktree.Manifest) Result {
	if dir == "" {
		return result(c.ID, EnvironmentNotReady, "请选择同时包含压缩包和解压文件夹的作品目录")
	}
	if files == nil {
		var err error
		files, err = worktree.Scan(ctx, dir)
		if err != nil {
			return result(c.ID, AssertionFailed, err.Error())
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return result(c.ID, EnvironmentNotReady, "无法打开所选作品目录")
	}
	defer root.Close()
	out, err := checkZIP(ctx, c, files, func(name string, b worktree.Blob) ([]byte, error) {
		file, err := openProjectFile(root, filepath.FromSlash(name))
		if err != nil {
			return nil, err
		}
		defer file.Close()
		if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() != b.Size {
			return nil, errors.New("文件发生变化")
		}
		return io.ReadAll(io.LimitReader(file, b.Size+1))
	})
	if err != nil {
		return result(c.ID, AssertionFailed, "作品文件无法读取或已发生变化，请保存后重试")
	}
	return out
}

// Only read the ZIP and the named restored file. Both the local scan and the
// pinned Git tree supply the same case-sensitive manifest. Never extract to disk.
func checkZIP(ctx context.Context, c rule, files *worktree.Manifest, load func(string, worktree.Blob) ([]byte, error)) (Result, error) {
	fail := func(msg string) (Result, error) { return result(c.ID, AssertionFailed, msg), nil }
	archive, ok := files.File(c.Path)
	if !ok {
		return fail("没找到 " + c.Path + "，请检查文件名，并选择包含压缩包的作品目录")
	}
	if archive.Size > zipcheck.MaxArchive {
		return fail(c.Path + " 超过 1 MiB，请只压缩 " + c.Entry)
	}
	packed, err := load(c.Path, archive)
	if err != nil {
		return Result{}, err
	}
	if int64(len(packed)) != archive.Size || worktree.BlobID(packed) != archive.SHA {
		return fail(c.Path + " 已发生变化，请重新验收")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	original, err := zipcheck.Read(packed, c.Fields)
	if err != nil {
		return fail(c.Path + "：" + err.Error())
	}
	prefix := c.Restored + "/"
	name := prefix + c.Entry
	restored, ok := files.File(name)
	if !ok {
		return fail("没找到 " + name + "。打开 " + c.Restored + " 文件夹后应该能直接看到 " + c.Entry + "，请检查解压位置和文件名")
	}
	for _, file := range files.Paths() {
		if strings.HasPrefix(file, prefix) && file != name {
			return fail(c.Restored + " 文件夹里还有其他文件。请把压缩包解压到空文件夹，只保留 " + c.Entry)
		}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	changed := name + " 和压缩包里的文件不一致。请从这次的压缩包重新解压，解压后不要另存或修改文件"
	if restored.Size != int64(len(original)) {
		return fail(changed)
	}
	data, err := load(name, restored)
	if err != nil {
		return Result{}, err
	}
	if !bytes.Equal(data, original) || worktree.BlobID(data) != restored.SHA {
		return fail(changed)
	}
	return result(c.ID, Passed, fmt.Sprintf("%s 里只有一份作业文件 %s，正文正确，与 %s 完全一致", c.Path, c.Entry, name)), nil
}
