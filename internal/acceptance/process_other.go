//go:build !darwin && !linux && !windows

package acceptance

import (
	"os"
	"os/exec"
)

func configureProcess(_ *exec.Cmd) {}

func killProcessTree(node *os.Process, browserPID int) {
	if browserPID > 1 {
		if chromium, err := os.FindProcess(browserPID); err == nil {
			_ = chromium.Kill()
		}
	}
	_ = node.Kill()
}

func openProjectFile(root *os.Root, path string) (*os.File, error) {
	return root.Open(path)
}
