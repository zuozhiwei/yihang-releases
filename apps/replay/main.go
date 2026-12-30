// Command replay lives only in the trusted course images. Files are received
// through stdin in a disposable filesystem. The API never extracts code locally.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"allstack/internal/acceptance"
	"allstack/internal/javacheck"
	"allstack/internal/replay"
	"allstack/internal/replayapi"
	"allstack/internal/replaydb"
	"allstack/internal/replayweb"
	"allstack/internal/worktree"
)

const root = "/work"

func confined() bool {
	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		return false
	}
	status, _ := os.ReadFile("/proc/self/status")
	for _, v := range []string{"NoNewPrivs:\t1", "CapEff:\t0000000000000000", "CapBnd:\t0000000000000000", "Seccomp:\t2"} {
		if !strings.Contains(string(status), v) {
			return false
		}
	}
	nets, err := net.Interfaces()
	if err != nil || len(nets) == 0 {
		return false
	}
	for _, n := range nets {
		// Docker Desktop may pre-create inactive tunnel interfaces.
		if n.Flags&net.FlagLoopback == 0 {
			addrs, err := n.Addrs()
			if err != nil || len(addrs) != 0 || n.Flags&net.FlagUp != 0 {
				return false
			}
		}
	}
	mounts, _ := os.ReadFile("/proc/mounts")
	for _, l := range strings.Split(string(mounts), "\n") {
		f := strings.Fields(l)
		if len(f) >= 4 && f[1] == "/" && strings.HasPrefix(f[3], "ro,") {
			return true
		}
	}
	return false
}

