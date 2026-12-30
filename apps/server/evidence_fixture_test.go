package main

import (
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"allstack/internal/worktree"
)

func exampleFiles() map[string][]byte {
	return map[string][]byte{"notes/readme.txt": []byte("我的学习笔记\n为课程练习准备资料。\n"), "assets/.gitkeep": {}}
}

func writeFixtureDirectory(t *testing.T, dir string, files map[string][]byte) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), dir)
	for name, data := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func exampleDigest(t *testing.T) string {
	t.Helper()
	digest, err := worktree.DigestFiles(exampleFiles())
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

func evidenceObject(r *http.Request, files map[string][]byte) (any, bool) {
	path := r.URL.Path
	key := path[strings.LastIndexByte(path, '/')+1:]
	switch {
	case strings.Contains(path, "/git/trees/") && r.URL.Query().Get("recursive") == "1":
		entries := []map[string]any{}
		for name, b := range files {
			entries = append(entries, map[string]any{"path": name, "mode": "100644", "type": "blob", "sha": worktree.BlobID(b), "size": len(b)})
		}
		return map[string]any{"sha": key, "tree": entries}, true
	case strings.Contains(path, "/git/blobs/"):
		for _, b := range files {
			if worktree.BlobID(b) == key {
				return map[string]any{"sha": key, "size": len(b), "encoding": "base64", "content": base64.StdEncoding.EncodeToString(b)}, true
			}
		}
	}
	return nil, false
}
func syncPass(t *testing.T, h http.Handler, token string, in submissionInput) {
	t.Helper()
	expect[any](t, api(h, "PUT", "/api/me/checks/"+in.TaskID, token, in.SelfTest), 204)
}
