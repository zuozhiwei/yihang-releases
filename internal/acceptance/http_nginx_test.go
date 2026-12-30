package acceptance

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

const nginxExample = "../../examples/acceptance/replay/nginx"

func TestNginxPublishedRules(t *testing.T) {
	site := http.FileServer(http.Dir(nginxExample + "/dist"))
	for _, tc := range []struct {
		name string
		want Status
	}{
		{"valid", Passed},
		{"old-home", AssertionFailed},
		{"spa-fallback", AssertionFailed},
		{"bad-css", AssertionFailed},
		{"redirect", AssertionFailed},
		{"no-proxy", AssertionFailed},
		{"wrong-port", AssertionFailed},
		{"duplicate-header", AssertionFailed},
		{"bad-status", AssertionFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/":
					if tc.name == "old-home" {
						w.Header().Set("Content-Type", "text/html")
						_, _ = w.Write([]byte("<h1>旧站点</h1>"))
						return
					}
				case "/assets/app.css":
					if tc.name == "bad-css" {
						w.Header().Set("Content-Type", "text/css")
						_, _ = w.Write([]byte("main{display:none}"))
						return
					}
				case "/assets/app.js":
					if tc.name == "spa-fallback" {
						http.ServeFile(w, r, nginxExample+"/dist/index.html")
						return
					}
				case "/api/health", "/other":
					if tc.name == "redirect" && r.URL.Path != "/other" {
						http.Redirect(w, r, "/other", http.StatusFound)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					switch tc.name {
					case "no-proxy":
					case "wrong-port":
						w.Header().Set("X-Allstack-Upstream", "127.0.0.1:8092")
					case "duplicate-header":
						w.Header().Add("X-Allstack-Upstream", "127.0.0.1:8091")
						w.Header().Add("X-Allstack-Upstream", "127.0.0.1:8091")
					default:
						w.Header().Set("X-Allstack-Upstream", "127.0.0.1:8091")
					}
					if tc.name == "bad-status" {
						_, _ = w.Write([]byte(`{"status":"down"}`))
						return
					}
					_, _ = w.Write([]byte(`{"status":"ok"}`))
					return
				}
				site.ServeHTTP(w, r)
			}))
			defer server.Close()
			checkSeed(t, "nginx-proxy", Input{ProjectDir: nginxExample, Target: server.URL}, tc.want)
		})
	}
}

func TestNginxCheckerRequiresUpstreamResponse(t *testing.T) {
	const raw = `{"cases":[{"caseId":"health","type":"http","kind":"nginxProxy","path":"/api/health"}]}`
	for _, tc := range []struct {
		name, probe string
		want        Status
	}{
		{"fresh", "current", Passed},
		{"stale", "previous", AssertionFailed},
		{"hard-coded-json", "", AssertionFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Allstack-Probe") != "" {
					t.Error("upstream marker leaked into request")
				}
				if tc.probe != "" {
					w.Header().Set("X-Allstack-Probe", tc.probe)
				}
				w.Header().Set("X-Allstack-Upstream", "127.0.0.1:8091")
				_, _ = w.Write([]byte(`{"status":"ok"}`))
			}))
			defer server.Close()
			results := Validate(t.Context(), []byte(raw), Input{Target: server.URL}, Config{ReplayNginxProbe: "current"})
			if len(results) != 1 || results[0].Status != tc.want {
				t.Fatalf("got %+v", results)
			}
		})
	}
}

func TestNginxLimitsAssetRequests(t *testing.T) {
	const raw = `{"cases":[{"caseId":"home","type":"http","kind":"nginxHome","path":"/"}]}`
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("external request")
	}))
	defer external.Close()
	for _, tc := range []struct {
		name, page string
		want       Status
	}{
		{"external", `<h1>静态网页</h1><script src="` + external.URL + `/app.js"></script>`, Passed},
		{"plain-text", `{"status":"ok"}`, AssertionFailed},
		{"empty", `<main></main>`, AssertionFailed},
		{"traversal", `<script src="/%2e%2e/app.js"></script>`, AssertionFailed},
		{"credentials", `<script src="https://alice@example.org/app.js"></script>`, AssertionFailed},
		{"no-file", `<script src="/app.js"></script>`, AssertionFailed},
		{"api", `<script src="/api/health"></script>`, AssertionFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(dir+"/dist", 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dir+"/dist/index.html", []byte(tc.page), 0600); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/" {
					t.Errorf("unexpected request to %s", r.URL.Path)
				}
				w.Header().Set("Content-Type", "text/html")
				_, _ = w.Write([]byte(tc.page))
			}))
			defer server.Close()
			runTests(t, raw, Input{Target: server.URL, ProjectDir: dir}, tc.want)
		})
	}
}
