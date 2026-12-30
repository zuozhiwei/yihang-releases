package main

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"allstack/internal/acceptance"
	"allstack/internal/offlinecatalog"
	"github.com/zalando/go-keyring"
)

func TestPortableProgressFollowsDirectory(t *testing.T) {
	keyring.MockInit()
	t.Setenv("ALLSTACK_API", "http://127.0.0.1:1")
	t.Setenv("ALLSTACK_RUNNER", "")
	ctx := t.Context()
	root := t.TempDir()
	path := filepath.Join(root, "catalog.db")
	release, err := offlinecatalog.Export(ctx, "", path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	bundle := portableBundle{catalog: string(data)}
	open := func(name string) *Desktop {
		t.Helper()
		dir := filepath.Join(root, name)
		d, err := bundle.open(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		if d.offlineMode.Load() != !officialBuild || d.release != release.ToVersion || d.root != filepath.Join(dir, "一行数据") {
			t.Fatal("portable desktop did not use the published snapshot and adjacent data folder")
		}
		if files, err := filepath.Glob(filepath.Join(d.root, ".catalog-*")); err != nil || len(files) != 0 {
			t.Fatalf("snapshot left on disk %v %v", files, err)
		}
		return d
	}
	d := open("第一次 启动")
	task := d.offlineTasks["workspace-folders"]
	res := quizTry(t, d, firstQuizPath, task.TaskVersion, 0, task.Quiz[0].Answers[0])
	d.close()
	if !res.Correct {
		t.Fatal("offline answer failed")
	}
	if err := os.Rename(filepath.Join(root, "第一次 启动"), filepath.Join(root, "移动后")); err != nil {
		t.Fatal(err)
	}
	for name, index := range map[string]int{"移动后": 1, "另一个人": 0} {
		d = open(name)
		got := quizGet(t, d, firstQuizPath)
		d.close()
		if got.NextIndex != index {
			t.Fatalf("%s: got progress %d, want %d", name, got.NextIndex, index)
		}
	}
}

func TestPortableBrowserCache(t *testing.T) {
	ctx := t.Context()
	cache := t.TempDir()
	pack := func(path string) portableBundle {
		t.Helper()
		var raw strings.Builder
		z := zip.NewWriter(&raw)
		w, err := z.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("test")); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		return portableBundle{runner: raw.String(), runnerID: strings.Repeat("1", 64)}
	}
	bad := pack("../bad")
	if _, err := bad.prepareRunner(ctx, cache); err == nil {
		t.Fatal("accepted invalid path")
	}
	const path = "node_modules/playwright-core/.local-browsers/browser.exe"
	bundle := pack(path)
	for i := range 3 {
		dir, err := bundle.prepareRunner(ctx, cache)
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, path)
		data, err := os.ReadFile(file)
		if err != nil || string(data) != "test" {
			t.Fatalf("missing component on run %d: %v", i, err)
		}
		if i == 1 {
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestBrowserPreparationIsLazy(t *testing.T) {
	calls := 0
	cfg := acceptance.Config{PrepareRunner: func(context.Context) (string, error) {
		calls++
		return "", errors.New("cache unavailable")
	}}
	input := acceptance.Input{ProjectDir: t.TempDir()}
	acceptance.Validate(t.Context(), []byte(`{"cases":[{"caseId":"a","type":"file","path":"foo.txt"}]}`), input, cfg)
	if calls != 0 {
		t.Fatal("file check unpacked browser")
	}
	results := acceptance.Validate(t.Context(), []byte(`{"cases":[{"caseId":"a","type":"browser"},{"caseId":"b","type":"browser"}]}`), input, cfg)
	if calls != 1 || len(results) != 2 || results[0].Status != acceptance.EnvironmentNotReady || results[1].Status != acceptance.EnvironmentNotReady {
		t.Fatalf("got %d preparations, results %#v", calls, results)
	}
}
