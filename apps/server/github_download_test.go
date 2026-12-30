package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"allstack/internal/content"
	"allstack/internal/worktree"
)

func TestDownloadWorktreePRSnapshot(t *testing.T) {
	ctx := t.Context()
	g := newGitHub("", "")
	files := map[string][]byte{
		"src/note.txt":                  []byte("学生目录\n"),
		"src/copy.txt":                  []byte("学生目录\n"),
		"static/icon.png":               {0x89, 0x50, 0, 0x87},
		"assets/.gitkeep":               {},
		"node_modules/library/index.js": []byte("ignored"),
		".DS_Store":                     []byte("ignored"),
	}
	digest, err := worktree.DigestFiles(files)
	if err != nil {
		t.Fatal(err)
	}
	fixture := githubFixtureFiles(t, files)
	const prefix = "/repos/fork/learner/git/"
	const subtree = "ab12345678901234567890123456789012345678"
	var mu sync.Mutex
	requests := map[string]int{}
	g.client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		requests[r.URL.RequestURI()]++
		mu.Unlock()
		if r.URL.Path == prefix+"trees/"+testTree && r.URL.RawQuery == "" {
			return treeResponse(t, map[string]any{"tree": []any{map[string]string{"type": "tree", "mode": "040000", "path": "lab", "sha": subtree}}}), nil
		}
		return fixture.RoundTrip(r)
	})
	v, err := g.verify(ctx, githubRef{owner: "base", repo: "course", pull: "7"}, "lab")
	if err != nil {
		t.Fatal(err)
	}
	mixed := json.RawMessage(`{"cases":[{"type":"file","caseId":"note","path":"src/note.txt","firstLine":"学生目录"},{"type":"browser","caseId":"page"}]}`)
	got, err := g.downloadWorktree(ctx, v, digest, content.Record{Rule: mixed})
	if err != nil {
		t.Fatal(err)
	}
	delete(files, "node_modules/library/index.js")
	delete(files, ".DS_Store")
	if !reflect.DeepEqual(got, files) {
		t.Fatalf("unexpected files %v", got)
	}
	expected := map[string]int{
		"/repos/base/course/pulls/7":                 1,
		prefix + "commits/" + testCommit:             1,
		prefix + "trees/" + testTree:                 1,
		prefix + "trees/" + subtree + "?recursive=1": 1,
	}
	for _, contents := range files {
		expected[prefix+"blobs/"+worktree.BlobID(contents)] = 1
	}
	if !reflect.DeepEqual(requests, expected) {
		t.Fatalf("got requests %v, expected %v", requests, expected)
	}
}

