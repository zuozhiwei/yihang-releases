package main

import (
	"context"
	"debug/macho"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const (
	macUpdateArg  = "--apply-mac-update"
	macExecutable = "allstack-desktop"
	macAppID      = "cn.allstack.apprentice"
)

var errMacInstallLocation = errors.New("当前应用的位置无法更新。请先退出，将学习器拖到可写的「应用程序」文件夹，再打开更新。")

func init() {
	platformUpdateHelper = func() (bool, error) {
		if len(os.Args) < 2 || os.Args[1] != macUpdateArg {
			return false, nil
		}
		// Never accept an installation target, executable or shell command from
		// arguments. A helper can only upgrade the signed app it runs inside.
		parent := os.Getppid()
		if !officialBuild || len(os.Args) != 6 || parent <= 1 || os.Args[2] != strconv.Itoa(parent) {
			return true, errors.New("更新进程启动失败，请重新检查更新。")
		}
		return true, runMacUpdate(parent, os.Args[3], os.Args[4], os.Args[5])
	}
}

func launchPlatformUpdate(file, version, digest string) error {
	exe, err := os.Executable()
	if err != nil || !officialBuild || !macDownloadPath(file) {
		return errMacInstallLocation
	}
	cmd := exec.Command(exe, macUpdateArg, strconv.Itoa(os.Getpid()), file, version, digest)
	ready, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return errors.New("无法启动更新进程，请手动下载安装包。")
	}
	// Keep the current app usable until the helper has checked the complete
	// staged bundle and detached the image. No learner files enter the swap.
	var message string
	err = json.NewDecoder(ready).Decode(&message)
	go cmd.Wait()
	if err != nil {
		return errors.New("更新准备中断，当前版本仍可使用。")
	}
	if message != "" {
		return errors.New(message)
	}
	_ = os.Remove(file)
	_ = os.Remove(file + ".sig")
	_ = os.Remove(filepath.Dir(file))
	return nil
}

func macDownloadPath(file string) bool {
	dir := filepath.Dir(file)
	if !filepath.IsAbs(file) || filepath.Clean(file) != file || filepath.Base(file) != "update.dmg" ||
		filepath.Dir(dir) != filepath.Clean(os.TempDir()) || !strings.HasPrefix(filepath.Base(dir), "allstack-update-") {
		return false
	}
	for _, path := range []string{dir, file, file + ".sig"} {
		stat, err := os.Lstat(path)
		if err != nil || stat.Mode().Perm()&0077 != 0 || (path == dir && !stat.IsDir()) ||
			(path != dir && !stat.Mode().IsRegular()) {
			return false
		}
	}
	return true
}

func macInstalledBundle(exe string) (string, error) {
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil || !filepath.IsAbs(resolved) || strings.Contains(resolved, "/AppTranslocation/") {
		return "", errMacInstallLocation
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(resolved)))
	if !strings.HasSuffix(app, ".app") || resolved != filepath.Join(app, "Contents", "MacOS", macExecutable) {
		return "", errMacInstallLocation
	}
	var stat unix.Statfs_t
	if unix.Statfs(app, &stat) != nil || stat.Flags&unix.MNT_RDONLY != 0 {
		return "", errMacInstallLocation
	}
	return app, nil
}

func macTool(tool string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return exec.CommandContext(ctx, "/usr/bin/"+tool, args...).Output()
}

// The bundled Playwright CLI has relative symlinks. Allow only links which
// actually resolve within this app, including through chains of links.
func checkMacTree(bundle string) error {
	root, err := os.OpenRoot(bundle)
	if err != nil {
		return err
	}
	defer root.Close()
	return filepath.WalkDir(bundle, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			rel, err := filepath.Rel(bundle, path)
			if err != nil {
				return err
			}
			if _, err := root.Stat(rel); err != nil {
				return err
			}
		} else if !entry.IsDir() && !entry.Type().IsRegular() {
			return errors.New("更新包中存在特殊文件。")
		}
		return nil
	})
}

