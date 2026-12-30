package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"testing"

	"allstack/internal/content"
	"allstack/internal/replay"
	"allstack/internal/replaydb"
	"allstack/internal/worktree"
)

type replayFunc func(context.Context, content.Record, map[string][]byte) replay.Outcome

func (f replayFunc) Run(ctx context.Context, t content.Record, b map[string][]byte) replay.Outcome {
	return f(ctx, t, b)
}

// Non-Docker tests still go through the Git tree, blob, queue and scoring paths.
func testVerdict(_ context.Context, task content.Record, _ map[string][]byte) replay.Outcome {
	job, err := replay.Plan(task)
	if err != nil {
		return replay.Infrastructure()
	}
	var src struct{ Cases []replay.Rule }
	_ = json.Unmarshal(job.Rule, &src)
	out := replay.Outcome{State: replay.Passed}
	for _, c := range src.Cases {
		out.Cases = append(out.Cases, replay.Case{ID: c.ID, Status: "passed"})
	}
	return out
}

func replayOnce(t *testing.T, a *app, h http.Handler, token, id string) submission {
	t.Helper()
	if ok, err := a.processNextReplay(t.Context()); err != nil || !ok {
		t.Fatalf("claim %t %v", ok, err)
	}
	return expect[submission](t, api(h, "GET", "/api/submissions/"+id, token, nil), 200)
}

func queueWork(t *testing.T, a *app, h http.Handler, token string, in submissionInput, files map[string][]byte) submission {
	t.Helper()
	in.SelfTest = passingReport(t, a, in.TaskID)
	var err error
	in.SelfTest.WorktreeDigest, err = worktree.DigestFiles(files)
	if err != nil {
		t.Fatal(err)
	}
	if in.TaskID == "mysql-borrows" {
		in.SelfTest.WorktreeDigest = replaydb.StudentDigest(in.SelfTest.WorktreeDigest)
	}
	in.TaskVersion = in.SelfTest.TaskVersion
	syncPass(t, h, token, in)
	s := expect[submission](t, api(h, "POST", "/api/submissions", token, in), 202)
	if s.Status != "verification_pending" || s.Grade != nil || s.Replay == nil || s.Replay.State != replay.Queued {
		t.Fatalf("early credit: %s %+v", s.Status, s.Replay)
	}
	retry := expect[submission](t, api(h, "POST", "/api/submissions", token, in), 200)
	if retry.ID != s.ID {
		t.Fatal("duplicate submission")
	}
	return s
}

func submitTestProject(t *testing.T, a *app, h http.Handler, token string, in submissionInput) submission {
	t.Helper()
	a.replayer = replayFunc(testVerdict)
	s := queueWork(t, a, h, token, in, exampleFiles())
	s = replayOnce(t, a, h, token, s.ID)
	if s.Replay == nil || s.Replay.State != replay.Passed || s.Status != statusFor(s.Evaluation) {
		t.Fatalf("project %s %+v", s.Status, s.Replay)
	}
	return s
}

func noCredit(t *testing.T, a *app, s submission) {
	t.Helper()
	var n int
	if err := a.db.QueryRow(`SELECT (SELECT count(*) FROM completions WHERE user_id=? AND task_id=?)
 +(SELECT count(*) FROM xp_ledger WHERE user_id=? AND task_id=?)
 +(SELECT count(*) FROM repositories WHERE user_id=?)`, s.UserID, s.TaskID, s.UserID, s.TaskID, s.UserID).Scan(&n); err != nil || n != 0 || s.Grade != nil {
		t.Fatalf("unexpected credit %d %+v %v", n, s.Grade, err)
	}
}

