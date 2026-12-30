package main

import (
	"slices"
	"testing"
	"time"

	"allstack/internal/content"
)

func TestMicroFlow(t *testing.T) {
	a, h := testApp(t)
	g := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	admin := adminAccount(t, h)
	const id = "workspace-folders"
	const path = "/api/micro/" + id
	expect[failure](t, api(h, "GET", "/api/admin/content/sync", g.Token, nil), 403)
	expect[failure](t, api(h, "GET", path, "", nil), 401)
	expect[failure](t, api(h, "GET", "/api/micro/file-workspace", g.Token, nil), 400)
	expect[failure](t, api(h, "POST", "/api/progress/"+id, g.Token, map[string]any{"taskVersion": 1, "completed": true}), 400)
	input := sampleSubmission(id, "no-submit-on-micro", "https://github.com/camp/web", id)
	expect[failure](t, api(h, "POST", "/api/submissions", g.Token, input), 400)
	task, err := a.courses.Snapshot(t.Context(), id, 0)
	if err != nil {
		t.Fatal(err)
	}
	read := func(token string) microState { return expect[microState](t, api(h, "GET", path, token, nil), 200) }
	answer := func(token string, i int, text string, status int) microResult {
		t.Helper()
		r := api(h, "POST", path+"/answer", token, map[string]any{"taskVersion": task.TaskVersion, "questionIndex": i, "answer": text})
		if status != 200 {
			expect[failure](t, r, status)
			return microResult{}
		}
		return expect[microResult](t, r, status)
	}
	answer(g.Token, 0, "不存在的选项", 400)
	answer(g.Token, -1, "x", 400)
	answer(g.Token, 3, "x", 400)
	answer(g.Token, 1, "assets", 409)
	expect[failure](t, api(h, "POST", path+"/answer", g.Token, map[string]any{"taskVersion": 1, "answer": "file-workspace"}), 400)
	q := task.Quiz
	wrong := q[0].Options[0]
	if q[0].Correct(wrong) {
		wrong = q[0].Options[1]
	}
	v := answer(g.Token, 0, wrong, 200)
	if v.Correct || v.Feedback != q[0].Hint || v.NextIndex != 0 || !slices.Equal(v.Practice.RetryTaskIDs, []string{id}) {
		t.Fatal(v)
	}
	v = answer(g.Token, 0, q[0].Answers[0], 200)
	if !v.Correct || v.Feedback != q[0].Explanation || v.NextIndex != 1 || len(v.Practice.RetryTaskIDs) > 0 || v.AwardedXP != 0 {
		t.Fatal(v)
	}
	student := expect[loginResult](t, api(h, "POST", "/api/auth/register", "", credentials{Username: "micro_student", Password: testPassword, GuestToken: g.Token}), 201)
	token := student.Token
	if s := read(token); s.NextIndex != 1 || s.Completed {
		t.Fatal(s)
	}
	org := expect[organization](t, api(h, "POST", "/api/organizations", admin.Token, map[string]string{"title": "练习班", "kind": "class"}), 201)
	orgPath := "/api/organizations/" + org.ID
	expect[organization](t, api(h, "POST", "/api/organizations/join", token, map[string]string{"inviteCode": org.InviteCode}), 200)
	expect[taskAssignment](t, api(h, "PUT", orgPath+"/assignments/"+id, admin.Token, nil), 200)
	checkRoster := func(status string) {
		data := expect[struct{ Members []membership }](t, api(h, "GET", orgPath+"?taskId="+id, admin.Token, nil), 200)
		for _, m := range data.Members {
			if m.UserID == student.User.ID {
				if m.WorkStatus != status || m.SubmissionID != "" || status == "completed" && m.WorkVersion != 1 {
					t.Fatal(m)
				}
				return
			}
		}
		t.Fatal("student missing")
	}
	checkRoster("in_progress")
	if answer(token, 1, "ASSETS", 200).Correct {
		t.Fatal("case insensitive")
	}
	answer(token, 1, " assets ", 200)
	v = answer(token, 2, q[2].Answers[0], 200)
	if !v.Completed || !v.FirstCompletion || v.AwardedXP != 5 || v.Practice.Streak != 1 || v.Practice.Today != 1 {
		t.Fatal(v)
	}
	checkRoster("completed")
	answer(token, 1, "x", 200)
	if s := read(token); !s.Completed || s.RetryIndex == nil || *s.RetryIndex != 1 {
		t.Fatal(s)
	}
	v = answer(token, 1, "assets", 200)
	if !v.Completed || v.AwardedXP != 0 || v.FirstCompletion || len(v.Practice.RetryTaskIDs) > 0 || read(token).RetryIndex != nil {
		t.Fatal(v)
	}
	task.Quiz[1].Answers = []string{"pictures"}
	if err := a.courses.SaveDraft(t.Context(), "tasks", task); err != nil {
		t.Fatal(err)
	}
	if _, err := a.courses.Publish(t.Context()); err != nil {
		t.Fatal(err)
	}
	answer(token, 0, q[0].Answers[0], 409)
	if s := read(token); s.Completed || s.TaskVersion != 2 || s.NextIndex != 0 {
		t.Fatal(s)
	}
	task.TaskVersion = 2
	for i, item := range task.Quiz {
		v = answer(token, i, item.Answers[0], 200)
	}
	if !v.Completed || v.FirstCompletion || v.AwardedXP != 0 || v.Practice.Today != 1 {
		t.Fatal(v)
	}
	if me := expect[user](t, api(h, "GET", "/api/me", token, nil), 200); me.XP != 5 {
		t.Fatal(me)
	}
}