func checkMacApp(bundle, version string) error {
	bad := errors.New("更新包的应用标识、版本或签名不匹配，请重新下载安装包。")
	if _, err := macTool("codesign", "--verify", "--strict", "-R", `=identifier "`+macAppID+`"`, bundle); err != nil {
		return bad
	}
	plist, err := macTool("plutil", "-convert", "json", "-o", "-", filepath.Join(bundle, "Contents", "Info.plist"))
	var info struct {
		CFBundleIdentifier, CFBundleExecutable, CFBundleShortVersionString, CFBundlePackageType, YihangVersion string
	}
	if err != nil || json.Unmarshal(plist, &info) != nil || info.CFBundleIdentifier != macAppID ||
		info.CFBundleExecutable != macExecutable || info.CFBundlePackageType != "APPL" || info.CFBundleShortVersionString != strings.SplitN(version, "-", 2)[0] ||
		info.YihangVersion != version {
		return bad
	}
	exe, err := macho.Open(filepath.Join(bundle, "Contents", "MacOS", macExecutable))
	if err != nil {
		return bad
	}
	defer exe.Close()
	want := macho.CpuArm64
	if runtime.GOARCH == "amd64" {
		want = macho.CpuAmd64
	}
	if exe.Cpu != want || exe.Type != macho.TypeExec {
		return bad
	}
	return nil
}

func stageMacUpdate(file, version, staged string) (err error) {
	mount, err := os.MkdirTemp("", "allstack-image-")
	if err != nil {
		return err
	}
	defer os.Remove(mount) // Never recursively remove a mount point.
	if _, err = macTool("hdiutil", "attach", "-readonly", "-verify", "-nobrowse", "-noautoopen", "-mount", "required", "-mountpoint", mount, file); err != nil {
		return errors.New("无法挂载更新包，请检查磁盘空间并重试。")
	}
	defer func() {
		if _, detachErr := macTool("hdiutil", "detach", mount); detachErr != nil {
			if _, retryErr := macTool("hdiutil", "detach", mount); retryErr != nil && err == nil {
				err = errors.New("无法推出更新磁盘，请在访达中推出后重试。")
			}
		}
	}()
	entries, err := os.ReadDir(mount)
	if err != nil {
		return err
	}
	var source string
	for _, entry := range entries {
		if entry.IsDir() && strings.HasSuffix(entry.Name(), ".app") {
			if source != "" {
				return errors.New("更新包中包含多个应用。")
			}
			source = filepath.Join(mount, entry.Name())
		}
	}
	if source == "" || checkMacTree(source) != nil {
		return errors.New("更新包中没有可用的 Mac 应用。")
	}
	if _, err = macTool("ditto", source, staged); err != nil {
		return errors.New("无法拷贝新版应用，请检查磁盘空间和文件夹权限。")
	}
	return checkMacApp(staged, version)
}

func runMacUpdate(parent int, file, version, digest string) (err error) {
	ready := false
	defer func() {
		if !ready && err != nil {
			_ = json.NewEncoder(os.Stdout).Encode(err.Error())
		}
	}()
	if !macDownloadPath(file) {
		return errors.New("更新文件路径无效。")
	}
	if err = verifyUpdateFile(file, version, digest); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return errMacInstallLocation
	}
	app, err := macInstalledBundle(exe)
	if err != nil {
		return err
	}
	old, err := os.Lstat(app)
	if err != nil || !old.IsDir() {
		return errMacInstallLocation
	}
	if err = checkMacApp(app, desktopVersion); err != nil {
		return errors.New("当前应用未通过完整性检查，请手动下载安装新版。")
	}
	dir, err := os.MkdirTemp(filepath.Dir(app), ".allstack-update-")
	if err != nil {
		return errMacInstallLocation
	}
	staged := filepath.Join(dir, filepath.Base(app))
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(dir)
		}
	}()
	if err = stageMacUpdate(file, version, staged); err != nil {
		return err
	}
	if os.Getppid() != parent {
		return errors.New("更新已取消。")
	}
	if err = json.NewEncoder(os.Stdout).Encode(""); err != nil {
		return err
	}
	ready = true
	deadline := time.Now().Add(60 * time.Second)
	for os.Getppid() == parent {
		if time.Now().After(deadline) {
			return errors.New("学习器还在运行，已取消更新。")
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Refuse to overwrite a newer install from another instance.
	if now, statErr := os.Lstat(app); statErr != nil || !os.SameFile(old, now) {
		return errors.New("应用已经移动或被其他进程更新。")
	}
	cleanup, err = swapMacApp(app, staged, func(path string) error {
		_, e := macTool("open", "-n", path)
		return e
	})
	return err
}

// RENAME_SWAP never leaves an empty install path. Keep the old bundle in
// staging if even the rollback fails, so it is still available for recovery.
func swapMacApp(app, staged string, open func(string) error) (cleanup bool, err error) {
	if err = unix.RenamexNp(app, staged, unix.RENAME_SWAP); err != nil {
		_ = open(app)
		return true, err
	}
	if err = open(app); err != nil {
		if rollback := unix.RenamexNp(app, staged, unix.RENAME_SWAP); rollback != nil {
			return false, errors.Join(err, rollback)
		}
		_ = open(app)
	}
	return true, err
}
