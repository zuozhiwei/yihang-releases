package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"allstack/internal/content"
	"allstack/internal/worktree"
)

func TestDeferredCheckMustMatchLatestRunAndPinnedFiles(t *testing.T) {
	a, h := testApp(t)
	student := account(t, h, "retry-check")
	input := sampleSubmission(publishOnlineFixture(t, a, "file-workspace"), "binding-retry-0001", "https://github.com/class/work", "file-workspace")
	pass := passingReport(t, a, input.TaskID)
	input.SelfTest = pass
	path := "/api/me/checks/" + input.TaskID
	sync := func(s *selfTest) { t.Helper(); expect[any](t, api(h, "PUT", path, student.Token, s), 204) }
	empty := *pass
	empty.WorktreeDigest = ""
	expect[failure](t, api(h, "PUT", path, student.Token, empty), 409)
	sync(pass)
	input.SelfTest = &empty
	expect[failure](t, api(h, "POST", "/api/submissions", student.Token, input), 409)
	input.SelfTest = pass
	correct := githubFixture(t)
	a.github.client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("recursive") == "1" {
			return nil, errors.New("offline")
		}
		return correct.RoundTrip(r)
	})
	saved := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, input), 202)
	if saved.Grade != nil || saved.Status != "verification_pending" {
		t.Fatal("unverified submission received a grade")
	}
	verify := "/api/submissions/" + saved.ID + "/verify"
	fail := passingReport(t, a, input.TaskID)
	fail.Results[0].Status = "assertion_failed"
	sync(fail)
	expect[failure](t, api(h, "POST", verify, student.Token, nil), 409)
	different := *pass
	different.WorktreeDigest = strings.Repeat("a", 64)
	sync(&different)
	expect[failure](t, api(h, "POST", verify, student.Token, nil), 409)
	sync(pass)
	altered := exampleFiles()
	altered["notes/readme.txt"] = []byte("我的学习笔记\n不是刚刚验收的内容。")
	a.github.client.Transport = githubFixtureFiles(t, altered)
	if f := expect[failure](t, api(h, "POST", verify, student.Token, nil), 422); f.Code != "WORKTREE_MISMATCH" {
		t.Fatal(f)
	}
	assertRows(t, a.db, "SELECT count(*) FROM completions", 0)
	assertRows(t, a.db, "SELECT count(*) FROM xp_ledger", 0)
	assertRows(t, a.db, "SELECT count(*) FROM repositories", 0)
	a.github.client.Transport = correct
	for range 2 {
		s := expect[submission](t, api(h, "POST", verify, student.Token, nil), 200)
		if s.Grade == nil || s.Grade.Total == nil || *s.Grade.Total != 100 || s.Status != "passed" {
			t.Fatalf("bad confirmed grade: %+v", s.Grade)
		}
	}
	assertRows(t, a.db, "SELECT count(*) FROM completions", 1)
	assertRows(t, a.db, "SELECT count(*) FROM xp_ledger", 1)
}

// Optional real GitHub check. The only traffic is anonymous reads against a
// fixed public example. No local user, file or repository URL is transmitted.
func TestPublicReferenceWorktree(t *testing.T) {
	if os.Getenv("ALLSTACK_SMOKE_GITHUB") != "1" {
		t.Skip("set ALLSTACK_SMOKE_GITHUB=1 for anonymous GitHub example")
	}
	g := newGitHub("", "")
	a := &app{github: g}
	task := content.Record{Evaluation: "auto", Rule: json.RawMessage(`{"cases":[{"caseId":"hello","type":"file","kind":"file","path":"README","firstLine":"Hello World!"}]}`)}
	ref, err := parseGitHub("https://github.com/octocat/Hello-World/commit/7fd1a60b01f91b314f59955a4e4d4e80d8edf11d", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, matches := range []bool{true, false} {
		body := "Hello World!\n"
		if !matches {
			body += "local modifications"
		}
		digest, err := worktree.DigestFiles(map[string][]byte{"README": []byte(body)})
		if err != nil {
			t.Fatal(err)
		}
		_, err = a.verifySubmission(t.Context(), ref, "", task, &selfTest{WorktreeDigest: digest})
		if matches {
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		var f failure
		if !errors.As(err, &f) || f.Code != "WORKTREE_MISMATCH" {
			t.Fatalf("unexpected result %v", err)
		}
	}
}
