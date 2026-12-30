package acceptance

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func runTests(t *testing.T, rules string, input Input, expected ...Status) []Result {
	t.Helper()
	results := Validate(t.Context(), json.RawMessage(rules), input, Config{})
	if len(expected) != len(results) {
		t.Fatalf("got %d results, expected %d: %+v", len(results), len(expected), results)
	}
	for i, status := range expected {
		if outcome := results[i]; outcome.Status != status {
			t.Errorf("case %s got status %s, expected %s: %+v", outcome.CaseID, outcome.Status, status, outcome)
		}
	}
	return results
}

func TestFilesCheckTypeContentAndScope(t *testing.T) {
	project := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "介绍.html"), []byte("<h1>你好</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	externalName := filepath.Join(outside, "private.html")
	if err := os.WriteFile(externalName, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(externalName, filepath.Join(project, "link.html")); err != nil {
		t.Skipf("cannot create a symlink on this system: %v", err)
	}
	runTests(t, `{"cases":[
		{"caseId":"a","type":"file","path":"介绍.html","extension":".html","contains":"你好","match":"<h1>.*</h1>"},
		{"caseId":"b","type":"file","path":"介绍.html","kind":"directory"},
		{"caseId":"c","type":"file","path":"missing.txt"},
		{"caseId":"d","type":"file","path":"../private.html"},
		{"caseId":"e","type":"file","path":"link.html","contains":"private"}
	]}`, Input{ProjectDir: project}, Passed, AssertionFailed, AssertionFailed, RunnerError, AssertionFailed)
}

func TestHTTPDoesNotConfuseMissingServiceAndBadResponse(t *testing.T) {
	rules := `{"cases":[{"caseId":"books","type":"http","path":"/books","assert":[{"path":"items","count":1}]}]}`
	unused, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dead := "http://" + unused.Addr().String()
	unused.Close()
	runTests(t, rules, Input{Target: dead}, EnvironmentNotReady)

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(writer, `{"items":[]}`)
	}))
	defer server.Close()
	results := runTests(t, rules, Input{Target: server.URL}, AssertionFailed)
	if results[0].Expected != 1 || results[0].Actual != 0 {
		t.Fatalf("missing assertion evidence: %+v", results[0])
	}
}

func TestHTTPUsesRunSpecificDataCookiesTokensAndCleanup(t *testing.T) {
	var created, removed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		switch req.Method + " " + req.URL.Path {
		case "POST /books":
			var book struct{ Title string }
			if err := json.NewDecoder(req.Body).Decode(&book); err != nil || !strings.HasPrefix(book.Title, "练习-") ||
				len(strings.TrimPrefix(book.Title, "练习-")) != 32 {
				writer.WriteHeader(http.StatusBadRequest)
				return
			}
			http.SetCookie(writer, &http.Cookie{Name: "practice", Value: "sample", Path: "/"})
			writer.WriteHeader(http.StatusCreated)
			fmt.Fprint(writer, `{"id":9007199254740993,"token":"learner-token"}`)
			created.Store(true)
		case "GET /books/9007199254740993", "DELETE /books/9007199254740993":
			if cookie, err := req.Cookie("practice"); err != nil || cookie.Value != "sample" ||
				req.Header.Get("Authorization") != "Bearer learner-token" || !created.Load() {
				writer.WriteHeader(http.StatusForbidden)
				return
			}
			if req.Method == "DELETE" {
				removed.Store(true)
				writer.WriteHeader(http.StatusNoContent)
				return
			}
			if req.URL.Query().Get("limit") != "1" {
				writer.WriteHeader(http.StatusBadRequest)
				return
			}
			fmt.Fprint(writer, `{"book":null}`)
		default:
			http.NotFound(writer, req)
		}
	}))
	defer server.Close()
	runTests(t, `{"cases":[
		{"caseId":"create","type":"http","method":"POST","path":"/books","body":{"title":"练习-${runId}"},"statusCode":201,"capture":{"bookId":"id","token":"token"}},
		{"caseId":"lookup","type":"http","path":"/books/${bookId}","headers":{"Authorization":"Bearer ${token}"},"query":{"limit":1},"assert":[{"path":"book.title","equals":"练习-${runId}"}]},
		{"caseId":"cleanup","type":"http","method":"DELETE","path":"/books/${bookId}","headers":{"Authorization":"Bearer ${token}"},"cleanup":true,"statusCode":204},
		{"caseId":"never-created","type":"http","method":"DELETE","path":"/books/${unavailable}","cleanup":true,"statusCode":204}
	]}`, Input{Target: server.URL}, Passed, AssertionFailed, Passed, Passed)
	if !removed.Load() {
		t.Fatal("the created resource was not removed")
	}
}

