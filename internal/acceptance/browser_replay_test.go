package acceptance

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplayCatalogOnlyServedByIsolatedFixture(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ALLSTACK_REPLAY_CHROMIUM", "/usr/bin/chromium")
	for _, pair := range runnerEnv(dir) {
		if strings.HasPrefix(pair, "ALLSTACK_REPLAY_") {
			t.Fatal("desktop inherited the replay switch")
		}
	}
	for _, tc := range []struct {
		catalog         bool
		method, keyword string
		status          int
		body            string
	}{
		{false, "GET", "数据库", 404, ""},
		{true, "GET", "数据库", 200, `{"items":[{"id":1,"title":"数据库入门"}]}`},
		{true, "GET", "不存在的图书_az98", 200, `{"items":[]}`},
		{true, "POST", "数据库", 405, ""},
	} {
		addr, closeServer, msg := browserTarget(rule{}, Input{ProjectDir: dir}, Config{ReplayBooks: tc.catalog})
		if msg != "" {
			t.Fatal(msg)
		}
		t.Cleanup(closeServer)
		req, err := http.NewRequestWithContext(t.Context(), tc.method, addr+"api/books?keyword="+tc.keyword, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != tc.status || (tc.body != "" && tc.body != string(data)) {
			t.Fatalf("unexpected replay API status %d body %q: %v", resp.StatusCode, data, err)
		}
	}
}