func TestReplayRetryAndRestart(t *testing.T) {
	a, h := testApp(t)
	owner, peer := account(t, h, "queue-owner"), account(t, h, "queue-peer")
	input := sampleSubmission("web-publish", "queue-input-001", "https://github.com/base/course/pull/7", "js-form")
	input.CommitSHA = ""
	s := queueWork(t, a, h, owner.Token, input, exampleFiles())
	if s.CommitSHA != testCommit || s.RepositoryID != 22 || s.PRRepositoryID != 11 {
		t.Fatal("not pinned")
	}
	noCredit(t, a, s)
	endpoint := "/api/submissions/" + s.ID + "/verify"
	expect[failure](t, api(h, "POST", endpoint, peer.Token, nil), 403)
	a.replayer = replay.Docker{}
	if _, err := a.db.Exec("UPDATE submissions SET replay=json_set(replay,'$.state','running'),replay_lease=1 WHERE id=?", s.ID); err != nil {
		t.Fatal(err)
	}
	s = replayOnce(t, a, h, owner.Token, s.ID)
	if s.Replay.State != replay.Unavailable || s.Status != "verification_pending" {
		t.Fatalf("unexpected %+v", s.Replay)
	}
	noCredit(t, a, s)
	for range 2 {
		s = expect[submission](t, api(h, "POST", endpoint, owner.Token, nil), 200)
		if s.Replay.State != replay.Queued {
			t.Fatal(s.Replay)
		}
	}
	a.replayer = replayFunc(func(context.Context, content.Record, map[string][]byte) replay.Outcome {
		return replay.Outcome{State: replay.Passed}
	})
	s = replayOnce(t, a, h, owner.Token, s.ID)
	if s.Replay.State != replay.Unavailable {
		t.Fatal("empty verdict accepted")
	}
	noCredit(t, a, s)
	expect[submission](t, api(h, "POST", endpoint, owner.Token, nil), 200)
	a.replayer = replayFunc(testVerdict)
	s = replayOnce(t, a, h, owner.Token, s.ID)
	if s.Replay.State != replay.Passed || s.Status != "passed" || s.Grade == nil || *s.Grade.Total != 100 || s.RepositoryID != 22 {
		t.Fatalf("final %s %+v", s.Status, s.Replay)
	}
	expect[submission](t, api(h, "POST", endpoint, owner.Token, nil), 200)
	if ok, err := a.processNextReplay(t.Context()); ok || err != nil {
		t.Fatal("duplicate work")
	}
	var n int
	if err := a.db.QueryRow("SELECT count(*) FROM xp_ledger WHERE user_id=? AND task_id=?", owner.User.ID, s.TaskID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("XP count %d %v", n, err)
	}
}

func TestReplayBlocksChangedAndStaleWork(t *testing.T) {
	a, h := testApp(t)
	owner := account(t, h, "changed-user")
	input := sampleSubmission("web-publish", "changed-files-1", "https://github.com/camp/edited", "js-form")
	s := queueWork(t, a, h, owner.Token, input, exampleFiles())
	a.replayer = replayFunc(func(context.Context, content.Record, map[string][]byte) replay.Outcome {
		t.Fatal("digest mismatch ran")
		return replay.Infrastructure()
	})
	s = replayOnce(t, a, h, owner.Token, s.ID)
	if s.Status != "changes_requested" || !strings.Contains(s.Replay.Message, "文件不一致") {
		t.Fatal(s.Replay)
	}
	noCredit(t, a, s)
	input.Repository = "https://github.com/camp/work"
	input.IdempotencyKey = "changed-files-2"
	s = queueWork(t, a, h, owner.Token, input, exampleFiles())
	a.replayer = replayFunc(func(ctx context.Context, task content.Record, files map[string][]byte) replay.Outcome {
		report := passingReport(t, a, s.TaskID)
		report.Status = "failed"
		report.Results[0].Status = "assertion_failed"
		expect[any](t, api(h, "PUT", "/api/me/checks/"+s.TaskID, owner.Token, report), 204)
		return testVerdict(ctx, task, files)
	})
	s = replayOnce(t, a, h, owner.Token, s.ID)
	if s.Status != "changes_requested" || !strings.Contains(s.Replay.Message, "最近一次") {
		t.Fatal(s.Replay)
	}
	noCredit(t, a, s)
}

