package acceptance

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

func configureProcess(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func killProcessTree(node *os.Process, browserPID int) {
	taskKill := filepath.Join(os.Getenv("SystemRoot"), "System32", "taskkill.exe")
	if browserPID > 1 && filepath.IsAbs(taskKill) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, taskKill, "/PID", strconv.Itoa(browserPID), "/T", "/F")
		configureProcess(command)
		_ = command.Run()
	}
	_ = node.Kill()
}

func openProjectFile(root *os.Root, path string) (*os.File, error) {
	return root.Open(path)
}
