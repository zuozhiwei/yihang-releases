package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"allstack/internal/content"
)

func TestAssignmentAndMentorHandoff(t *testing.T) {
	a, h := testApp(t)
	admin, teacher := adminAccount(t, h), account(t, h, "teacher")
	student, late := account(t, h, "learner"), account(t, h, "newcomer")
	expect[any](t, api(h, "PUT", "/api/admin/users/"+teacher.User.ID+"/role", admin.Token, map[string]string{"role": "mentor"}), 204)
	org := expect[organization](t, api(h, "POST", "/api/organizations", teacher.Token, map[string]string{"title": "实践班", "kind": "class"}), 201)
	path := "/api/organizations/" + org.ID
	join := func(actor loginResult) {
		expect[organization](t, api(h, "POST", "/api/organizations/join", actor.Token, map[string]string{"inviteCode": org.InviteCode}), 200)
	}
	join(student)
	const id = manualCostTask
	publishReviewFixture(t, a, id)
	task, err := a.courses.Snapshot(t.Context(), id, 0)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		expect[taskAssignment](t, api(h, "PUT", path+"/assignments/"+id, teacher.Token, nil), 200)
		join(late)
	}
	notices := func(actor loginResult) []notification {
		return expect[struct{ Items []notification }](t, api(h, "GET", "/api/notifications", actor.Token, nil), 200).Items
	}
	for _, actor := range []loginResult{student, late} {
		list := notices(actor)
		if len(list) != 1 || list[0].TaskID != id || list[0].OrganizationID != org.ID || list[0].Kind != "assignment" || !strings.Contains(list[0].Message, task.Title) {
			t.Fatalf("assignment notice: %+v", list)
		}
	}
	expect[taskAssignment](t, api(h, "PUT", path+"/assignments/sqlite-catalog", teacher.Token, nil), 200)
	expect[any](t, api(h, "PUT", path+"/members/"+late.User.ID, teacher.Token, map[string]string{"role": "leader", "duty": "主持复盘"}), 204)
	type detail struct {
		Members         []membership
		Assignments     []taskAssignment
		MemberCount     int
		AssignmentCount int
		CanManage       bool
	}
	page := expect[detail](t, api(h, "GET", path+"?limit=1&memberOffset=1&assignmentOffset=0", late.Token, nil), 200)
	if page.MemberCount != 3 || page.AssignmentCount != 2 || page.CanManage || len(page.Members) != 1 || page.Members[0].Role != "leader" || page.Members[0].UserID != late.User.ID || len(page.Assignments) != 1 || page.Assignments[0].TaskID != id {
		t.Fatalf("independent pagination: %+v", page)
	}
	dashboard := path + "?taskId=" + id
	expect[failure](t, api(h, "GET", dashboard, late.Token, nil), 403)
	work := func() membership {
		result := expect[detail](t, api(h, "GET", dashboard, teacher.Token, nil), 200)
		if !result.CanManage || len(result.Members) != 3 || result.Members[0].UserID != student.User.ID {
			t.Fatalf("unexpected roster: %+v", result)
		}
		return result.Members[0]
	}
	if item := work(); item.WorkStatus != "not_started" {
		t.Fatalf("not started: %+v", item)
	}
	expect[taskProgress](t, api(h, "POST", "/api/progress/"+id, student.Token, map[string]int{"taskVersion": 1}), 200)
	if item := work(); item.WorkStatus != "in_progress" {
		t.Fatalf("progress: %+v", item)
	}
	input := sampleSubmission(id, "manual-assignment-01", "https://github.com/learner/course", id)
	s := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, input), 201)
	if !s.NeedsReviewer {
		t.Fatal("no qualified reviewer should be available yet")
	}
	if item := work(); item.WorkStatus != "pending_review" || item.SubmissionID != "" {
		t.Fatalf("group ownership must not grant submission access: %+v", item)
	}
	submissionPath := "/api/submissions/" + s.ID
	expect[failure](t, api(h, "GET", submissionPath, teacher.Token, nil), 403)
	addMentorTestXP(t, a, teacher.User.ID, 1000)
	expect[mentorRelation](t, api(h, "POST", "/api/mentors", teacher.Token, map[string]any{"username": student.User.Username, "student": true}), 201)
	if item := work(); item.MentorStatus != "pending" || item.RequestedBy != teacher.User.ID || item.SubmissionID != "" {
		t.Fatalf("pending: %+v", item)
	}
	expect[any](t, api(h, "PATCH", "/api/mentors/"+teacher.User.ID, student.Token, map[string]string{"status": "confirmed"}), 200)
	if item := work(); item.SubmissionID != "" {
		t.Fatal("confirmation alone must not reveal work")
	}
	expect[failure](t, api(h, "GET", submissionPath, teacher.Token, nil), 403)
	passMentorTask(t, a, teacher, id)
	if item := work(); item.MentorStatus != "confirmed" || item.SubmissionID != s.ID {
		t.Fatalf("confirmed: %+v", item)
	}
	found := false
	for _, n := range notices(teacher) {
		if n.Kind == "review_requested" && n.SubmissionID == s.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("newly confirmed mentor must be notified about the prior submission")
	}
	if expect[submission](t, api(h, "GET", submissionPath, student.Token, nil), 200).NeedsReviewer {
		t.Fatal("confirmed mentor can review")
	}
	expect[ordinaryReview](t, api(h, "POST", submissionPath+"/review", teacher.Token, map[string]any{"decision": "passed", "feedback": "已核实", "scores": fullReviewScores()}), 200)
	if item := work(); item.WorkStatus != "passed" || item.WorkVersion != 1 {
		t.Fatalf("completed: %+v", item)
	}
	input.IdempotencyKey = "manual-assignment-02"
	peer := expect[submission](t, api(h, "POST", "/api/submissions", late.Token, input), 201)
	if peer.NeedsReviewer {
		t.Fatal("a higher-XP peer passed this exact version")
	}
	expect[ordinaryReview](t, api(h, "POST", "/api/submissions/"+peer.ID+"/review", student.Token, map[string]any{"decision": "changes_requested", "feedback": "请补充目录说明", "scores": map[string]int{"functionality": 32, "quality": 12, "standards": 2, "understanding": 6}}), 200)
}

