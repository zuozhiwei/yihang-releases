package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"allstack/internal/content"
	"allstack/internal/worktree"
)

const committedFileRules = `{"cases":[
    {"caseId":"assets","type":"file","path":"assets","kind":"directory","nonEmpty":true},
    {"caseId":"intro","type":"file","path":"notes/readme.txt","firstLine":"我的学习笔记"},
    {"caseId":"text","type":"file","path":"notes/readme.txt","contains":"课程"}
]}`

func TestGitHubWorktreeRunsRulesAndBindsAllFiles(t *testing.T) {
	for _, tc := range []struct {
		name          string
		edit          func(map[string][]byte)
		digestMatches bool
		code          string
		message       string
	}{
		{"matching", func(f map[string][]byte) {}, true, "", ""},
		{"missing readme", func(f map[string][]byte) { delete(f, "notes/readme.txt") }, false, "REMOTE_CHECK_FAILED", "notes/readme.txt"},
		{"untracked inputs", func(f map[string][]byte) { f["new.txt"] = nil }, false, "WORKTREE_MISMATCH", "目录"},
		{"editor thumbnail", func(f map[string][]byte) { delete(f, "assets/.gitkeep"); f["assets/.DS_Store"] = []byte{0, 1} }, true, "REMOTE_CHECK_FAILED", "assets"},
		{"copied digest but rule fails", func(f map[string][]byte) { f["notes/readme.txt"] = []byte("错误的第一行\n课程") }, true, "REMOTE_CHECK_FAILED", "首行"},
		{"same first line changed body", func(f map[string][]byte) { f["notes/readme.txt"] = []byte("我的学习笔记\n课程内容改变") }, false, "WORKTREE_MISMATCH", "GitHub"},
		{"gitkeep", func(f map[string][]byte) { f["assets/.gitkeep"] = []byte("different") }, false, "WORKTREE_MISMATCH", "GitHub"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := exampleFiles()
			digest := exampleDigest(t)
			tc.edit(files)
			if tc.digestMatches {
				var err error
				digest, err = worktree.DigestFiles(files)
				if err != nil {
					t.Fatal(err)
				}
			}
			g := newGitHub("", "")
			g.client.Transport = githubFixtureFiles(t, files)
			v := verification{Repository: githubRoot + "student/course", CommitSHA: testCommit, treeSHA: testTree}
			err := g.verifyWorktree(t.Context(), v, content.Record{Rule: json.RawMessage(committedFileRules)}, digest)
			if tc.code == "" && err == nil {
				return
			}
			var f failure
			if !errors.As(err, &f) || f.Code != tc.code || !strings.Contains(f.Message, tc.message) {
				t.Fatalf("got %v, expected %s / %s", err, tc.code, tc.message)
			}
		})
	}
}

func treeResponse(t *testing.T, value any) *http.Response {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}
}

func TestGitHubWorktreeUsesPinnedPRSubtree(t *testing.T) {
	ctx := t.Context()
	g := newGitHub("", "")
	fixture := githubFixture(t)
	const subtree = "3333333333333333333333333333333333333333"
	blobs, trees := 0, 0
	g.client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		u := r.URL
		if u.Host != "api.github.com" || r.Method != "GET" {
			t.Fatalf("unexpected request %s", u)
		}
		switch {
		case u.Path == "/repos/fork/learner/git/trees/"+testTree && u.RawQuery == "":
			return treeResponse(t, map[string]any{"tree": []any{map[string]string{"type": "tree", "mode": "040000", "path": "file-workspace", "sha": subtree}}}), nil
		case strings.Contains(u.Path, "/git/trees/"):
			if u.Path != "/repos/fork/learner/git/trees/"+subtree || u.RawQuery != "recursive=1" {
				t.Fatalf("wrong subtree %s", u)
			}
			trees++
		case strings.Contains(u.Path, "/git/blobs/"):
			if u.Path != "/repos/fork/learner/git/blobs/"+worktree.BlobID(exampleFiles()["notes/readme.txt"]) {
				t.Fatalf("unexpected blob %s", u)
			}
			blobs++
		}
		return fixture.RoundTrip(r)
	})
	verified, err := g.verify(ctx, githubRef{owner: "base", repo: "course", pull: "7"}, "file-workspace")
	if err != nil {
		t.Fatal(err)
	}
	if err := g.verifyWorktree(ctx, verified, content.Record{Rule: json.RawMessage(committedFileRules)}, exampleDigest(t)); err != nil {
		t.Fatal(err)
	}
	if trees != 1 || blobs != 1 {
		t.Fatalf("unexpected downloads: %d trees, %d blobs", trees, blobs)
	}
}

