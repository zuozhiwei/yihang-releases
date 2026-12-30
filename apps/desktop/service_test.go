package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"allstack/content/seed"
	"allstack/internal/acceptance"
	"allstack/internal/content"
	"allstack/internal/localstore"
	"github.com/zalando/go-keyring"
)

// A source-only checkout has no frontend build. Exercise the same public
// preview contract in Go tests, and check the actual package when present.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == monitorArg {
		captureCrash(monitorRoot(), os.Stdin)
		return
	}
	if os.Getenv("YIHANG_TEST_PANIC_CHILD") == "1" {
		startCrashMonitor()
		panic("do-not-store /Users/TestUser/work/demo-secret")
	}
	var b content.Batch
	if err := json.Unmarshal([]byte(seed.Data), &b.Upserts); err != nil {
		panic(err)
	}
	want, err := json.Marshal(b.Public().Upserts)
	if err != nil {
		panic(err)
	}
	if previewErr != nil {
		offlinePreview = want
	} else {
		var got content.Batch
		if err := json.Unmarshal(offlinePreview, &got.Upserts); err != nil {
			panic(err)
		}
		actual, err := json.Marshal(got.Upserts)
		if err != nil || string(actual) != string(want) {
			panic("rebuild desktop assets: unexpected preview data")
		}
	}
	os.Exit(m.Run())
}

func TestOfflinePersistenceAndDraft(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "全栈 学习库")
	keyring.MockInit()
	d, err := newDesktop(ctx, path, "http://127.0.0.1:1", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Request(ctx, operation{Action: "progress", TaskID: "file-workspace", TaskVersion: 1, Completed: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Request(ctx, operation{Action: "progress", TaskID: "file-workspace", TaskVersion: 1}); err != nil {
		t.Fatal(err)
	}
	draft := json.RawMessage(`{"repository":"https://github.com/example/course","pending":true,"idempotencyKey":"same-on-retry"}`)
	if err := d.store.Save(ctx, "offline", "task/file-workspace", draft); err != nil {
		t.Fatal(err)
	}
	fixture, err := filepath.Abs("../../examples/acceptance/files/pass")
	if err != nil {
		t.Fatal(err)
	}
	response, err := d.runCheck(ctx, "file-workspace", acceptance.Input{ProjectDir: fixture})
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range response.([]acceptance.Result) {
		if result.Status != acceptance.Passed {
			t.Fatalf("%+v", result)
		}
	}
	if _, err := d.cloudCall(ctx, "POST", "/api/submissions", draft); err == nil {
		t.Fatal("offline request accepted")
	}
	d.close()
	d, err = newDesktop(ctx, path, "http://127.0.0.1:1", "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	saved, err := d.store.Read(ctx, "offline", "task/file-workspace")
	if err != nil || string(saved) != string(draft) {
		t.Fatalf("draft=%s err=%v", saved, err)
	}
	items, err := d.store.PendingProgress(ctx, "offline")
	if err != nil || len(items) != 1 || !items[0].Completed {
		t.Fatalf("lost completed tutorial: %+v, %v", items, err)
	}
	checks, err := d.store.Checks(ctx, "offline", "file-workspace")
	if err != nil || len(checks) != 1 || len(checks[0].WorktreeDigest) != 64 {
		t.Fatalf("check history=%v err=%v", checks, err)
	}
	if _, err := os.Stat(filepath.Join(path, "content.db")); err != nil {
		t.Fatal(err)
	}
}

func TestGuestAdoptsOfflineAndSendsProgress(t *testing.T) {
	ctx := context.Background()
	keyring.MockInit()
	submitted := make(chan struct{}, 1)
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/guest":
			_, _ = w.Write([]byte(`{"token":"temporary-token","user":{"id":"guest-id","role":"guest"}}`))
		case "/api/me":
			_, _ = w.Write([]byte(`{"id":"guest-id","role":"guest"}`))
		case "/api/progress/file-workspace":
			if r.Header.Get("Authorization") != "Bearer temporary-token" {
				http.Error(w, "missing authorization", 401)
				return
			}
			submitted <- struct{}{}
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()
	d, err := newDesktop(ctx, t.TempDir(), remote.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	if err := d.store.RememberProgress(ctx, "offline", localstore.Progress{TaskID: "file-workspace", TaskVersion: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.cloudCall(ctx, "GET", "/api/me", nil); err != nil {
		t.Fatal(err)
	}
	if d.currentProfile() != "guest-id" {
		t.Fatal("missing guest identity")
	}
	if err := d.sendProgress(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-submitted:
	default:
		t.Fatal("offline record was not submitted")
	}
	items, err := d.store.PendingProgress(ctx, "guest-id")
	if err != nil || len(items) != 0 {
		t.Fatalf("progress not acknowledged: %v, %v", items, err)
	}
	if _, err := d.cloudCall(ctx, "GET", "/invalid", nil); err == nil || errors.Is(err, context.Canceled) {
		t.Fatal("invalid route accepted")
	}
}