func writeSource(files map[string][]byte) error {
	if len(files) == 0 || len(files) > 5000 {
		return errors.New("empty or large source")
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	total := 0
	for name, data := range files {
		total += len(data)
		if !worktree.SafePath(name) || total > 40<<20 {
			return errors.New("invalid project")
		}
		if err := dir.MkdirAll(filepath.Dir(name), 0700); err != nil {
			return err
		}
		if err := dir.WriteFile(name, data, 0600); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	if !confined() || len(os.Args) != 2 {
		os.Exit(70)
	}
	var job replay.Job
	if err := json.NewDecoder(io.LimitReader(os.Stdin, 64<<20)).Decode(&job); err != nil {
		os.Exit(71)
	}
	ctx, stop := context.WithTimeout(context.Background(), 130*time.Second)
	defer stop()
	if os.Args[1] == "java-cost" {
		// Never materialize a project tree or an untrusted classpath here.
		transcript := acceptance.RunJavaCost(ctx, job.Files[javacheck.Source], job.JavaProbe)
		if json.NewEncoder(os.Stdout).Encode(transcript) != nil {
			os.Exit(73)
		}
		return
	}
	if len(job.Files) > 0 {
		if err := writeSource(job.Files); err != nil {
			os.Exit(72)
		}
	}
	switch os.Args[1] {
	case "serve":
		// Untrusted application output has no path to the verdict channel.
		if err := replayapi.Serve(ctx, job.ID, root); err != nil {
			os.Exit(21)
		}
	case "vue":
		if err := build(ctx); err != nil {
			os.Exit(22)
		}
	case "check":
		out := check(ctx, job)
		if json.NewEncoder(os.Stdout).Encode(out) != nil {
			os.Exit(73)
		}
	default:
		os.Exit(74)
	}
}

func build(ctx context.Context) error {
	out := "/tmp/assets"
	cmd := exec.CommandContext(ctx, "/usr/local/bin/node", "/opt/runner/vue-builder/build-vue.mjs", root, out)
	cmd.Dir = "/opt/runner/vue-builder"
	if err := cmd.Run(); err != nil {
		return err
	}
	files := map[string][]byte{}
	box, err := os.OpenRoot(out)
	if err != nil {
		return err
	}
	defer box.Close()
	var total int64
	err = fs.WalkDir(box.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		if !info.Mode().IsRegular() || !worktree.SafePath(name) || total > 16<<20 || len(files) > 1024 {
			return errors.New("invalid assets")
		}
		files[name], err = box.ReadFile(name)
		return err
	})
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(files)
}

func check(ctx context.Context, job replay.Job) replay.Outcome {
	var results []acceptance.Result
	switch job.Kind {
	case "browser":
		cfg := acceptance.Config{RunnerDir: "/opt/runner", NodePath: "/usr/local/bin/node", ReplayChromium: "/usr/bin/chromium"}
		var err error
		results, err = replayweb.Validate(ctx, job.ID, root, job.Rule, cfg)
		if err != nil {
			return replay.Reject("请在提交目录提供 index.html 和页面源码。")
		}
	case "database":
		if job.Driver != "sqlite" {
			return replay.Infrastructure()
		}
		results = replaydb.Validate(ctx, job.Rule, root)
	case "http":
		const addr = "127.0.0.1:8080"
		limit := time.Now().Add(33 * time.Second)
		for {
			conn, err := net.DialTimeout("tcp", addr, time.Second)
			if err == nil {
				conn.Close()
				break
			}
			if time.Now().After(limit) || ctx.Err() != nil {
				return replay.Reject("服务未在 8080 端口启动，请检查提交的服务入口和依赖。")
			}
			time.Sleep(150 * time.Millisecond)
		}
		input := acceptance.Input{Target: "http://" + addr}
		cfg := acceptance.Config{}
		if job.ID == "nginx-proxy" {
			probe, closeUpstream, err := replayapi.StartNginxUpstream()
			if err != nil {
				return replay.Reject("请让站点只监听 8080，8091 是复验后端使用的端口。")
			}
			defer closeUpstream()
			input.ProjectDir = root
			cfg.ReplayNginxProbe = probe
		}
		results = acceptance.Validate(ctx, job.Rule, input, cfg)
	default:
		return replay.Infrastructure()
	}
	out := replay.Outcome{State: replay.Passed}
	for _, r := range results {
		out.Cases = append(out.Cases, replay.Case{ID: r.CaseID, Status: string(r.Status)})
		if r.Status == acceptance.Passed || out.State != replay.Passed {
			continue
		}
		// Do not return student output, stack traces, credentials, SQL, or logs.
		if r.Status == acceptance.EnvironmentNotReady || r.Status == acceptance.RunnerError || r.Status == acceptance.Cancelled {
			out.State = replay.Unavailable
			out.Message = "无法完成复验，请检查运行环境后重试。用例 " + r.CaseID
		} else {
			out.State = replay.Failed
			out.Message = "固定版本未通过用例 " + r.CaseID + "，请检查" + map[string]string{"http": "接口响应和状态码", "database": "建表脚本、数据及查询结果", "browser": "页面加载与交互行为"}[job.Kind] + "。"
			if r.Status == acceptance.Timeout {
				out.Message = "用例 " + r.CaseID + " 在规定时间内未完成，请检查响应速度和阻塞操作。"
			} else if job.ID == "nginx-proxy" {
				switch r.CaseID {
				case "site-home":
					out.Message = "请核对 nginx.conf 中的 root 和 dist 里的首页、脚本、样式。复验地址应直接返回这次提交的网页。"
				case "proxied-health":
					out.Message = "请用 proxy_pass 将 /api/health 原样转给 127.0.0.1:8091，并用 $upstream_addr 返回 X-Allstack-Upstream 响应头。"
				}
			} else if job.Kind == "database" {
				// Only expose fixed hints. Do not echo database errors or student SQL.
				switch {
				case strings.Contains(r.Message, "queries.sql") || strings.Contains(r.Message, "练习 SELECT"):
					out.Message = "用例 " + r.CaseID + " 未通过。请在 queries.sql 中只保留一条练习 SELECT，核对筛选、列名、排序和查询结果。"
				case strings.Contains(r.Message, "schema.sql") || strings.Contains(r.Message, "seed.sql"):
					out.Message = "无法从空库重建，请核对 schema.sql 中的建表语句及 schema.sql、seed.sql 中的初始数据。"
				case strings.Contains(r.Message, "books.db"):
					out.Message = "提交的 books.db 未通过检查，请关闭本地连接并用同一份 SQL 重新生成练习库。"
				}
			}
		}
	}
	return replay.Confirm(job, out)
}
