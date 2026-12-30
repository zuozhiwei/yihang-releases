//go:build !darwin && !windows

package main

import "errors"

func launchPlatformUpdate(file, version, digest string) error {
	return errors.New("当前平台不支持自动更新。")
}
