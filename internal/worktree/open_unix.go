//go:build darwin || linux

package worktree

import (
	"os"
	"syscall"
)

func open(root *os.Root, name string) (*os.File, error) {
	// A file could have become a pipe or a link since ReadDir.
	return root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
}
