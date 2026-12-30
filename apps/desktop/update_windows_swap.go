package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Keep this part independent of Win32 so the file transaction can also run in
// tests on the Mac build host. Only package files move, never an entire app
// directory that could also contain WebView or learner data.
func windowsPayload(exe string, portableBuild bool) (string, []string, error) {
	if !filepath.IsAbs(exe) || !strings.EqualFold(filepath.Ext(exe), ".exe") {
		return "", nil, errors.New("无法识别当前 Windows 程序")
	}
	dir := filepath.Dir(exe)
	if portableBuild {
		return dir, []string{filepath.Base(exe)}, nil
	}
	if !strings.EqualFold(filepath.Base(exe), "AllstackDesktop.exe") || !strings.EqualFold(filepath.Base(dir), "App") {
		return "", nil, errors.New("安装目录不完整，请从官网下载安装版")
	}
	return filepath.Dir(dir), []string{
		filepath.Join("Resources", "catalog.db"), filepath.Join("Resources", "test-runner"),
		"开始学习.txt", "Uninstall.exe", filepath.Join("App", "AllstackDesktop.exe"),
	}, nil
}

// switchWindowsPayload is called only after the original process has exited.
// The caller may remove the staging area only if safe is true. In particular,
// leave the originals in place for recovery after a failed rollback.
func switchWindowsPayload(root, stage string, names []string, restart func() error) (safe bool, err error) {
	type change struct {
		live, next, backup string
		saved, applied     bool
	}
	var changes []*change
	undo := func(cause error) (bool, error) {
		var failed error
		for i := len(changes) - 1; i >= 0; i-- {
			c := changes[i]
			if c.applied {
				if err := os.Rename(c.live, c.next); err != nil {
					failed = errors.Join(failed, err)
					continue
				}
			}
			if c.saved {
				failed = errors.Join(failed, os.Rename(c.backup, c.live))
			}
		}
		if failed != nil {
			return false, fmt.Errorf("旧版文件保存在 %s，请保留此文件夹。%w", stage, errors.Join(cause, failed))
		}
		return true, cause
	}
	for i, name := range names {
		if !filepath.IsLocal(name) || name == "." {
			return undo(errors.New("更新文件路径无效"))
		}
		c := &change{live: filepath.Join(root, name), next: filepath.Join(stage, name), backup: filepath.Join(stage, fmt.Sprintf("old-%d", i))}
		for _, path := range []string{filepath.Dir(c.live), filepath.Dir(c.next)} {
			if info, e := os.Lstat(path); e != nil || !info.IsDir() {
				return undo(errors.New("更新目录不存在或已被替换"))
			}
		}
		next, e := os.Lstat(c.next)
		if e != nil || !(next.Mode().IsRegular() || (name == filepath.Join("Resources", "test-runner") && next.IsDir())) {
			return undo(errors.New("更新文件不完整"))
		}
		changes = append(changes, c)
		old, e := os.Lstat(c.live)
		if e == nil {
			if old.Mode().Type() != next.Mode().Type() {
				return undo(errors.New("更新目标的文件类型不符"))
			}
			if e = os.Rename(c.live, c.backup); e != nil {
				return undo(e)
			}
			c.saved = true
		} else if !os.IsNotExist(e) {
			return undo(e)
		}
		if e = os.Rename(c.next, c.live); e != nil {
			return undo(e)
		}
		c.applied = true
	}
	if e := restart(); e != nil {
		return undo(e)
	}
	return true, nil
}
