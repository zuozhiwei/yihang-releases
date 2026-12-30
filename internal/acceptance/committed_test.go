package acceptance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"allstack/internal/worktree"
)

func TestLocalAndCommittedFileAssertionsAgree(t *testing.T) {
	rules := json.RawMessage(`{"cases":[
        {"type":"file","caseId":"assets","path":"assets","kind":"directory","nonEmpty":true},
        {"type":"file","caseId":"page","path":"index.html","extension":".html","firstLine":"<!doctype html>","html":["doctype","heading"],"match":"Hi","contains":"<h1>"}
    ]}`)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets", "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	set := func(name, body string) {
		t.Helper()
		files[name] = []byte(body)
		if err := os.WriteFile(filepath.Join(dir, name), files[name], 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want Status, caseID string) {
		t.Helper()
		var manifest worktree.Manifest
		for name, data := range files {
			if err := manifest.Add(name, worktree.Blob{SHA: worktree.BlobID(data), Size: int64(len(data))}); err != nil {
				t.Fatal(err)
			}
		}
		local := Validate(t.Context(), rules, Input{ProjectDir: dir}, Config{})
		remote, err := CheckCommittedFiles(t.Context(), rules, &manifest, func(b worktree.Blob) ([]byte, error) { return files["index.html"], nil })
		if err != nil || remote.Status != want || remote.CaseID != caseID {
			t.Fatalf("unexpected committed result %+v, %v", remote, err)
		}
		for _, r := range local {
			if r.Status != Passed {
				if r.Status != want || r.CaseID != caseID {
					t.Fatalf("local and remote disagree: %+v %+v", r, remote)
				}
				return
			}
		}
		if want != Passed {
			t.Fatalf("unexpected local pass %+v", local)
		}
	}
	set("index.html", "\ufeff<!doctype html>\r\n<h1>Hi</h1>")
	set("assets/.DS_Store", "cache")
	check(AssertionFailed, "assets")
	set("assets/.gitkeep", "")
	check(Passed, "")
	for _, page := range []string{"<!doctype html>\n<!-- <h1>Hi</h1> -->", "<!doctype html>\n<h1>Hello</h1>", "<!doctype html>\n<H1>Hi</H1>", "<!doctype html>\n<h1>Hi</h1>\xff"} {
		set("index.html", page)
		check(AssertionFailed, "page")
	}
}
