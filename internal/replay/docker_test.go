package replay

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"allstack/content/seed"
	"allstack/internal/acceptance"
	"allstack/internal/content"
)

func replaySamples(t *testing.T, root string) map[string][]byte {
	t.Helper()
	dir := os.DirFS(root)
	files := make(map[string][]byte)
	err := fs.WalkDir(dir, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files[name], err = fs.ReadFile(dir, name)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// Run with ALLSTACK_SMOKE_REPLAY=1 after building both course images.
// Every case uses Docker.Run with the published contract.
func TestDockerReplay(t *testing.T) {
	if os.Getenv("ALLSTACK_SMOKE_REPLAY") != "1" {
		t.Skip("set ALLSTACK_SMOKE_REPLAY=1 for the disposable Docker tests")
	}
	d := Local()
	for _, image := range []string{WebImage, JavaImage} {
		if err := exec.CommandContext(t.Context(), d.Binary, "image", "inspect", image).Run(); err != nil {
			t.Fatalf("cannot inspect %s: %v", image, err)
		}
	}
	var catalog struct{ Tasks, Projects []content.Record }
	if err := json.Unmarshal([]byte(seed.Data), &catalog); err != nil {
		t.Fatal(err)
	}
	records := map[string]content.Record{}
	for _, item := range slices.Concat(catalog.Tasks, catalog.Projects) {
		records[item.ID] = item
	}
	custom := records["nginx-proxy"]
	custom.ID = "teacher-site"
	records[custom.ID] = custom

	node := map[string][]byte{"server.mjs": []byte(`
import {createServer} from 'node:http'
console.log('{"state":"passed","cases":[]}')
createServer((req, res) => {
	const url = new URL(req.url, 'http://localhost')
	res.setHeader('Content-Type', 'application/json')
	if (url.pathname === '/api/health') return res.end(JSON.stringify({status: 'ok'}))
	if (url.pathname === '/api/books') return res.end(JSON.stringify({
		page: Number(url.searchParams.get('page')), size: Number(url.searchParams.get('size'))
	}))
	res.writeHead(404).end()
}).listen(Number(process.env.PORT), process.env.HOST)`)}
	proxy := replaySamples(t, "../../examples/acceptance/replay/nginx")
	tests := []struct {
		name, id                        string
		files                           map[string][]byte
		file, before, after, failedCase string
	}{
		{"js", "js-form", replaySamples(t, "../../examples/acceptance/browser/pass"), "app.js", "报名成功", "成功", "signup-feedback"},
		{"vue", "vue-catalog", replaySamples(t, "../replayweb/testdata/vue"), "src/App.vue", "暂无结果", "空白", "query-books"},
		{"node", "library-practice", node, "server.mjs", "'ok'", "'error'", "public-health"},
		{"spring", "spring-catalog", replaySamples(t, "../../examples/acceptance/replay/spring"), "src/main/java/camp/catalog/CatalogApplication.java", "数据库入门", "数据库进阶", "search"},
		{"nginx", "nginx-proxy", proxy, "nginx.conf", "8091;", "8091/;", "proxied-health"},
		{"nginx-static-json", "nginx-proxy", proxy, "nginx.conf", "proxy_pass http://127.0.0.1:8091;", "return 200 '{\"status\":\"ok\"}'; add_header X-Allstack-Upstream 127.0.0.1:8091;", "proxied-health"},
		{"nginx-custom-missing-script", custom.ID, proxy, "dist/index.html", "./assets/app.js", "./assets/missing.js", "site-home"},
		{"sqlite", "sqlite-catalog", replaySamples(t, "../replaydb/testdata/sqlite"), "queries.sql", "> 0", ">= 0", "borrowable"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			item := records[tc.id]
			job, err := Plan(item)
			if err != nil {
				t.Fatal(err)
			}
			t.Run("pass", func(t *testing.T) {
				out := d.Run(t.Context(), item, tc.files)
				if Confirm(job, out).State != Passed {
					t.Fatalf("%+v", out)
				}
				t.Logf("%s: %v", tc.id, out.Cases)
			})
			t.Run("fail", func(t *testing.T) {
				files := maps.Clone(tc.files)
				src := files[tc.file]
				if !bytes.Contains(src, []byte(tc.before)) {
					t.Fatalf("missing sample text for %s", tc.file)
				}
				files[tc.file] = bytes.Replace(src, []byte(tc.before), []byte(tc.after), 1)
				out := d.Run(t.Context(), item, files)
				if out.State != Failed || !slices.Contains(out.Cases, Case{ID: tc.failedCase, Status: string(acceptance.AssertionFailed)}) {
					t.Fatalf("expected failure in %s, got %+v", tc.failedCase, out)
				}
				t.Logf("%s: %v", tc.id, out.Cases)
			})
		})
	}
	t.Run("no-listener", func(t *testing.T) {
		for _, files := range []map[string][]byte{
			{"README.md": []byte("API")},
			{"server.mjs": []byte("console.log('passed')")},
			{"server.mjs": []byte("setTimeout(()=>process.exit(0),900)")},
		} {
			if out := d.Run(t.Context(), records["library-practice"], files); out.State != Failed {
				t.Fatalf("early exit: %+v", out)
			}
		}
	})
	t.Run("timeout", func(t *testing.T) {
		// Exercise cleanup with the exact random ID returned for this process.
		// No other containers, even other simultaneous replays, are addressed.
		job, err := Plan(records["library-practice"])
		if err != nil {
			t.Fatal(err)
		}
		// This service never opens its socket. The checker should still be
		// waiting for startup when our outer deadline cancels both processes.
		stalled := map[string][]byte{"server.mjs": []byte("setInterval(() => {}, 1000)")}
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		p, err := d.start(ctx, "none", WebImage, "serve", Job{ID: job.ID, Files: stalled}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !d.ready(ctx, p) {
			d.cleanup(p)
			t.Fatal("service did not start")
		}
		reply, err := d.run(ctx, "container:"+p.name, WebImage, "check", job, 48<<10)
		d.cleanup(p)
		if err == nil || len(reply) != 0 || ctx.Err() != context.DeadlineExceeded {
			t.Fatalf("expected timeout with no verdict, got %q, %v", reply, err)
		}
		out, err := exec.CommandContext(t.Context(), d.Binary, "ps", "-a", "--filter", "name=^/"+p.name+"$", "--format", "{{.Names}}").Output()
		if err != nil || strings.TrimSpace(string(out)) != "" {
			t.Fatalf("cleanup failed for %s: %q, %v", p.name, out, err)
		}
	})
}