func TestHTTPDoesNotFollowRedirectToAnUnselectedOrigin(t *testing.T) {
	var outsideHit atomic.Bool
	outside := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		outsideHit.Store(true)
	}))
	defer outside.Close()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		http.Redirect(writer, req, outside.URL, http.StatusFound)
	}))
	defer server.Close()
	runTests(t, `{"cases":[{"caseId":"redirect","type":"http","path":"/"}]}`, Input{Target: server.URL}, AssertionFailed)
	if outsideHit.Load() {
		t.Fatal("a server redirected the evaluator beyond the authorized origin")
	}
}

func TestSQLiteReadOnlyQueriesAndResults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "本地 练习.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("CREATE TABLE books (id INTEGER PRIMARY KEY, title TEXT); INSERT INTO books VALUES (1, '算法')")
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	runTests(t, `{"cases":[
		{"caseId":"count","type":"database","driver":"sqlite","query":"SELECT title FROM books","assert":[{"count":1},{"path":"0.title","equals":"算法"}]},
		{"caseId":"no-write","type":"database","driver":"sqlite","query":"DELETE FROM books"},
		{"caseId":"wrong-table","type":"database","driver":"sqlite","query":"SELECT * FROM missing"}
	]}`, Input{DatabasePath: path}, Passed, RunnerError, AssertionFailed)
}

func TestMySQLPracticeSettingsRejectRemoteAndDiscardDSNOptions(t *testing.T) {
	if _, _, err := databaseConnection("mysql", Input{DatabaseDSN: "user:password@tcp(nonlocal.invalid:3306)/practice"}); err == nil {
		t.Fatal("nonlocal MySQL address accepted")
	}
	_, dsn, err := databaseConnection("mysql", Input{
		DatabaseDSN: "user:password@tcp(127.0.0.1:3306)/practice?multiStatements=true&allowAllFiles=true",
	})
	if err != nil || strings.Contains(dsn, "multiStatements") || strings.Contains(dsn, "allowAllFiles") {
		t.Fatal("MySQL evaluator retained unsupported DSN options")
	}
	runTests(t, `{"cases":[{"caseId":"mysql","type":"database","driver":"mysql","query":"SELECT 1"}]}`,
		Input{DatabaseDSN: "user:credential@tcp(nonlocal.invalid:3306)/practice"}, EnvironmentNotReady)
}

func TestCancelledCasesReportCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	results := Validate(ctx, json.RawMessage(`{"cases":[{"caseId":"a","type":"file","path":"x"}]}`), Input{}, Config{})
	if len(results) != 1 || results[0].Status != Cancelled {
		t.Fatalf("unexpected results: %+v", results)
	}
}

func TestBrowserLauncherAgainstDevelopmentComponents(t *testing.T) {
	runnerDir := os.Getenv("ALLSTACK_TEST_RUNNER_DIR")
	if runnerDir == "" {
		t.Skip("set ALLSTACK_TEST_RUNNER_DIR to the prepared Playwright package")
	}
	rules := json.RawMessage(`{"cases":[{"caseId":"form","type":"browser","steps":[
		{"action":"goto","path":"/"},
		{"action":"click","selector":"button"},
		{"action":"text","selector":"#output","value":"请输入姓名"},
		{"action":"fill","selector":"#name","value":"小林"},
		{"action":"click","selector":"button"},
		{"action":"text","selector":"#output","value":"报名成功：小林"}
	]}]}`)
	for variant, expected := range map[string]Status{"pass": Passed, "fail": AssertionFailed} {
		t.Run(variant, func(t *testing.T) {
			target, err := filepath.Abs(filepath.Join("..", "..", "examples", "acceptance", "browser", variant, "index.html"))
			if err != nil {
				t.Fatal(err)
			}
			results := Validate(t.Context(), rules, Input{Target: target}, Config{RunnerDir: runnerDir})
			if len(results) != 1 || results[0].Status != expected {
				t.Fatalf("unexpected results: %+v", results)
			}
		})
	}
}