func TestAutomaticRevisionCutover(t *testing.T) {
	a, h := testApp(t)
	admin, student := adminAccount(t, h), account(t, h, "learner")
	id := publishOnlineFixture(t, a, "file-workspace")
	input := sampleSubmission(id, "already-submitted", "https://github.com/learner/course", "file-workspace")
	input.SelfTest = passingReport(t, a, id)
	syncPass(t, h, student.Token, input)
	old := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, input), 201)
	previousFailure := passingReport(t, a, id)
	previousFailure.Results[0].Status = "assertion_failed"
	expect[any](t, api(h, "PUT", "/api/me/checks/"+id, student.Token, previousFailure), 204)
	task, err := a.courses.Snapshot(t.Context(), id, 0)
	if err != nil {
		t.Fatal(err)
	}
	task.Rule = json.RawMessage(`{"cases":[{"caseId":"new-criterion","type":"file","path":"notes/readme.txt"}]}`)
	expect[content.Record](t, api(h, "PUT", "/api/admin/drafts/tasks/"+id, admin.Token, task), 200)
	expect[content.Batch](t, api(h, "POST", "/api/admin/publish", admin.Token, nil), 200)
	retry := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, input), 200)
	if old.ID != retry.ID || old.TaskVersion != retry.TaskVersion || retry.Status != "passed" {
		t.Fatalf("idempotent retry lost old work: %+v", retry)
	}
	input.IdempotencyKey = "new-submission-01"
	current := passingReport(t, a, id)
	for _, version := range []int64{old.TaskVersion, current.TaskVersion} {
		input.TaskVersion = version
		failure := expect[failure](t, api(h, "POST", "/api/submissions", student.Token, input), 409)
		if failure.Code != "SELF_TEST_OUTDATED" {
			t.Fatalf("expected actionable expiry: %v", failure)
		}
	}
	input.SelfTest = current
	syncPass(t, h, student.Token, input)
	if submitted := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, input), 201); submitted.Status != "passed" || submitted.RuleVersion == old.RuleVersion {
		t.Fatalf("new rule: %+v", submitted)
	}
	assertRows(t, a.db, "SELECT count(*) FROM xp_ledger WHERE reward_type='first_completion'", 1)
}

