package main

import (
	"database/sql"
	"net/http"
	"testing"
)

func bindMentor(t *testing.T, h http.Handler, learner, mentor loginResult) {
	t.Helper()
	expect[mentorRelation](t, api(h, "POST", "/api/mentors", learner.Token, map[string]string{"userId": mentor.User.ID}), 201)
	expect[any](t, api(h, "PATCH", "/api/mentors/"+learner.User.ID, mentor.Token, map[string]string{"status": "confirmed"}), 200)
}

func mentorXPAdjustment(t *testing.T, h http.Handler, admin, who loginResult, xp int, key string) {
	t.Helper()
	expect[any](t, api(h, "POST", "/api/admin/users/"+who.User.ID+"/xp", admin.Token, map[string]any{
		"amount": xp, "reason": "出师测试", "idempotencyKey": "test-adjust-" + key}), 204)
}

func TestMentorGraduationAndReview(t *testing.T) {
	a, h := testApp(t)
	admin := adminAccount(t, h)
	student, master, other, low := account(t, h, "apprentice"), account(t, h, "master"), account(t, h, "other-master"), account(t, h, "starter")
	publishReviewFixture(t, a, manualCostTask)
	passMentorTask(t, a, master, manualCostTask) // 25 XP
	addMentorTestXP(t, a, student.User.ID, 10)
	addMentorTestXP(t, a, other.User.ID, 150)
	bindMentor(t, h, student, master)
	bindMentor(t, h, student, other)
	bindMentor(t, h, low, student)
	history := func(who loginResult) []graduation {
		t.Helper()
		return expect[struct{ Items []graduation }](t, api(h, "GET", "/api/mentors/graduations", who.Token, nil), 200).Items
	}
	current := func() []mentorRelation {
		return expect[struct{ Items []mentorRelation }](t, api(h, "GET", "/api/mentors?active=1", student.Token, nil), 200).Items
	}
	mentorXPAdjustment(t, h, admin, student, 20, "ahead")
	if len(history(student)) != 0 || len(current()) != 3 {
		t.Fatal("more XP alone must not graduate a learner")
	}
	input := sampleSubmission(manualCostTask, "graduation-on-score", "https://github.com/learner/course", manualCostTask)
	s := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, input), 201)
	if s.ReviewSource != "mentor" || s.NeedsReviewer {
		t.Fatalf("missing mentor route: %+v", s)
	}
	path := "/api/submissions/" + s.ID
	grade := map[string]any{"decision": "passed", "feedback": "完整通过", "scores": fullReviewScores()}
	expect[failure](t, api(h, "POST", path+"/review", other.Token, grade), 403)
	expect[failure](t, api(h, "GET", path, other.Token, nil), 403)
	expect[failure](t, api(h, "GET", path+"/comments", other.Token, nil), 403)
	for range 2 {
		expect[ordinaryReview](t, api(h, "POST", path+"/review", master.Token, grade), 200)
	}
	for _, person := range []loginResult{master, student} {
		history := history(person)
		if len(history) != 1 || history[0].StudentID != student.User.ID || history[0].MentorID != master.User.ID || history[0].StudentXP != 55 || history[0].MentorXP != 25 || history[0].GraduatedAt == "" {
			t.Fatalf("wrong history %+v", history)
		}
		var n int
		if err := a.db.QueryRow("SELECT count(*) FROM notifications WHERE user_id=? AND kind='mentor_graduated'", person.User.ID).Scan(&n); err != nil || n != 1 {
			t.Fatal(err, n)
		}
		detail := expect[submission](t, api(h, "GET", path, person.Token, nil), 200)
		if detail.Review == nil || detail.Review.Feedback != "完整通过" {
			t.Fatal("lost historical review")
		}
	}
	if len(current()) != 2 || len(history(other)) != 0 || len(history(low)) != 0 {
		t.Fatal("graduation affected another relationship")
	}
	expect[failure](t, api(h, "GET", "/api/growth/"+student.User.ID, master.Token, nil), 403)
	expect[growthProfile](t, api(h, "GET", "/api/growth/"+student.User.ID, other.Token, nil), 200)
	// Another round between the same pair must not replace the first record.
	mentorXPAdjustment(t, h, admin, master, 40, "again")
	bindMentor(t, h, student, master)
	mentorXPAdjustment(t, h, admin, student, 10, "equal")
	mentorXPAdjustment(t, h, admin, student, 10, "equal")
	if len(history(student)) != 2 || len(current()) != 2 {
		t.Fatal("XP equality or idempotence failed")
	}
}