func TestDownloadWorktreeRejectsPartialOrWrongData(t *testing.T) {
	cases := []struct {
		name, code   string
		withoutBlobs bool
	}{
		{"mismatched digest", "WORKTREE_MISMATCH", true},
		{"too many objects", "GITHUB_WORKTREE_INVALID", true},
		{"expanded size limit", "GITHUB_WORKTREE_INVALID", true},
		{"truncated", "GITHUB_WORKTREE_INVALID", true},
		{"symlink", "GITHUB_WORKTREE_INVALID", true},
		{"escape", "GITHUB_WORKTREE_INVALID", true},
		{"wrong SHA", "GITHUB_VERIFICATION_PENDING", false},
		{"wrong bytes", "GITHUB_VERIFICATION_PENDING", false},
		{"wrong size", "GITHUB_VERIFICATION_PENDING", false},
		{"mixed rule fails", "REMOTE_CHECK_FAILED", false},
		{"missing", "GITHUB_METADATA_INVALID", false},
		{"interrupted", "GITHUB_VERIFICATION_PENDING", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGitHub("", "")
			v := verification{Repository: githubRoot + "student/lesson", CommitSHA: testCommit, treeSHA: testTree}
			files := exampleFiles()
			if tc.name == "too many objects" {
				for i := range maxReplayObjects {
					files[fmt.Sprint(i)] = []byte{byte(i)}
				}
			}
			digest, err := worktree.DigestFiles(files)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "mismatched digest" {
				digest = strings.Repeat("3", 64)
			}
			var entries []map[string]any
			if tc.name == "expanded size limit" {
				// Many aliases of one object must still count against the unpacked limit.
				var manifest worktree.Manifest
				for i := range 3 {
					name := fmt.Sprint(i)
					blob := worktree.Blob{SHA: testCommit, Size: 20 << 20}
					if err := manifest.Add(name, blob); err != nil {
						t.Fatal(err)
					}
					entries = append(entries, map[string]any{"type": "blob", "mode": "100644", "path": name, "size": blob.Size, "sha": blob.SHA})
				}
				digest, err = manifest.Digest()
				if err != nil {
					t.Fatal(err)
				}
			}
			var blobs atomic.Int32
			g.client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
				value, ok := evidenceObject(r, files)
				if !ok {
					return nil, fmt.Errorf("unexpected request %s", r.URL)
				}
				data := value.(map[string]any)
				if strings.Contains(r.URL.Path, "/git/trees/") {
					first := data["tree"].([]map[string]any)[0]
					switch tc.name {
					case "expanded size limit":
						data["tree"] = entries
					case "truncated":
						data["truncated"] = true
					case "symlink":
						first["mode"] = "120000"
					case "escape":
						first["path"] = "../escape"
					}
				} else {
					blobs.Add(1)
					if strings.HasSuffix(r.URL.Path, worktree.BlobID(files["notes/readme.txt"])) {
						switch tc.name {
						case "wrong SHA":
							data["sha"] = testCommit
						case "wrong bytes":
							data["content"] = bytes.Repeat([]byte("z"), len(files["notes/readme.txt"]))
						case "wrong size":
							data["size"] = 5
						case "missing":
							return &http.Response{StatusCode: 404, Body: io.NopCloser(bytes.NewReader(nil))}, nil
						case "interrupted":
							return nil, context.DeadlineExceeded
						}
					}
				}
				return treeResponse(t, data), nil
			})
			rule := json.RawMessage(`{"cases":[{"type":"http","caseId":"api"}]}`)
			if tc.name == "mixed rule fails" {
				rule = json.RawMessage(`{"cases":[{"type":"file","caseId":"a","path":"missing.txt"},{"type":"browser","caseId":"b"}]}`)
			}
			got, err := g.downloadWorktree(t.Context(), v, digest, content.Record{Rule: rule})
			var f failure
			if got != nil || !errors.As(err, &f) || f.Code != tc.code {
				t.Fatalf("got %v / %v, expected %s", got, err, tc.code)
			}
			if tc.withoutBlobs != (blobs.Load() == 0) {
				t.Fatalf("unexpected download count %d", blobs.Load())
			}
		})
	}
}

func TestDownloadWorktreeLargerBlob(t *testing.T) {
	if testing.Short() {
		t.Skip("large file")
	}
	// A 6 MiB file plus the JSON envelope exceeds the generic 8 MiB HTTP limit.
	files := map[string][]byte{"practice.db": bytes.Repeat([]byte{0x88}, 6<<20)}
	digest, err := worktree.DigestFiles(files)
	if err != nil {
		t.Fatal(err)
	}
	g := newGitHub("", "")
	g.client.Transport = githubFixtureFiles(t, files)
	v := verification{Repository: githubRoot + "student/test", CommitSHA: testCommit, treeSHA: testTree}
	got, err := g.downloadWorktree(t.Context(), v, digest, content.Record{})
	if err != nil || !reflect.DeepEqual(files, got) {
		t.Fatalf("wrong large blob: %v", err)
	}
}

func TestPublicDownloadWorktree(t *testing.T) {
	if os.Getenv("ALLSTACK_SMOKE_GITHUB") != "1" {
		t.Skip("set ALLSTACK_SMOKE_GITHUB=1 to read the pinned public example")
	}
	g := newGitHub("", "")
	v, err := g.verify(t.Context(), githubRef{owner: "octocat", repo: "Hello-World", sha: "7fd1a60b01f91b314f59955a4e4d4e80d8edf11d"}, "")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"README": []byte("Hello World!\n")}
	digest, err := worktree.DigestFiles(files)
	if err != nil {
		t.Fatal(err)
	}
	got, err := g.downloadWorktree(t.Context(), v, digest, content.Record{})
	if err != nil || !reflect.DeepEqual(files, got) {
		t.Fatalf("public GitHub snapshot mismatch: %v", err)
	}
}
