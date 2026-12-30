package acceptance

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"allstack/content/seed"
)

// Test published rules through the same entry point as the desktop application.
func checkSeed(t *testing.T, taskID string, input Input, want Status) {
	t.Helper()
	var catalog struct {
		Tasks []struct {
			ID   string
			Rule json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(seed.Data), &catalog); err != nil {
		t.Fatal(err)
	}
	for _, task := range catalog.Tasks {
		if task.ID != taskID {
			continue
		}
		results := Validate(t.Context(), task.Rule, input, Config{RunnerDir: os.Getenv("ALLSTACK_TEST_RUNNER_DIR")})
		if len(results) == 0 {
			t.Fatal("no checks")
		}
		status := Passed
		for _, r := range results {
			if r.Status == AssertionFailed {
				status = AssertionFailed
			} else if r.Status != Passed {
				t.Fatalf("check did not run: %+v", r)
			}
		}
		if status != want {
			t.Errorf("%s expected %s, got %+v", taskID, want, results)
		}
		return
	}
	t.Fatal("missing task " + taskID)
}

func TestSeedFilesRejectSuperficialSolutions(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, folder := range []string{"notes", "assets"} {
		if err := os.Mkdir(filepath.Join(dir, folder), 0700); err != nil {
			t.Fatal(err)
		}
	}
	in := Input{ProjectDir: dir}
	write("assets/.gitkeep", "")
	write("notes/readme.txt", "标题\n我的学习笔记")
	checkSeed(t, "file-workspace", in, AssertionFailed)
	write("notes/readme.txt", "\ufeff我的学习笔记\r\n第二行")
	checkSeed(t, "file-workspace", in, Passed)
	write("notes/readme.txt", "我的学习笔记\n\xff")
	checkSeed(t, "file-workspace", in, AssertionFailed)
	page := `<!doctype html><meta charset="utf-8"><title>介绍</title><main><h1>标题</h1><a href="https://example.com/">例子</a>`
	for _, extra := range []string{"", `<!--<p>自我介绍</p><ol><li>阅读</li><li>写作</li></ol>-->`, `<script>const text="<p>自我介绍</p><ol><li>阅读</li><li>写作</li></ol>"</script>`, `<p>自我介绍</p><ol><li>阅读</li></ol>`} {
		write("index.html", page+extra+"</main>")
		checkSeed(t, "html-profile", in, AssertionFailed)
	}
	write("index.html", page+"<p>自我介绍</p><ol><li>阅读</li><li>写作</li></ol></main>")
	checkSeed(t, "html-profile", in, Passed)
}

func TestSeedSQLiteChecksSchemaAndData(t *testing.T) {
	for _, tc := range []struct {
		name, columns, rows string
		want                Status
	}{
		{"no constraints", "id,title,stock", "", AssertionFailed},
		{"missing check", "id INTEGER PRIMARY KEY,title TEXT NOT NULL,stock INTEGER NOT NULL", "", AssertionFailed},
		{"missing pk", "id INTEGER,title TEXT NOT NULL,stock INTEGER NOT NULL CHECK(stock>=0)", "", AssertionFailed},
		{"unexpected row", "id INTEGER PRIMARY KEY,title TEXT NOT NULL,stock INTEGER NOT NULL CHECK(stock>=0)", ",(3,'额外',1)", AssertionFailed},
		{"valid", "id INTEGER PRIMARY KEY,title TEXT NOT NULL,stock INTEGER NOT NULL CHECK (stock >= 0)", "", Passed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := filepath.Join(t.TempDir(), "books.db")
			db, err := sql.Open("sqlite", name)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := db.Exec("CREATE TABLE books(" + tc.columns + "); INSERT INTO books VALUES(1,'数据库入门',3),(2,'Java 实践',0)" + tc.rows); err != nil {
				t.Fatal(err)
			}
			checkSeed(t, "sqlite-catalog", Input{DatabasePath: name}, tc.want)
		})
	}
}

