//go:build !darwin && !linux

package worktree

import "os"

func open(root *os.Root, name string) (*os.File, error) { return root.Open(name) }
