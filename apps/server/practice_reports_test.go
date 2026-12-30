package main

import (
	"strings"
	"testing"

	"allstack/internal/acceptance"
	"allstack/internal/worktree"
)

func TestHybridReportsRequireMatchingSubmission(t *testing.T) {
	for _, tc := range []struct {
		id, report, valid, before, after string
		source                           map[string][]byte
	}{
		{"linux-project", "linux-check.json", `{"version":"v1","mode":"0o644","logBytes":[32,96],"health":[{"listening":true,"code":200,"status":"ok"},{"listening":false,"code":0,"status":"stopped"},{"listening":true,"code":200,"status":"ok"}]}`, "32,96", "32,32", map[string][]byte{"deployment.md": []byte("pwd\nls -l\nss -ltn\ncurl -i http://127.0.0.1:8091/api/health\ntail -n 20 ~/apprentice/logs/app.log")}},
		{"library-integration", "loan-check.json", `{"bookId":2,"ids":[23,23,23],"stocks":[1,0,0,0,1,1,1],"denied":404,"conflict":409,"afterRestart":"returned"}`, "23,23,23", "23,24,23", map[string][]byte{
			"frontend/package.json": []byte("{}"), "frontend/src/App.vue": []byte("<template>借书</template>"),
			"backend/pom.xml": []byte("<project/>"), "backend/src/main/java/Main.java": []byte("class Main{}"),
			"db/01-schema.sql": []byte("CREATE TABLE books(id int);"), "db/02-seed.sql": []byte("INSERT INTO books VALUES (1);"), "README.md": []byte("练习环境和测试记录")}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			a, h := testApp(t)
			learner := account(t, h, "report-user")
			task, err := a.courses.Snapshot(t.Context(), tc.id, 0)
			if err != nil || task.Evaluation != "manual" || !requiresCheck(task) {
				t.Fatalf("hybrid required: %v", err)
			}
			work := sampleSubmission(tc.id, "report-attempt-01", "https://github.com/learner/course", tc.id)
			expect[failure](t, api(h, "POST", "/api/submissions", learner.Token, work), 400)
			for i, s := range []string{strings.Replace(tc.valid, tc.before, tc.after, 1), `{"passed":true}`, tc.valid + `{}`, tc.valid} {
				files := tc.source
				files[tc.report] = []byte(s)
				dir := writeFixtureDirectory(t, tc.id, files)
				local := acceptance.Validate(t.Context(), task.Rule, acceptance.Input{ProjectDir: dir}, acceptance.Config{})
				want := acceptance.AssertionFailed
				if i == 3 {
					want = acceptance.Passed
				}
				if len(local) == 0 || local[0].Status != want {
					t.Fatalf("local %d: %+v", i, local)
				}
				for _, item := range local[1:] {
					if item.Status != acceptance.Passed {
						t.Fatalf("fixture: %+v", item)
					}
				}
				// Even a manufactured all-green report bound to the invalid files does
				// not skip the server's own check of the recorded observations.
				a.github.client.Transport = githubFixtureFiles(t, files)
				work.SelfTest = passingReport(t, a, tc.id)
				work.SelfTest.WorktreeDigest, err = worktree.DigestFiles(files)
				if err != nil {
					t.Fatal(err)
				}
				work.TaskVersion = work.SelfTest.TaskVersion
				work.IdempotencyKey = "report-attempt-0" + string(rune('1'+i))
				syncPass(t, h, learner.Token, work)
				got := api(h, "POST", "/api/submissions", learner.Token, work)
				if want != acceptance.Passed {
					if f := expect[failure](t, got, 422); f.Code != "REMOTE_CHECK_FAILED" {
						t.Fatal(f)
					}
					continue
				}
				sub := expect[submission](t, got, 201)
				if sub.Status != "pending_review" || sub.Grade == nil || sub.Grade.Automatic != 60 || sub.Grade.Total != nil {
					t.Fatalf("unexpected review: %+v", sub)
				}
				var awards int
				if err := a.db.QueryRow("SELECT COUNT(*) FROM xp_ledger WHERE user_id=? AND task_id=?", learner.User.ID, tc.id).Scan(&awards); err != nil || awards != 0 {
					t.Fatalf("premature XP: %d %v", awards, err)
				}
			}
		})
	}
}