func TestSeedSpringRequiresActualPagination(t *testing.T) {
	for _, broken := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			first := `{"id":1,"title":"数据库入门","stock":3}`
			second := `{"id":2,"title":"Java 实践","stock":0}`
			switch {
			case r.URL.Path == "/api/health":
				fmt.Fprint(w, `{"status":"ok"}`)
			case q.Get("size") == "0":
				w.WriteHeader(400)
			case q.Get("keyword") == "不存在的图书_az98":
				fmt.Fprint(w, `{"items":[],"page":1,"size":10,"total":0}`)
			case !broken && q.Get("size") == "1" && q.Get("keyword") == "":
				if q.Get("page") == "2" {
					first = second
				}
				fmt.Fprintf(w, `{"items":[%s],"page":%s,"size":1,"total":2}`, first, q.Get("page"))
			default:
				fmt.Fprintf(w, `{"items":[%s],"page":1,"size":10,"total":1}`, first)
			}
		}))
		defer server.Close()
		want := Passed
		if broken {
			want = AssertionFailed
		}
		checkSeed(t, "spring-catalog", Input{ProjectDir: "../../examples/acceptance/replay/spring", Target: server.URL}, want)
	}
}

func TestSeedBrowserFeedback(t *testing.T) {
	if os.Getenv("ALLSTACK_TEST_RUNNER_DIR") == "" {
		t.Skip("set ALLSTACK_TEST_RUNNER_DIR to the prepared Playwright package")
	}
	for _, tc := range []struct {
		task, fixture string
		want          Status
	}{
		{"css-layout", "layout/pass", Passed}, {"css-layout", "layout/fail", AssertionFailed},
		{"js-form", "browser/pass", Passed}, {"js-form", "browser/fail", AssertionFailed},
		{"js-form", "browser/static", AssertionFailed}, {"vue-catalog", "catalog/static", AssertionFailed},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			path, err := filepath.Abs(filepath.Join("../../examples/acceptance", tc.fixture, "index.html"))
			if err != nil {
				t.Fatal(err)
			}
			checkSeed(t, tc.task, Input{ProjectDir: filepath.Dir(path), Target: path}, tc.want)
		})
	}
	t.Run("css-comments", func(t *testing.T) {
		dir := t.TempDir()
		for name, text := range map[string]string{
			"index.html": "<!--style.css-->",
			"style.css":  "/* display:grid; @media (max-width:640px) */",
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
				t.Fatal(err)
			}
		}
		checkSeed(t, "css-layout", Input{ProjectDir: dir}, AssertionFailed)
	})
}

func TestSeedCatalogNeedsRealSearchLoadingEmptyFailureAndRetry(t *testing.T) {
	if os.Getenv("ALLSTACK_TEST_RUNNER_DIR") == "" {
		t.Skip("set ALLSTACK_TEST_RUNNER_DIR to the prepared Playwright package")
	}
	page, err := os.ReadFile("../../examples/acceptance/catalog/pass/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, from, to string
		want           Status
	}{
		{"valid", "", "", Passed},
		{"no loading", "加载中", "", AssertionFailed},
		{"stale on empty", "暂无结果", "数据库入门", AssertionFailed},
		{"missing error", "查询失败", "暂无结果", AssertionFailed},
		{"ignores response", "items.length ? items.map(book => book.title).join(' ') : '暂无结果'", "keyword === '数据库' ? '数据库入门' : '暂无结果'", AssertionFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var matches, misses atomic.Int32
			body := strings.Replace(string(page), tc.from, tc.to, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/":
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					fmt.Fprint(w, body)
				case "/api/books":
					w.Header().Set("Content-Type", "application/json")
					if r.URL.Query().Get("keyword") == "数据库" {
						matches.Add(1)
						fmt.Fprint(w, `{"items":[{"id":1,"title":"数据库入门"}]}`)
					} else {
						misses.Add(1)
						fmt.Fprint(w, `{"items":[]}`)
					}
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			checkSeed(t, "vue-catalog", Input{Target: server.URL}, tc.want)
			if tc.want == Passed && (matches.Load() < 2 || misses.Load() < 1) {
				t.Errorf("missing network calls: hits %d misses %d", matches.Load(), misses.Load())
			}
		})
	}
}
