package replayapi

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const upstreamPort = "8091"

// nginx.conf is the student's server block. Supply an unprivileged top level
// so nginx never needs to write pid, log, or temporary files under /var.
func nginxConfig(root, scratch string) string {
	return fmt.Sprintf(`daemon off;
worker_processes 1;
pid %[1]s/nginx.pid;
error_log stderr;
events { worker_connections 64; }
http {
    access_log off;
    client_body_temp_path %[1]s/client;
    proxy_temp_path %[1]s/proxy;
    fastcgi_temp_path %[1]s/fastcgi;
    uwsgi_temp_path %[1]s/uwsgi;
    scgi_temp_path %[1]s/scgi;
    include /etc/nginx/mime.types;
    include %[2]s/nginx.conf;
}
`, scratch, root)
}

func serveNginx(ctx context.Context, root string, files map[string][]byte) error {
	if _, ok := files["nginx.conf"]; !ok {
		return errors.New("请在项目根目录提交 nginx.conf 站点配置")
	}
	scratch, err := os.MkdirTemp("", "nginx-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	conf := filepath.Join(scratch, "site.conf")
	if err := os.WriteFile(conf, []byte(nginxConfig(root, scratch)), 0600); err != nil {
		return err
	}
	args := []string{"-e", "stderr", "-p", root + "/", "-c", conf}
	if err := command(ctx, root, port, "nginx", append(args, "-t")...).Run(); err != nil {
		return err
	}

	// The checker provides the upstream. No submitted Node entry point runs.
	return command(ctx, root, port, "nginx", args...).Run()
}

// StartNginxUpstream runs only in the offline checker. The service container
// shares its loopback network but never receives the random marker as input.
// A hard-coded health response cannot reproduce this run's upstream response.
func StartNginxUpstream() (string, func(), error) {
	listener, err := net.Listen("tcp", "127.0.0.1:"+upstreamPort)
	if err != nil {
		return "", nil, err
	}
	probe := rand.Text()
	server := &http.Server{
		ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second,
		IdleTimeout: 3 * time.Second, MaxHeaderBytes: 16 << 10,
		Handler: nginxHealth(probe),
	}
	go server.Serve(listener)
	return probe, func() { _ = server.Close() }, nil
}

func nginxHealth(probe string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.EscapedPath() != "/api/health" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Allstack-Probe", probe)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}
}
