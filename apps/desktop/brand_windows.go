package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const oldWindowsName = "全栈学徒营"

func init() {
	// Keep COM off the main Wails thread. A redirected desktop folder may be slow.
	refreshInstalledBrand = func() { go refreshWindowsBrand() }
}

// v0.3.0 applies only the staged files; it never runs the normal installer
// section. Finish the rename on first launch, using the existing install ID.
func refreshWindowsBrand() {
	if !officialBuild || portable != nil {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return
	}
	root := filepath.Join(local, "Programs", "AllstackDesktop")
	if !strings.EqualFold(exe, filepath.Join(root, "App", "AllstackDesktop.exe")) {
		return
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, winUninstallKey, registry.QUERY_VALUE|registry.SET_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return
	}
	defer key.Close()
	name, _, _ := key.GetStringValue("DisplayName")
	dir, _, _ := key.GetStringValue("InstallLocation")
	icon, _, _ := key.GetStringValue("DisplayIcon")
	if name != oldWindowsName || !strings.EqualFold(dir, root) || !strings.EqualFold(icon, exe) {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return
	}
	defer windows.CoUninitialize()
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Desktop, windows.FOLDERID_Programs} {
		if dir, err := windows.KnownFolderPath(id, 0); err == nil {
			renameOwnedShortcut(dir, exe)
		}
	}
	_ = key.SetStringValue("DisplayName", productName)
}

func renameOwnedShortcut(dir, exe string) {
	old := filepath.Join(dir, oldWindowsName+".lnk")
	info, err := os.Lstat(old)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	from, err := windows.UTF16PtrFromString(old)
	if err != nil || !shortcutTargets(from, exe) {
		return
	}
	to, err := windows.UTF16PtrFromString(filepath.Join(dir, productName+".lnk"))
	if err == nil {
		// MoveFile refuses an existing destination. A same-name user link wins.
		_ = windows.MoveFile(from, to)
	}
}

// Read the shortcut without invoking its target or attempting shell resolution.
// The vtable slots below are the Windows SDK's IShellLinkW and IPersistFile.
func shortcutTargets(file *uint16, exe string) bool {
	type shellLink struct {
		query, addRef, release, getPath uintptr
		unused                          [6]uintptr
		getArguments                    uintptr
	}
	type persistFile struct {
		query, addRef, release, getClassID, isDirty, load uintptr
	}
	clsid, _ := windows.GUIDFromString("{00021401-0000-0000-C000-000000000046}")
	iid, _ := windows.GUIDFromString("{000214F9-0000-0000-C000-000000000046}")
	persistID, _ := windows.GUIDFromString("{0000010B-0000-0000-C000-000000000046}")
	create := windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	var link **shellLink
	hr, _, _ := create.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&link)))
	if hr != 0 || link == nil {
		return false
	}
	defer syscall.SyscallN((*link).release, uintptr(unsafe.Pointer(link)))
	var persist **persistFile
	hr, _, _ = syscall.SyscallN((*link).query, uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(&persistID)), uintptr(unsafe.Pointer(&persist)))
	if hr != 0 || persist == nil {
		return false
	}
	defer syscall.SyscallN((*persist).release, uintptr(unsafe.Pointer(persist)))
	hr, _, _ = syscall.SyscallN((*persist).load, uintptr(unsafe.Pointer(persist)), uintptr(unsafe.Pointer(file)), 0)
	if hr != 0 {
		return false
	}
	var buf [windows.MAX_PATH]uint16
	hr, _, _ = syscall.SyscallN((*link).getPath, uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 4) // SLGP_RAWPATH
	if hr != 0 || !strings.EqualFold(windows.UTF16ToString(buf[:]), exe) {
		return false
	}
	hr, _, _ = syscall.SyscallN((*link).getArguments, uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return hr == 0 && buf[0] == 0
}