func TestGitHubWorktreeIncompleteOrUnsafeResponse(t *testing.T) {
	for _, tc := range []struct{ name, code string }{
		{"truncated", "GITHUB_WORKTREE_INVALID"}, {"wrong tree", "GITHUB_VERIFICATION_PENDING"},
		{"path traversal", "GITHUB_WORKTREE_INVALID"}, {"link", "GITHUB_WORKTREE_INVALID"},
		{"submodule", "GITHUB_WORKTREE_INVALID"}, {"duplicate", "GITHUB_WORKTREE_INVALID"},
		{"wrong blob", "GITHUB_VERIFICATION_PENDING"}, {"large content", "REMOTE_CHECK_FAILED"},
		{"missing size", "GITHUB_VERIFICATION_PENDING"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newGitHub("", "")
			g.client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
				value, ok := evidenceObject(r, exampleFiles())
				if !ok {
					t.Fatalf("unexpected request %s", r.URL)
				}
				response := value.(map[string]any)
				if strings.Contains(r.URL.Path, "/git/blobs/") {
					if tc.name != "wrong blob" {
						t.Fatalf("unexpected blob read %s", r.URL)
					}
					data := exampleFiles()["notes/readme.txt"]
					response["content"] = bytes.Repeat([]byte("Z"), len(data))
				} else {
					entries := response["tree"].([]map[string]any)
					for _, item := range entries {
						if item["path"] != "notes/readme.txt" {
							continue
						}
						switch tc.name {
						case "truncated":
							response["truncated"] = true
						case "wrong tree":
							response["sha"] = testCommit
						case "path traversal":
							item["path"] = "../bad"
						case "link":
							item["mode"] = "120000"
						case "submodule":
							item["mode"] = "160000"
							item["type"] = "commit"
						case "duplicate":
							response["tree"] = append(entries, item)
						case "large content":
							item["size"] = (1 << 20) + 1
						case "missing size":
							delete(item, "size")
						}
					}
				}
				return treeResponse(t, response), nil
			})
			v := verification{Repository: githubRoot + "student/course", CommitSHA: testCommit, treeSHA: testTree}
			err := g.verifyWorktree(t.Context(), v, content.Record{Rule: json.RawMessage(committedFileRules)}, exampleDigest(t))
			var f failure
			if !errors.As(err, &f) || f.Code != tc.code {
				t.Fatalf("got %v, expected %s", err, tc.code)
			}
		})
	}
}

func TestGitHubWorktreeNeverExecutesDynamicRules(t *testing.T) {
	g := newGitHub("", "")
	g.client.Transport = githubFixture(t)
	v := verification{Repository: githubRoot + "student/course", CommitSHA: testCommit, treeSHA: testTree}
	rule := json.RawMessage(`{"cases":[{"caseId":"a","type":"http"},{"caseId":"b","type":"browser"},{"caseId":"c","type":"database"}]}`)
	if err := g.verifyWorktree(t.Context(), v, content.Record{Rule: rule}, exampleDigest(t)); err != nil {
		t.Fatal(err)
	}
	if err := g.verifyWorktree(t.Context(), v, content.Record{Rule: rule}, strings.Repeat("a", 64)); err == nil {
		t.Fatal("dynamic rules bypassed digest")
	}
}
