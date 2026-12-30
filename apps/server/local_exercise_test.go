package main

import (
	"net/http"
	"testing"
)

// An educational check can only grant credit for the local task that
// produced it. Neither checking nor revisiting a passed task creates work.
func TestLocalExerciseProgress(t *testing.T) {
	a, h := testApp(t)
	student, teacher := account(t, h, "starter"), adminAccount(t, h)
	a.github.client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		t.Fatalf("local practice contacted GitHub: %s", r.URL)
		return nil, nil
	})
	org := expect[organization](t, api(h, "POST", "/api/organizations", teacher.Token, map[string]string{"title": "入门班", "kind": "class"}), 201)
	path := "/api/organizations/" + org.ID
	expect[organization](t, api(h, "POST", "/api/organizations/join", student.Token, map[string]string{"inviteCode": org.InviteCode}), 200)
	assignment := expect[taskAssignment](t, api(h, "PUT", path+"/assignments/file-workspace", teacher.Token, nil), 200)
	roster := func(status string) {
		t.Helper()
		data := expect[struct{ Members []membership }](t, api(h, "GET", path+"?taskId=file-workspace", teacher.Token, nil), 200)
		for _, m := range data.Members {
			if m.UserID == student.User.ID {
				if m.WorkStatus != status || m.SubmissionID != "" || status == "completed" && m.WorkVersion != assignment.TaskVersion {
					t.Fatal(m)
				}
				return
			}
		}
		t.Fatal("student missing")
	}
	roster("not_started")
	totalXP := 0
	for i, id := range []string{"file-workspace", "archive-exercise", "html-profile", "css-layout", "js-form"} {
		task, err := a.courses.Snapshot(t.Context(), id, 0)
		if err != nil || task.Evaluation != "local" || !requiresCheck(task) {
			t.Fatalf("%s: %v %s", id, err, task.Evaluation)
		}
		url := checksURL + "/" + id
		fail := passingReport(t, a, id)
		fail.Results[0].Status = "assertion_failed"
		fail.WorktreeDigest = ""
		expect[any](t, api(h, "PUT", url, student.Token, fail), 204)
		if i == 0 {
			roster("in_progress")
		}
		good := passingReport(t, a, id)
		missing := *good
		missing.WorktreeDigest = ""
		expect[failure](t, api(h, "PUT", url, student.Token, missing), 409)
		assertRows(t, a.db, "SELECT count(*) FROM completions", i)
		for range 2 {
			expect[any](t, api(h, "PUT", url, student.Token, good), 204)
		}
		expect[any](t, api(h, "PUT", url, student.Token, fail), 204)
		work := sampleSubmission(id, "local-submission-"+id, "https://github.com/student/work", task.Directory)
		work.SelfTest = good
		expect[failure](t, api(h, "POST", "/api/submissions", student.Token, work), 400)
		totalXP += task.XP
		assertRows(t, a.db, "SELECT count(*) FROM completions", i+1)
	}
	roster("completed")
	// A successful check for the very same web page in the online challenge
	// must still wait for a verified submission.
	expect[any](t, api(h, "PUT", checksURL+"/web-publish", student.Token, passingReport(t, a, "web-publish")), 204)
	me := expect[struct {
		XP         int
		Completion []taskCompletion
		Practice   practiceStats
	}](t, api(h, "GET", "/api/me", student.Token, nil), 200)
	if me.XP != totalXP || len(me.Completion) != 5 || me.Practice.Today != 5 {
		t.Fatal(me)
	}
	assertRows(t, a.db, "SELECT count(*) FROM submissions", 0)
	assertRows(t, a.db, "SELECT count(*) FROM repositories", 0)
	assertRows(t, a.db, "SELECT count(*) FROM xp_ledger", 5)
}