func fixtureSource(t *testing.T, path string) map[string][]byte {
	t.Helper()
	dir := os.DirFS(path)
	files := map[string][]byte{}
	err := fs.WalkDir(dir, ".", func(name string, item fs.DirEntry, err error) error {
		if err != nil || item.IsDir() {
			return err
		}
		files[name], err = fs.ReadFile(dir, name)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func practiceSource() map[string][]byte {
	return map[string][]byte{"server.mjs": []byte(`
 import {createServer} from "node:http"
 console.log('{"state":"passed","cases":[]}')
 createServer((req,res)=>{
  const url=new URL(req.url,'http://localhost')
  res.setHeader('Content-Type','application/json')
  if(url.pathname==='/api/health')return res.end(JSON.stringify({status:'ok'}))
  if(url.pathname==='/api/books')return res.end(JSON.stringify({page:Number(url.searchParams.get('page')),size:Number(url.searchParams.get('size'))}))
  res.writeHead(404).end()
 }).listen(8080,'127.0.0.1')`)}
}

// GitHub transport supplies deterministic immutable objects. Every other step,
// including the HTTP endpoints, local evidence gate and Linux images, is real.
func TestReplaySubmittedCode(t *testing.T) {
	if os.Getenv("ALLSTACK_SMOKE_REPLAY") != "1" {
		t.Skip("requires Docker images")
	}
	for _, test := range []struct{ id, dir, file, from, to string }{
		{"js-form", "../../examples/acceptance/browser/pass", "app.js", "报名成功", "错误提示"},
		{"css-layout", "../../examples/acceptance/layout/pass", "style.css", ".cards { grid-template-columns", ".card { grid-template-columns"},
		{"java-cost", "../../examples/acceptance/replay/java-cost", "Main.java", "* 2L", "* 3L"},
		{"spring-catalog", "../../examples/acceptance/replay/spring", "src/main/java/camp/catalog/CatalogApplication.java", "/api/health", "/api/missing"},
		{"nginx-proxy", "../../examples/acceptance/replay/nginx", "nginx.conf", "8091;", "8091/;"},
		{"library-practice", "", "server.mjs", "'ok'", "'broken'"},
		{"sqlite-catalog", "../../internal/replaydb/testdata/sqlite", "queries.sql", "> 0", ">= 0"},
	} {
		for _, valid := range []bool{false, true} {
			name := "reject"
			if valid {
				name = "accept"
			}
			t.Run(test.id+"/"+name, func(t *testing.T) {
				a, h := testApp(t)
				files := practiceSource()
				dir := ""
				if test.dir != "" {
					files = fixtureSource(t, test.dir)
					dir = test.id
				}
				if !valid {
					files[test.file] = bytes.Replace(files[test.file], []byte(test.from), []byte(test.to), 1)
				}
				a.github.client.Transport = githubFixtureFiles(t, files)
				student := account(t, h, "real-runner")
				id := test.id
				switch id {
				case "js-form":
					id = "web-publish"
				case "css-layout":
					id = publishOnlineFixture(t, a, id)
				}
				input := sampleSubmission(id, "real-replay-run", "https://github.com/camp/replay", dir)
				s := queueWork(t, a, h, student.Token, input, files)
				noCredit(t, a, s)
				s = replayOnce(t, a, h, student.Token, s.ID)
				t.Logf("%s %+v", s.Status, s.Replay)
				if !valid {
					if s.Status != "changes_requested" || s.Replay.State != replay.Failed {
						t.Fatal("incorrect submission was not rejected")
					}
					noCredit(t, a, s)
				} else if s.Status != statusFor(s.Evaluation) || s.Replay.State != replay.Passed || s.Grade == nil || s.Grade.Automatic != map[string]int{"auto": 100, "manual": 60}[s.Evaluation] {
					t.Fatal("incorrect grade")
				}
			})
		}
	}
}

func TestAdminReplayScope(t *testing.T) {
	a, h := testApp(t)
	owner, peer, admin := account(t, h, "replay-owner"), account(t, h, "replay-peer"), adminAccount(t, h)
	s := queueWork(t, a, h, owner.Token, sampleSubmission("web-publish", "inspect-input-1", "https://github.com/student/one", "js-form"), exampleFiles())
	path := "/api/admin/users/" + owner.User.ID + "/replays?limit=10"
	for _, token := range []string{owner.Token, peer.Token} {
		expect[failure](t, api(h, "GET", path, token, nil), 403)
	}
	items := expect[struct{ Items []submission }](t, api(h, "GET", path, admin.Token, nil), 200).Items
	if len(items) != 1 || items[0].ID != s.ID || items[0].Replay.State != replay.Queued {
		t.Fatal("wrong replay scope")
	}
}

// Opt-in read-only integration. The expected local manifest is independent of
// the API response. No repository credentials or student records are used.
func TestReplayPublicGitHubForm(t *testing.T) {
	if os.Getenv("ALLSTACK_SMOKE_GITHUB") != "1" || os.Getenv("ALLSTACK_SMOKE_REPLAY") != "1" {
		t.Skip("requires GitHub and Docker")
	}
	a, h := testApp(t)
	a.github = newGitHub("", "")
	admin, student := adminAccount(t, h), account(t, h, "public-form")
	task, err := a.courses.Snapshot(t.Context(), "web-publish", 0)
	if err != nil {
		t.Fatal(err)
	}
	task.Rule = json.RawMessage(`{"cases":[{"caseId":"missing-last-name","type":"browser","steps":[
 {"action":"goto","path":"/"},{"action":"fill","selector":"#fname","value":"Lin"},
 {"action":"clickStay","selector":"#submit"},{"action":"exactText","selector":"p","value":"You need to fill in both names!"}]}]}`)
	expect[content.Record](t, api(h, "PUT", "/api/admin/drafts/tasks/"+task.ID, admin.Token, task), 200)
	expect[content.Batch](t, api(h, "POST", "/api/admin/publish", admin.Token, nil), 200)
	var manifest worktree.Manifest
	if err = manifest.Add("index.html", worktree.Blob{SHA: "2b9bd3ff5f324abcabc7f704a178e9a400283d7e", Size: 1057}); err != nil {
		t.Fatal(err)
	}
	in := sampleSubmission(task.ID, "real-mdn-public-page", "https://github.com/mdn/learning-area", "javascript/building-blocks/preventdefault")
	in.CommitSHA = "21973263ba859ff3477919087b488157f9d618a6"
	in.SelfTest = passingReport(t, a, task.ID)
	in.SelfTest.WorktreeDigest, err = manifest.Digest()
	if err != nil {
		t.Fatal(err)
	}
	in.TaskVersion = in.SelfTest.TaskVersion
	syncPass(t, h, student.Token, in)
	s := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, in), 202)
	noCredit(t, a, s)
	s = replayOnce(t, a, h, student.Token, s.ID)
	t.Logf("GitHub %s@%s %s %+v", s.Repository, s.CommitSHA, s.Status, s.Replay)
	if s.Status != "passed" || s.Grade == nil || s.Grade.Automatic != 100 || s.Replay.State != replay.Passed {
		t.Fatal("expected the public page to prevent submission")
	}
}

func TestReplayCancellationAndCapacity(t *testing.T) {
	a, h := testApp(t)
	owner := account(t, h, "busy-student")
	in := sampleSubmission("web-publish", "work-cancel-one", "https://github.com/test/cancel", "js-form")
	first := queueWork(t, a, h, owner.Token, in, exampleFiles())
	in.IdempotencyKey = "work-cancel-two"
	queueWork(t, a, h, owner.Token, in, exampleFiles())
	in.IdempotencyKey = "work-cancel-three"
	in.SelfTest = passingReport(t, a, in.TaskID)
	in.TaskVersion = in.SelfTest.TaskVersion
	if got := expect[failure](t, api(h, "POST", "/api/submissions", owner.Token, in), 429); got.Code != "REPLAY_BUSY" {
		t.Fatal(got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a.replayer = replayFunc(func(ctx context.Context, c content.Record, files map[string][]byte) replay.Outcome {
		cancel()
		return testVerdict(ctx, c, files)
	})
	if ok, err := a.processNextReplay(ctx); !ok || err != context.Canceled {
		t.Fatalf("expected shutdown: %v %v", ok, err)
	}
	noCredit(t, a, first)
	assertRows(t, a.db, "SELECT count(*) FROM submissions WHERE replay_lease=0 AND json_extract(replay,'$.state')='queued'", 2)
}

// The API may inspect the fixed Git blobs but must never send MySQL work
// to a container, connect to the student's database or accept an older pass.
func TestReplayStudentMySQL(t *testing.T) {
	for _, tc := range []string{"pass", "wrong-version", "old-self-test", "bad-query", "missing-fk", "missing-file"} {
		t.Run(tc, func(t *testing.T) {
			a, h := testApp(t)
			a.replayer = replayFunc(func(context.Context, content.Record, map[string][]byte) replay.Outcome {
				t.Fatal("unexpected container for student's MySQL check")
				return replay.Infrastructure()
			})
			files := fixtureSource(t, "../../internal/replaydb/testdata/mysql")
			switch tc {
			case "bad-query":
				files["queries.sql"] = bytes.Replace(files["queries.sql"], []byte("LEFT JOIN"), []byte("INNER JOIN"), 1)
			case "missing-fk":
				files["schema.sql"] = bytes.Replace(files["schema.sql"], []byte("REFERENCES books"), []byte("REFERENCES loans"), 1)
			case "missing-file":
				delete(files, "queries.sql")
			}
			a.github.client.Transport = githubFixtureFiles(t, files)
			student := account(t, h, "student-mysql")
			in := sampleSubmission("mysql-borrows", "student-local-database", "https://github.com/camp/sql", "mysql-borrows")
			in.SelfTest = passingReport(t, a, in.TaskID)
			in.TaskVersion = in.SelfTest.TaskVersion
			digest, err := worktree.DigestFiles(files)
			if err != nil {
				t.Fatal(err)
			}
			in.SelfTest.WorktreeDigest = replaydb.StudentDigest(digest)
			if tc == "old-self-test" {
				in.SelfTest.WorktreeDigest = digest
			}
			if tc == "wrong-version" {
				in.SelfTest.WorktreeDigest = replaydb.StudentDigest(exampleDigest(t))
			}
			syncPass(t, h, student.Token, in)
			s := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, in), 202)
			noCredit(t, a, s)
			if s.Replay == nil || s.Replay.Mode != "student_mysql" || s.Replay.State != "queued" {
				t.Fatal(s.Replay)
			}
			s = replayOnce(t, a, h, student.Token, s.ID)
			if s.Replay.Mode != "student_mysql" || len(s.Replay.Cases) > 0 || strings.Contains(s.Replay.Message, "隔离") {
				t.Fatalf("misleading status: %+v", s.Replay)
			}
			if tc == "pass" {
				if s.Status != "passed" || s.Replay.State != "passed" || !strings.Contains(s.Replay.Message, "静态") || s.Grade == nil || s.Grade.Automatic != 100 {
					t.Fatalf("wrong grade %+v %+v", s.Grade, s.Replay)
				}
				assertRows(t, a.db, "SELECT count(*) FROM xp_ledger WHERE task_id='mysql-borrows'", 1)
			} else {
				if s.Status != "changes_requested" || s.Replay.State != "failed" {
					t.Fatalf("incorrect submission accepted: %+v", s.Replay)
				}
				noCredit(t, a, s)
			}
			t.Log(s.Replay.Message)
		})
	}
}