func TestPracticeDates(t *testing.T) {
	a, h := testApp(t)
	s := account(t, h, "daily_user")
	add := func(id string, v int, stamp string) {
		if _, err := a.db.Exec("INSERT INTO completions VALUES(?,?,?,?)", s.User.ID, id, v, stamp); err != nil {
			t.Fatal(err)
		}
	}
	add("workspace-folders", 1, "2026-12-15T15:59:59Z")
	add("first-note", 1, "2026-12-15T16:00:00Z")
	add("first-note", 2, "2026-12-16T16:00:01Z")
	add("fix-extension", 1, "2026-12-15T16:00:01Z")
	batch, err := a.courses.Sync(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range batch.Upserts["projects"] {
		add(item.ID, 1, "2026-12-16T16:00:00Z")
	}
	for _, tc := range []struct{ day, count, streak int }{{16, 2, 2}, {17, 0, 2}, {18, 0, 0}} {
		stats, err := practice(t.Context(), a.db, s.User.ID, time.Date(2026, 12, tc.day, 3, 0, 0, 0, time.UTC))
		if err != nil || stats.Today != tc.count || stats.Streak != tc.streak {
			t.Fatal(tc, stats, err)
		}
	}
}

func TestMicroAnswersPrivate(t *testing.T) {
	_, h := testApp(t)
	owner := adminAccount(t, h)
	privateCount := 0
	for _, teacher := range []bool{true, false} {
		path := "/api/content/sync"
		if teacher {
			path = "/api/admin/content/sync"
		}
		b := expect[content.Batch](t, api(h, "GET", path, owner.Token, nil), 200)
		count := 0
		for _, task := range b.Upserts["tasks"] {
			for _, q := range task.Quiz {
				count++
				if (len(q.Answers) > 0) != teacher || (q.Hint != "") != teacher || (q.Explanation != "") != teacher {
					t.Fatal("unexpected visibility", task.ID)
				}
			}
		}
		if teacher {
			privateCount = count
		}
		if count == 0 || count != privateCount {
			t.Fatalf("got %d questions for teacher=%v, teacher catalog has %d", count, teacher, privateCount)
		}
	}
}
