package worktree

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
)

// Digest reads the selected directory, including untracked and hidden files.
// Never use Git's index or HEAD here: neither necessarily represents what
// ran through the local checks. Do not invoke Git filters or follow links.
func Digest(ctx context.Context, dir string, excludeDirs ...string) (string, error) {
	files, err := Scan(ctx, dir, excludeDirs...)
	if err != nil {
		return "", err
	}
	return files.Digest()
}

// Scan returns the checked names and blob IDs, preserving exact spelling even
// on case-insensitive filesystems. A caller can reuse it for multi-file rules.
func Scan(ctx context.Context, dir string, excludeDirs ...string) (*Manifest, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if dir == "" {
		return nil, errors.New("请先选择本关的作品目录")
	}
	dir = filepath.Clean(dir)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("请选择可读取的作品目录，不能选择符号链接")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.New("无法打开作品目录，请检查访问权限")
	}
	defer root.Close()
	var snapshot Manifest
	count := 0
	var walk func(string) error
	walk = func(prefix string) error {
		directory, err := open(root, filepath.FromSlash(prefix))
		if err != nil {
			return errors.New("无法打开作品子目录，请检查权限")
		}
		defer directory.Close()
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			entries, err := directory.ReadDir(128)
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return errors.New("无法读取作品目录，请检查权限")
			}
			count += len(entries)
			if count > MaxEntries {
				return errors.New("作品目录条目过多，请只选择本关的作品目录")
			}
			for _, entry := range entries {
				if err := ctx.Err(); err != nil {
					return err
				}
				name := path.Join(prefix, entry.Name())
				if !SafePath(name) {
					return errors.New("作品路径无效或层级过深，请检查文件名及目录层级")
				}
				if entry.Type()&os.ModeSymlink != 0 {
					return fmt.Errorf("%s 是符号链接，请改用普通文件", name)
				}
				if Ignored(entry.Name(), entry.IsDir()) || slices.Contains(excludeDirs, name) {
					continue
				}
				if entry.IsDir() {
					if err := walk(name); err != nil {
						return err
					}
					continue
				}
				if !entry.Type().IsRegular() {
					return fmt.Errorf("%s 不是普通文件，请移出作品目录", name)
				}
				if err := snapshot.addFile(root, name); err != nil {
					return fmt.Errorf("%s：%w", name, err)
				}
			}
		}
	}
	if err := walk("."); err != nil {
		return nil, err
	}
	return &snapshot, nil
}

func (m *Manifest) addFile(root *os.Root, name string) error {
	f, err := open(root, filepath.FromSlash(name))
	if err != nil {
		return errors.New("无法打开文件，请检查权限")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("请使用可读取的普通文件")
	}
	if err := m.checkSize(info.Size()); err != nil {
		return err
	}
	id, err := blobID(f, info.Size())
	if err != nil {
		return err
	}
	after, err := f.Stat()
	if err != nil || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return errors.New("读取时文件发生变化，请保存后重新验收")
	}
	return m.Add(name, Blob{id, info.Size()})
}
