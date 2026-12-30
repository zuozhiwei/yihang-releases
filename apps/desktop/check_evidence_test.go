package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"allstack/internal/acceptance"
	"allstack/internal/content"
	"allstack/internal/worktree"
)

func TestLocalCheckBindsOnlyChosenDirectory(t *testing.T) {
	dir := t.TempDir()
	for _, kind := range []string{"web", "database"} {
		record := content.Record{Kind: kind}
		filename := filepath.Join(dir, "index.html")
		input := acceptance.Input{Target: filename, DatabasePath: filename}
		if got, err := workDirectory(record, input); err != nil || got != dir {
			t.Fatal(kind, got, err)
		}
		input.ProjectDir = t.TempDir()
		if _, err := workDirectory(record, input); err == nil {
			t.Fatal("accepted unrelated source")
		}
		input.ProjectDir = dir
		input.Target = filepath.Join(dir, "node_modules", "index.html")
		input.DatabasePath = input.Target
		if _, err := workDirectory(record, input); err == nil {
			t.Fatal("accepted an ignored file")
		}
	}
	remote := acceptance.Input{Target: "http://127.0.0.1:8080/"}
	if _, err := workDirectory(content.Record{Kind: "web"}, remote); err == nil {
		t.Fatal("missing source")
	}
	if _, err := workDirectory(content.Record{Kind: "web"}, acceptance.Input{Target: "node_modules/site.html", ProjectDir: dir}); err == nil {
		t.Fatal("ignored relative path")
	}
}

func TestWorktreeChangesDuringRunNeverYieldProof(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte("v1"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := os.WriteFile(file, []byte("v2"), 0600); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	task := content.Record{Kind: "http", Evaluation: "auto", Rule: json.RawMessage(`{"cases":[{"caseId":"hello","type":"http","method":"GET","path":"/","statusCode":200}]}`)}
	run := func() ([]acceptance.Result, string) {
		return runBoundCheck(t.Context(), task, acceptance.Input{Target: srv.URL, ProjectDir: dir}, acceptance.Config{})
	}
	if result, digest := run(); digest != "" || len(result) != 1 || result[0].Status == acceptance.Passed || !strings.Contains(result[0].Message, "变化") {
		t.Fatalf("unstable work: %+v %q", result, digest)
	}
	if result, digest := run(); !worktree.ValidDigest(digest) || result[0].Status != acceptance.Passed {
		t.Fatalf("stable work: %+v %q", result, digest)
	}
}

func TestInspectGitForAssignment(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires git")
	}
	base := t.TempDir()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	git := func(args ...string) string {
		cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", base}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("fixture git: %v %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("remote", "add", "origin", "git@github.com:classroom/exercises.git")
	dir := filepath.Join(base, "file-workspace")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("lesson"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "file-workspace")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "exercise")
	state, err := inspectGit(t.Context(), dir)
	if err != nil || state.Dirty || state.Repository != "https://github.com/classroom/exercises" || state.Directory != "file-workspace" || state.SHA != git("rev-parse", "HEAD") {
		t.Fatal(state, err)
	}
}

func TestLocalFileChecksMatchGitSpellingAndJavaArtifacts(t *testing.T) {
	dir := t.TempDir()
	item := content.Record{ID: "java-cost", Kind: "file", Rule: json.RawMessage(`{"cases":[{"caseId":"source","type":"file","path":"Main.java","nonEmpty":true}]}`)}
	put := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("class Main{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want acceptance.Status) string {
		t.Helper()
		results, digest := runBoundCheck(t.Context(), item, acceptance.Input{ProjectDir: dir}, acceptance.Config{})
		if len(results) != 1 || results[0].Status != want || (digest != "") != (want == acceptance.Passed) {
			t.Fatalf("%+v %q", results, digest)
		}
		return digest
	}
	put("main.java")
	check(acceptance.AssertionFailed)
	if err := os.Rename(filepath.Join(dir, "main.java"), filepath.Join(dir, "Main.java")); err != nil {
		t.Fatal(err)
	}
	before := check(acceptance.Passed)
	put("Main.class")
	if before != check(acceptance.Passed) {
		t.Fatal("desktop bound a compiler artifact")
	}
	put("Other.java")
	if before == check(acceptance.Passed) {
		t.Fatal("ignored source file")
	}
}
