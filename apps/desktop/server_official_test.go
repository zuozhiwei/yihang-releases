//go:build official

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"allstack/internal/offlinecatalog"
	"github.com/zalando/go-keyring"
)

type disconnectedTransport struct{ t *testing.T }

func (tr disconnectedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != "s.somecoder.cn" {
		tr.t.Fatalf("unexpected origin %s", req.URL)
	}
	return nil, errors.New("test: no internet connection")
}

func TestOfficialServerLock(t *testing.T) {
	keyring.MockInit()
	const origin = "https://s.somecoder.cn"
	const other = "https://other.example"
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "catalog.db")
	if _, err := offlinecatalog.Export(ctx, "", path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ALLSTACK_API", other)
	for _, kind := range []string{"installed", "portable"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			dir := root
			if kind == "portable" {
				dir = filepath.Join(root, "全栈学徒营数据")
			}
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			saved := filepath.Join(dir, "selected-server")
			if err := os.WriteFile(saved, []byte(other), 0600); err != nil {
				t.Fatal(err)
			}
			open := func() *Desktop {
				t.Helper()
				var d *Desktop
				var err error
				if kind == "portable" {
					b := portableBundle{catalog: string(data), endpoint: other}
					d, err = b.open(ctx, root)
				} else {
					d, err = configuredDesktop(ctx, root, other, os.Getenv("ALLSTACK_API"), "")
					if err == nil {
						err = d.loadResources(ctx, path, false)
					}
				}
				if err != nil {
					t.Fatal(err)
				}
				d.client.Transport = disconnectedTransport{t}
				return d
			}
			d := open()
			state, err := d.Request(ctx, operation{Action: "serverSettings"})
			if err != nil || state != (serverSettings{Current: origin, Next: origin, Default: origin, Locked: true}) || d.cloud.String() != origin {
				t.Fatalf("wrong official settings %+v %v", state, err)
			}
			for _, addr := range []string{other, ""} {
				if _, err := d.Request(ctx, operation{Action: "setServer", Path: addr}); err == nil {
					t.Fatal("allowed settings override")
				}
			}
			if _, err := d.sync(ctx, false); !errors.Is(err, errDisconnected) {
				t.Fatalf("expected offline fallback, got %v", err)
			}
			result, err := d.Request(ctx, operation{Action: "cloud", Method: "GET", Path: firstQuizPath})
			if err != nil || !result.(offlineQuizState).Offline {
				t.Fatalf("offline fallback failed %v", err)
			}
			if _, err := d.setOffline(ctx, json.RawMessage("true")); err != nil {
				t.Fatal(err)
			}
			d.close()
			t.Setenv("ALLSTACK_API", "")
			d = open()
			defer d.close()
			if !d.offlineMode.Load() || d.cloud.String() != origin {
				t.Fatal("lost manual offline setting or used stored server")
			}
			if _, err := d.catalog.ExecContext(ctx, `UPDATE content_cache_records SET payload=json_set(payload,'$.taskVersion',99) WHERE kind='tasks' AND id='workspace-folders'`); err != nil {
				t.Fatal(err)
			}
			if _, err := d.offlineQuiz(ctx, "GET", firstQuizPath, nil); err == nil {
				t.Fatal("applied stale answer key to a revised task")
			}
		})
	}
}
