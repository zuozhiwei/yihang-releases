//go:build portable && windows

package main

import "golang.org/x/sys/windows"

func init() {
	// Errors before app.Run have no console or WebView to display them in.
	startupAlert = func(message string) {
		title, _ := windows.UTF16PtrFromString("一行（便携版）")
		body, _ := windows.UTF16PtrFromString(message)
		_, _ = windows.MessageBox(0, body, title, windows.MB_OK|windows.MB_ICONERROR)
	}
}