func TestReviewPriorityAndRevocation(t *testing.T) {
	a, h := testApp(t)
	admin := adminAccount(t, h)
	learner, mentor, peer, expert := account(t, h, "reader"), account(t, h, "advisor"), account(t, h, "helper"), account(t, h, "designated")
	publishReviewFixture(t, a, manualCostTask)
	addMentorTestXP(t, a, mentor.User.ID, 50)
	bindMentor(t, h, learner, mentor)
	input := sampleSubmission(manualCostTask, "priority-review1", "https://github.com/learner/course", manualCostTask)
	s := expect[submission](t, api(h, "POST", "/api/submissions", learner.Token, input), 201)
	path := "/api/submissions/" + s.ID
	if !s.NeedsReviewer || s.ReviewSource != "" {
		t.Fatal("unqualified mentor falsely removed missing-reviewer warning")
	}
	taskList := func() reviewTask {
		t.Helper()
		list := expect[struct{ Items []reviewTask }](t, api(h, "GET", "/api/admin/review-tasks", admin.Token, nil), 200)
		for _, v := range list.Items {
			if v.ID == manualCostTask {
				return v
			}
		}
		t.Fatal("task missing")
		return reviewTask{}
	}
	if taskList().Waiting != 1 {
		t.Fatal("unassigned work invisible to platform")
	}
	grant := func(actor, who loginResult, ids []string, code int) {
		t.Helper()
		expect[any](t, api(h, "PUT", "/api/admin/users/"+who.User.ID+"/review-tasks", actor.Token, map[string]any{"taskIds": ids}), code)
	}
	check := func(reviewer loginResult, source string) {
		t.Helper()
		detail := expect[submission](t, api(h, "GET", path, learner.Token, nil), 200)
		if detail.ReviewSource != source || detail.NeedsReviewer != (source == "") {
			t.Fatalf("wrong source %s want %s", detail.ReviewSource, source)
		}
		for _, person := range []loginResult{mentor, expert, peer, learner} {
			list := expect[struct{ Items []submission }](t, api(h, "GET", "/api/reviews", person.Token, nil), 200)
			n := 0
			notices := expect[struct{ Items []notification }](t, api(h, "GET", "/api/notifications", person.Token, nil), 200)
			for _, item := range notices.Items {
				if item.Kind == "review_requested" && item.SubmissionID == s.ID {
					n++
				}
			}
			if person.User.ID == reviewer.User.ID {
				if n != 1 || len(list.Items) != 1 || list.Items[0].ReviewSource != source {
					t.Fatalf("missing or duplicate request %s %d %+v", person.User.Username, n, list)
				}
				expect[submission](t, api(h, "GET", path, person.Token, nil), 200)
			} else {
				if n != 0 || len(list.Items) != 0 {
					t.Fatalf("wrong recipient %s", person.User.Username)
				}
				if person.User.ID != learner.User.ID {
					expect[failure](t, api(h, "GET", path, person.Token, nil), 403)
				}
			}
		}
	}
	grant(learner, expert, []string{manualCostTask}, 403)
	grant(admin, expert, []string{"unknown"}, 400)
	grant(admin, learner, []string{manualCostTask}, 204)
	check(loginResult{}, "")
	grant(admin, expert, []string{manualCostTask}, 204)
	grant(admin, expert, []string{manualCostTask}, 204)
	check(expert, "course")
	if taskList().Waiting != 0 {
		t.Fatal("waiting count not updated")
	}
	grant(admin, expert, []string{}, 204)
	check(loginResult{}, "")
	grant(admin, expert, []string{manualCostTask}, 204)
	passMentorTask(t, a, peer, manualCostTask)
	check(peer, "peer")
	grade := map[string]any{"decision": "passed", "feedback": "通过", "scores": fullReviewScores()}
	expect[failure](t, api(h, "POST", path+"/review", expert.Token, grade), 403)
	mentorXPAdjustment(t, h, admin, learner, 25, "tie-peer")
	check(expert, "course")
	mentorXPAdjustment(t, h, admin, peer, 1, "peer-back")
	check(peer, "peer")
	passMentorTask(t, a, mentor, manualCostTask)
	check(mentor, "mentor")
	expect[failure](t, api(h, "POST", path+"/review", peer.Token, grade), 403)
	expect[failure](t, api(h, "POST", path+"/review", learner.Token, grade), 403)
	// Only the correct version counts. Pending work must be reconciled even
	// if the active assignment table was empty at upgrade.
	if err := mutation(t.Context(), a.db, func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM manual_review_assignments"); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE completions SET task_version=task_version+1 WHERE user_id=?", mentor.User.ID); err != nil {
			return err
		}
		return refreshMentoring(t.Context(), tx, "")
	}); err != nil {
		t.Fatal(err)
	}
	check(peer, "peer")
	expect[ordinaryReview](t, api(h, "POST", path+"/review", peer.Token, grade), 200)
	expect[failure](t, api(h, "GET", path, mentor.Token, nil), 403)
}