func TestNewSubmissionRequiresLatestSharedCheck(t *testing.T) {
	a, h := testApp(t)
	student := account(t, h, "learner")
	id := publishOnlineFixture(t, a, "file-workspace")
	input := sampleSubmission(id, "accepted-before-retest", "https://github.com/learner/course", "file-workspace")
	pass, fail := passingReport(t, a, id), passingReport(t, a, id)
	fail.Results[0].Status = "assertion_failed"
	input.SelfTest = pass
	sync := func(report *selfTest) {
		t.Helper()
		expect[any](t, api(h, "PUT", "/api/me/checks/"+id, student.Token, report), 204)
	}
	// A client cannot post a fabricated summary without a recorded check.
	expect[failure](t, api(h, "POST", "/api/submissions", student.Token, input), 409)
	sync(pass)
	accepted := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, input), 201)
	sync(fail)
	retry := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, input), 200)
	if retry.ID != accepted.ID || retry.Status != "passed" {
		t.Fatal("later check changed a prior submission")
	}
	input.IdempotencyKey = "changed-after-retest"
	input.CommitSHA = strings.Repeat("3", 40)
	delegate := a.github.client.Transport
	calls := 0
	a.github.client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			sync(fail)
		}
		return delegate.RoundTrip(r)
	})
	reject := func() {
		t.Helper()
		rejected := expect[failure](t, api(h, "POST", "/api/submissions", student.Token, input), 409)
		if rejected.Code != "SELF_TEST_FAILED" {
			t.Fatalf("unexpected error: %+v", rejected)
		}
		assertRows(t, a.db, "SELECT count(*) FROM submissions", 1)
	}
	reject()
	if calls != 0 {
		t.Fatal("known failure must stop before GitHub metadata verification")
	}
	sync(pass)
	// The mock GitHub transport synchronizes another failure in flight.
	reject()
	if calls == 0 {
		t.Fatal("did not exercise transaction-time recheck")
	}
	sync(pass)
	submitted := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, input), 201)
	if submitted.Status != "passed" {
		t.Fatal("new synced pass should restore submission")
	}
	assertRows(t, a.db, "SELECT count(*) FROM xp_ledger WHERE reward_type='first_completion'", 1)
}

