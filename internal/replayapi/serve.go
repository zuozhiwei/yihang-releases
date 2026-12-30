// Package replayapi starts the submitted HTTP application inside the disposable,
// offline service container. Never call Serve on a host or in the checker.
package replayapi

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const port = "8080"

// HasJava chooses the same runtime on the API host as inside the image.
// A Java file in docs, tests, or generated output is not an entry point.
func HasJava(files map[string][]byte) bool {
	for name := range files {
		if isJava(strings.TrimPrefix(name, "backend/")) {
			return true
		}
	}
	return false
}

func isJava(name string) bool {
	return name == "Main.java" || (strings.HasPrefix(name, "src/main/java/") && strings.HasSuffix(name, ".java"))
}

// Serve blocks until the service stops or its container deadline expires.
// Only known runtimes are launched. Neither build scripts nor package managers
// are invoked, and application output is discarded.
func Serve(ctx context.Context, taskID, root string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	files := map[string][]byte{}
	err := fs.WalkDir(os.DirFS(root), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return errors.New("服务项目仅支持常规文件")
		}
		files[name] = nil
		return nil
	})
	if err != nil {
		return err
	}
	if taskID == "nginx-proxy" {
		return serveNginx(ctx, root, files)
	}
	if HasJava(files) {
		return serveJava(ctx, root, files)
	}
	cmd := node(ctx, root, files, port)
	if cmd == nil {
		return errors.New("请提供 server.mjs、server.js 或 Java 服务源码")
	}
	return cmd.Run()
}

func command(ctx context.Context, dir, listen, binary string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=/opt/java/openjdk/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin",
		"LANG=C.UTF-8", "HOME=/tmp", "TMPDIR=/tmp", "HOST=127.0.0.1", "PORT=" + listen,
	}
	return cmd
}

func node(ctx context.Context, root string, files map[string][]byte, listen string) *exec.Cmd {
	for _, name := range []string{"server.mjs", "server.js", "backend/server.mjs", "backend/server.js"} {
		if _, ok := files[name]; ok {
			filename := filepath.Join(root, name)
			return command(ctx, filepath.Dir(filename), listen, "node", filepath.Base(filename))
		}
	}
	return nil
}
