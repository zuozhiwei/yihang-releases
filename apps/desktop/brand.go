package main

import (
	"os"
	"path/filepath"
)

const productName = "一行"

// The keyring entry depends on the absolute profile path. Keep existing
// profiles in place so older clients, pending work and saved sessions survive.
func learningDir(parent, suffix string) string {
	old := filepath.Join(parent, "全栈学徒营"+suffix)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		return old
	}
	return filepath.Join(parent, productName+suffix)
}
