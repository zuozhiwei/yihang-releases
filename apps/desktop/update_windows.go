package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	winApplyArg     = "--apply-windows-update"
	winAfterArg     = "--after-windows-update"
	winHelper       = "allstack-apply.exe"
	winUninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\AllstackDesktop`
)

var errWinPrepare = errors.New("无法准备 Windows 更新，请确认剩余磁盘空间和文件夹写入权限。当前版本仍可使用。")

func init() {
	platformUpdateHelper = func() (bool, error) {
		if !officialBuild || len(os.Args) < 2 {
			return false, nil
		}
		switch os.Args[1] {
		case winAfterArg:
			// Drop this internal switch before the normal flag parser.
			os.Args = append(os.Args[:1], os.Args[2:]...)
			winCleanupHelper()
		case winApplyArg:
			if len(os.Args) != 4 {
				return true, errWinPrepare
			}
			return true, applyWindowsUpdate(os.Args[2], os.Args[3])
		}
		return false, nil
	}
}

func winCopy(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Sync(), out.Close())
}

func winDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), err
}

// Hold this handle through verification and CreateProcess. Even an updater
// running from the user's temporary folder must not lose its verified image
// to a concurrent write or rename.
func winLockImage(path string) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
}

// Use an independent copy: Windows holds the running EXE open, including when
// it is a single-file portable build on a removable drive.
func launchPlatformUpdate(file, version, digest string) error {
	exe, err := os.Executable()
	dir := filepath.Dir(file)
	helper := filepath.Join(dir, winHelper)
	if err != nil || !officialBuild || !winHelperPath(helper) || filepath.Base(file) != "update.exe" {
		return errWinPrepare
	}
	if err := winCopy(exe, helper); err != nil {
		return errWinPrepare
	}
	locked, err := winLockImage(helper)
	if err != nil {
		return errWinPrepare
	}
	defer windows.CloseHandle(locked)
	expected, err := winDigest(exe)
	if err != nil {
		return errWinPrepare
	}
	if copied, e := winDigest(helper); e != nil || copied != expected {
		return errWinPrepare
	}
	cmd := exec.Command(helper, winApplyArg, version, digest)
	cmd.Dir = dir
	ready, err := cmd.StdoutPipe()
	if err != nil {
		return errWinPrepare
	}
	if err = cmd.Start(); err != nil {
		return errWinPrepare
	}
	var message string
	if err = json.NewDecoder(ready).Decode(&message); err != nil || message != "" {
		_ = cmd.Wait()
		if message != "" {
			return errors.New(message)
		}
		return errWinPrepare
	}
	go cmd.Wait()
	return nil
}

func winHelperPath(exe string) bool {
	dir := filepath.Dir(exe)
	// Temp may use 8.3 aliases whereas QueryFullProcessImageName returns
	// expanded paths. Compare the folder identity, not string prefixes.
	temp, err := os.Stat(os.TempDir())
	if err != nil {
		return false
	}
	outer, err := os.Stat(filepath.Dir(dir))
	if err != nil || !os.SameFile(temp, outer) {
		return false
	}
	info, err := os.Lstat(dir)
	return err == nil && info.IsDir() && strings.HasPrefix(filepath.Base(dir), "allstack-update-") && filepath.Base(exe) == winHelper
}

// A command-line invocation never supplies the EXE to be replaced or launched.
// Resolve it using a live parent process handle and keep that handle until exit.
func winParent() (windows.Handle, string, error) {
	pid := os.Getppid()
	if pid <= 1 {
		return 0, "", errWinPrepare
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return 0, "", err
	}
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		windows.CloseHandle(h)
		return 0, "", err
	}
	return h, windows.UTF16ToString(buf[:n]), nil
}

func winCleanupHelper() {
	parent, helper, err := winParent()
	if err != nil {
		return
	}
	go func() {
		defer windows.CloseHandle(parent)
		if !winHelperPath(helper) {
			return
		}
		if status, err := windows.WaitForSingleObject(parent, 120000); err == nil && status == windows.WAIT_OBJECT_0 {
			// Delete only the known helper, and the directory only if empty.
			_ = os.Remove(helper)
			_ = os.Remove(filepath.Dir(helper))
		}
	}()
}

func stageWindowsPackage(file, dir, version, digest string, names []string) error {
	h, err := winLockImage(file)
	if err != nil {
		return errWinPrepare
	}
	defer windows.CloseHandle(h)
	if err := verifyUpdateFile(file, version, digest); err != nil {
		return err
	}
	if portable != nil {
		if err := winCopy(file, filepath.Join(dir, names[0])); err != nil {
			return errWinPrepare
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	// NSIS requires /D= to be last and unquoted, including paths with spaces.
	// CreateProcess receives this directly. No command shell is involved.
	cmd := exec.CommandContext(ctx, file)
	cmd.Dir = filepath.Dir(file)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: windows.EscapeArg(file) + " /S /ALLSTACK-STAGE /D=" + dir}
	if err := cmd.Run(); err != nil {
		return errWinPrepare
	}
	marker, err := os.ReadFile(filepath.Join(dir, "update-version.txt"))
	if err != nil || string(marker) != version {
		return errors.New("安装包版本不匹配或不支持应用内更新，请从官网下载新版。")
	}
	return nil
}

func winAlert(message string) {
	title, _ := windows.UTF16PtrFromString("学习器更新")
	body, _ := windows.UTF16PtrFromString(message)
	_, _ = windows.MessageBox(0, body, title, windows.MB_OK|windows.MB_ICONERROR)
}

func winRestart(exe, expected string) error {
	locked, err := winLockImage(exe)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(locked)
	if installed, e := winDigest(exe); e != nil || installed != expected {
		return errors.New("程序文件校验失败")
	}
	cmd := exec.Command(exe, winAfterArg)
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		// Closing a healthy app immediately is not an installation failure.
		return err
	case <-time.After(4 * time.Second):
		return nil
	}
}

func applyWindowsUpdate(version, digest string) (err error) {
	ready := false
	defer func() {
		if err != nil && !ready {
			// The still-running parent owns the error UI. Avoid a second
			// modal from the portable build's startup error handler.
			if json.NewEncoder(os.Stdout).Encode(err.Error()) == nil {
				err = nil
			}
		}
	}()
	self, err := os.Executable()
	if err != nil || !winHelperPath(self) {
		return errWinPrepare
	}
	parent, exe, err := winParent()
	if err != nil {
		return errWinPrepare
	}
	defer windows.CloseHandle(parent)
	clone, err := winDigest(self)
	if err != nil {
		return errWinPrepare
	}
	if oldDigest, e := winDigest(exe); e != nil || oldDigest != clone {
		return errWinPrepare
	}
	root, names, err := windowsPayload(exe, portable != nil)
	if err != nil {
		return err
	}
	if portable == nil {
		local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
		if err != nil || !strings.EqualFold(root, filepath.Join(local, "Programs", "AllstackDesktop")) {
			return errors.New("当前学习器不在原安装目录中，请从官网下载新版。")
		}
	}
	// The stage and backups are always on the destination volume, even if
	// downloads land on C: and the portable EXE lives on another drive.
	stage, err := os.MkdirTemp(root, ".allstack-upgrade-")
	if err != nil {
		return errWinPrepare
	}
	safe := true
	defer func() {
		if safe {
			_ = os.RemoveAll(stage)
		}
	}()
	file := filepath.Join(filepath.Dir(self), "update.exe")
	if err := stageWindowsPackage(file, stage, version, digest, names); err != nil {
		return err
	}
	staged := filepath.Join(stage, names[len(names)-1])
	newDigest, err := winDigest(staged)
	if err != nil || (portable != nil && newDigest != digest) {
		return errWinPrepare
	}
	if err := json.NewEncoder(os.Stdout).Encode(""); err != nil {
		return err
	}
	ready = true
	_ = os.Remove(file)
	_ = os.Remove(file + ".sig")
	if status, e := windows.WaitForSingleObject(parent, 90000); e != nil || status != windows.WAIT_OBJECT_0 {
		winAlert("学习器仍在运行。本次更新已取消，请稍后再试。")
		return nil
	}
	if now, e := winDigest(exe); e != nil || now != clone {
		winAlert("程序文件已发生变化。为避免覆盖其他更新，请重新打开学习器。")
		return nil
	}
	safe, err = switchWindowsPayload(root, stage, names, func() error {
		return winRestart(exe, newDigest)
	})
	if err != nil {
		if !safe {
			winAlert(err.Error())
		} else if restartErr := winRestart(exe, clone); restartErr != nil {
			winAlert("更新失败，已保留旧版和学习记录。请手动重新打开学习器。")
		} else {
			winAlert("更新失败，已重新打开原版本。请关闭其他学习器窗口，再重试。")
		}
		return nil
	}
	if portable == nil {
		if key, e := registry.OpenKey(registry.CURRENT_USER, winUninstallKey, registry.SET_VALUE|registry.WOW64_64KEY); e == nil {
			_ = key.SetStringValue("DisplayVersion", version)
			_ = key.Close()
		}
	}
	return nil
}
