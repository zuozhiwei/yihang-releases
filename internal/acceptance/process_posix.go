//go:build darwin || linux

package acceptance

import (
	"os"
	"os/exec"
	"syscall"
)

func configureProcess(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killProcessTree(node *os.Process, browserPID int) {
	// Playwright creates a separate process group for its Chromium child.
	if browserPID > 1 {
		_ = syscall.Kill(-browserPID, syscall.SIGKILL)
	}
	_ = syscall.Kill(-node.Pid, syscall.SIGKILL)
}

func openProjectFile(root *os.Root, path string) (*os.File, error) {
	return root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