func TestRatingLifecycleInStudentWork(t *testing.T) {
	a, h := testApp(t)
	admin, student := adminAccount(t, h), account(t, h, "learner")
	task, err := a.courses.Snapshot(t.Context(), "library-rating", 0)
	if err != nil {
		t.Fatal(err)
	}
	invalid := task
	invalid.Evaluation = "manual"
	expect[failure](t, api(h, "PUT", "/api/admin/drafts/projects/"+task.ID, admin.Token, invalid), 400)
	if _, err := a.db.Exec("UPDATE users SET github_id=111,github_login='learner' WHERE id=?", student.User.ID); err != nil {
		t.Fatal(err)
	}
	input := sampleSubmission(task.ID, "first-evaluation", "https://github.com/learner/library", "")
	s := submitTestProject(t, a, h, student.Token, input)
	blocked := expect[submission](t, api(h, "GET", "/api/submissions/"+s.ID, student.Token, nil), 200)
	if !blocked.RatingBlocked {
		t.Fatal("application should wait until there are enough reviewers")
	}
	expect[failure](t, api(h, "POST", "/api/ratings", student.Token, map[string]string{"submissionId": s.ID}), 409)
	assertRows(t, a.db, "SELECT count(*) FROM rating_rounds", 0)
	// Holding all the qualifications never allows the applicant to count.
	expect[any](t, api(h, "PUT", "/api/admin/users/"+student.User.ID+"/qualifications", admin.Token, map[string][]string{"dimensions": dimensions}), 204)
	reviewers := []loginResult{}
	ids := []string{}
	for _, name := range []string{"review-one", "review-two", "review-three", "review-four"} {
		r := account(t, h, name)
		expect[any](t, api(h, "PUT", "/api/admin/users/"+r.User.ID+"/qualifications", admin.Token, map[string][]string{"dimensions": dimensions}), 204)
		ids = append(ids, r.User.ID)
		reviewers = append(reviewers, r)
		if len(ids) == 2 {
			expect[failure](t, api(h, "POST", "/api/ratings", student.Token, map[string]string{"submissionId": s.ID}), 409)
		}
	}
	round := expect[rating](t, api(h, "POST", "/api/ratings", student.Token, map[string]string{"submissionId": s.ID}), 201)
	check := func(status string) {
		t.Helper()
		work := expect[struct{ Items []submission }](t, api(h, "GET", "/api/submissions", student.Token, nil), 200)
		if len(work.Items) != 1 || work.Items[0].RatingID != round.ID || work.Items[0].RatingStatus != status {
			t.Fatalf("expected %s in work list: %+v", status, work.Items)
		}
	}
	check("awaiting_assignment")
	choices := expect[rating](t, api(h, "GET", "/api/ratings/"+round.ID, admin.Token, nil), 200)
	if len(choices.Candidates) != len(reviewers) {
		t.Fatal("candidate filtering must exclude the student")
	}
	own := expect[rating](t, api(h, "GET", "/api/ratings/"+round.ID, student.Token, nil), 200)
	if len(own.Candidates) != 0 {
		t.Fatal("reviewer candidates must be private")
	}
	for _, r := range reviewers[2:] {
		expect[any](t, api(h, "PUT", "/api/admin/users/"+r.User.ID+"/qualifications", admin.Token, map[string][]string{"dimensions": {}}), 204)
	}
	existing := expect[rating](t, api(h, "POST", "/api/ratings", student.Token, map[string]string{"submissionId": s.ID}), 201)
	if existing.ID != round.ID {
		t.Fatal("existing round must be preserved")
	}
	for _, r := range reviewers[2:] {
		expect[any](t, api(h, "PUT", "/api/admin/users/"+r.User.ID+"/qualifications", admin.Token, map[string][]string{"dimensions": dimensions}), 204)
	}
	assign := func(people []string) {
		expect[rating](t, api(h, "POST", "/api/admin/ratings/"+round.ID+"/assign", admin.Token, map[string][]string{"reviewerIds": people}), 200)
	}
	assign(ids[:3])
	check("collecting")
	scores := scoreInput{Evidence: "评审问答"}
	grade := 1
	for i, d := range task.Rubric {
		score := dimensionScore{Dimension: d.ID, Conclusion: "not_passed", Issues: "需改进"}
		if i == 0 {
			score = dimensionScore{Dimension: d.ID, Conclusion: "passed", RequiredMet: true, Level: &grade, Evidence: "已独立复跑"}
		}
		scores.Scores = append(scores.Scores, score)
	}
	for _, idx := range []int{0, 1, 3} {
		expect[rating](t, api(h, "POST", "/api/ratings/"+round.ID+"/score", reviewers[idx].Token, scores), 200)
		if idx == 0 {
			assign([]string{ids[0], ids[1], ids[3]})
		}
	}
	check("effective")
	expect[any](t, api(h, "POST", "/api/admin/ratings/"+round.ID+"/revoke", admin.Token, map[string]string{"dimension": task.Rubric[0].ID, "reason": "撤销测试"}), 204)
	check("revoked")
	detail := expect[rating](t, api(h, "GET", "/api/ratings/"+round.ID, student.Token, nil), 200)
	if detail.Status != "revoked" || len(detail.Reviews) != 3 {
		t.Fatalf("history missing after revocation: %+v", detail)
	}
}
