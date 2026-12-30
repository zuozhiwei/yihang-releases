package main

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"allstack/internal/content"
	"allstack/internal/worktree"
)

func fullReviewScores() map[string]int {
	return map[string]int{"functionality": 60, "quality": 20, "standards": 10, "understanding": 10}
}

func TestGradeModesAndLegacyRecords(t *testing.T) {
	auto := content.Record{Evaluation: "auto"}
	mixed := content.Record{Evaluation: "manual", Rule: json.RawMessage(`{"cases":[{"caseId":"a"}]}`)}
	manual := content.Record{Evaluation: "manual", Rule: json.RawMessage(`{"cases":[]}`)}
	if confirmedPoints(auto, "verification_pending") != nil || confirmedPoints(content.Record{Evaluation: "rating"}, "rating_pending") != nil {
		t.Fatal("pending verification and specialist ratings cannot earn points")
	}
	if confirmedPoints(auto, "passed") != 100 || confirmedPoints(mixed, "pending_review") != 60 || confirmedPoints(manual, "pending_review") != 0 {
		t.Fatal("wrong grading mode")
	}
	if got, err := readGrade(nil, nil); got != nil || err != nil {
		t.Fatalf("retroactive grading of legacy work: %+v, %v", got, err)
	}
	for _, tc := range []struct {
		automatic int
		scores    string
		want      int
	}{
		{100, "", 100},
		{60, `{"quality":19,"standards":8,"understanding":9}`, 96},
		{60, `{"quality":0,"standards":0,"understanding":0}`, 60},
		{0, `{"functionality":0,"quality":0,"standards":0,"understanding":0}`, 0},
	} {
		got, err := readGrade(&tc.automatic, []byte(tc.scores))
		if err != nil || got == nil || got.Total == nil || *got.Total != tc.want {
			t.Errorf("grade %v: %+v, %v", tc, got, err)
		}
	}
	points := 60
	if _, err := readGrade(&points, []byte(`{"functionality":42,"quality":19,"standards":8,"understanding":9}`)); err == nil {
		t.Fatal("automatic functionality points cannot be counted twice")
	}
	legacy, err := readGrade(nil, []byte(`{"functionality":52,"quality":19,"standards":8,"understanding":9}`))
	if err != nil || legacy.Total == nil || *legacy.Total != 88 || legacy.Automatic != 0 {
		t.Fatalf("legacy pending work must be scored by hand: %+v, %v", legacy, err)
	}
}

func TestReviewScoresValidationAndReplay(t *testing.T) {
	a, h := testApp(t)
	teacher := adminAccount(t, h)
	learner := account(t, h, "graded-student")
	addMentorTestXP(t, a, teacher.User.ID, 1000)
	expect[mentorRelation](t, api(h, "POST", "/api/mentors", learner.Token, map[string]string{"username": teacher.User.Username}), 201)
	expect[any](t, api(h, "PATCH", "/api/mentors/"+learner.User.ID, teacher.Token, map[string]string{"status": "confirmed"}), 200)
	publishReviewFixture(t, a, manualCostTask)
	passMentorTask(t, a, teacher, manualCostTask)
	work := sampleSubmission(manualCostTask, "score-validation-1", "https://github.com/learner/course", manualCostTask)
	s := expect[submission](t, api(h, "POST", "/api/submissions", learner.Token, work), 201)
	if s.Grade == nil || s.Grade.Total != nil || s.Grade.Automatic != 0 {
		t.Fatalf("unearned grade before review: %+v", s.Grade)
	}
	path := "/api/submissions/" + s.ID
	input := map[string]any{"decision": "changes_requested", "feedback": "请补充资料。"}
	for _, invalid := range []any{
		nil,
		map[string]int{"quality": 10, "standards": 7, "understanding": 9},
		map[string]int{"functionality": 60, "quality": 21, "standards": 7, "understanding": 9},
		map[string]int{"functionality": 60, "quality": 19, "standards": -1, "understanding": 9},
		map[string]int{"functionality": 61, "quality": 19, "standards": 7, "understanding": 9},
		map[string]int{"functionality": 60, "quality": 19, "standards": 7, "understanding": 11},
		map[string]any{"functionality": 60, "quality": 19.5, "standards": 7, "understanding": 9},
		map[string]any{"functionality": 60, "quality": nil, "standards": 7, "understanding": 9},
		map[string]int{"functionality": 60, "quality": 19, "standards": 7, "understanding": 9, "total": 100},
	} {
		input["scores"] = invalid
		expect[failure](t, api(h, "POST", path+"/review", teacher.Token, input), 400)
	}
	input["scores"] = map[string]int{"functionality": 32, "quality": 12, "standards": 0, "understanding": 8}
	review := expect[ordinaryReview](t, api(h, "POST", path+"/review", teacher.Token, input), 200)
	if review.Grade == nil || review.Grade.Total == nil || *review.Grade.Total != 52 || review.Grade.Standards == nil || *review.Grade.Standards != 0 {
		t.Fatalf("lost zero or miscalculated total: %+v", review.Grade)
	}
	retry := expect[ordinaryReview](t, api(h, "POST", path+"/review", teacher.Token, input), 200)
	if !reflect.DeepEqual(review, retry) {
		t.Fatalf("retry should return saved review: %+v", retry)
	}
	input["scores"] = fullReviewScores()
	expect[failure](t, api(h, "POST", path+"/review", teacher.Token, input), 409)
	detail := expect[submission](t, api(h, "GET", path, learner.Token, nil), 200)
	list := expect[struct{ Items []submission }](t, api(h, "GET", "/api/submissions", learner.Token, nil), 200)
	if detail.Status != "changes_requested" || !reflect.DeepEqual(detail.Grade, review.Grade) || !reflect.DeepEqual(detail.Review, &review) ||
		len(list.Items) != 1 || !reflect.DeepEqual(list.Items[0].Grade, review.Grade) {
		t.Fatalf("learner did not receive review or grade: %+v, %+v", detail, list)
	}
	var count int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM xp_ledger WHERE user_id=? AND task_id=?", learner.User.ID, work.TaskID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("requesting changes should not grant XP: %d, %v", count, err)
	}
}

func TestCSSMixedGradeJourney(t *testing.T) {
	a, h := testApp(t)
	teacher := adminAccount(t, h)
	learner := account(t, h, "css-apprentice")
	addMentorTestXP(t, a, teacher.User.ID, 1000)
	expect[mentorRelation](t, api(h, "POST", "/api/mentors", learner.Token, map[string]string{"username": teacher.User.Username}), 201)
	expect[any](t, api(h, "PATCH", "/api/mentors/"+learner.User.ID, teacher.Token, map[string]string{"status": "confirmed"}), 200)

	const task = mixedLayoutTask
	publishReviewFixture(t, a, task)
	passMentorTask(t, a, teacher, task)
	files := map[string][]byte{
		"index.html": []byte(`<!doctype html><html><head><link rel="stylesheet" href="style.css"></head><body><main><a href="#a">A</a><a href="#b">B</a></main></body></html>`),
		"style.css":  []byte(`main{display:grid;grid-template-columns:1fr 1fr} @media(max-width:640px){main{grid-template-columns:1fr}} a:focus{outline:2px solid blue}`),
	}
	work := sampleSubmission(task, "css-grading-0001", "https://github.com/learner/web", task)
	test := passingReport(t, a, task)
	var err error
	test.WorktreeDigest, err = worktree.DigestFiles(files)
	if err != nil {
		t.Fatal(err)
	}
	work.TaskVersion = test.TaskVersion
	submit := func() *httptest.ResponseRecorder {
		return api(h, "POST", "/api/submissions", learner.Token, work)
	}
	// A rules-based manual task cannot skip the desktop run, its synchronized
	// copy, or the verification of the exact GitHub revision.
	expect[failure](t, submit(), 400)
	work.SelfTest = test
	if f := expect[failure](t, submit(), 409); f.Code != "SELF_TEST_UNBOUND" {
		t.Fatalf("unsynced self-test accepted: %+v", f)
	}
	syncPass(t, h, learner.Token, work)
	a.github.client.Transport = githubFixtureFiles(t, map[string][]byte{"index.html": files["index.html"]})
	if f := expect[failure](t, submit(), 422); f.Code != "REMOTE_CHECK_FAILED" {
		t.Fatalf("missing style.css should block automatic credit: %+v", f)
	}
	a.github.client.Transport = githubFixtureFiles(t, files)
	work.CommitSHA = strings.Repeat("b", 40)
	reviewing := expect[submission](t, submit(), 201)
	if reviewing.Status != "pending_review" || reviewing.Grade == nil || reviewing.Grade.Automatic != 60 || reviewing.Grade.Total != nil {
		t.Fatalf("expected 60 points pending human review: %+v", reviewing)
	}
	checkCompletion := func(want int) {
		t.Helper()
		var awards, total, completions int
		if err := a.db.QueryRow(`SELECT count(*),coalesce(sum(amount),0),
		    (SELECT count(*) FROM completions WHERE user_id=? AND task_id=?)
		    FROM xp_ledger WHERE user_id=? AND task_id=? AND reward_type='first_completion'`,
			learner.User.ID, task, learner.User.ID, task).Scan(&awards, &total, &completions); err != nil {
			t.Fatal(err)
		}
		if awards != want || completions != want || total != 20*want {
			t.Fatalf("expected %d completions for CSS, got %d, %d awards and %d XP", want, completions, awards, total)
		}
	}
	checkCompletion(0)
	path := "/api/submissions/" + reviewing.ID
	input := map[string]any{"decision": "passed", "feedback": "窄屏布局和键盘焦点均可用。", "scores": fullReviewScores()}
	expect[failure](t, api(h, "POST", path+"/review", teacher.Token, input), 400)
	checkCompletion(0)
	input["scores"] = map[string]int{"quality": 18, "standards": 9, "understanding": 8}
	// A double click or transport retry must not create a second review or XP award.
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { responses <- api(h, "POST", path+"/review", teacher.Token, input) }()
	}
	first, second := <-responses, <-responses
	review := expect[ordinaryReview](t, first, 200)
	retry := expect[ordinaryReview](t, second, 200)
	if !reflect.DeepEqual(review, retry) || review.Grade == nil || review.Grade.Total == nil || *review.Grade.Total != 95 || review.Grade.Functionality != nil {
		t.Fatalf("expected one saved 60 + 18 + 9 + 8 result: %+v, %+v", review, retry)
	}
	checkCompletion(1)
	detail := expect[submission](t, api(h, "GET", path, learner.Token, nil), 200)
	if detail.Status != "passed" || !reflect.DeepEqual(detail.Grade, review.Grade) || !reflect.DeepEqual(detail.Review, &review) {
		t.Fatalf("student lost grade or feedback: %+v", detail)
	}
	work.CommitSHA, work.IdempotencyKey = strings.Repeat("c", 40), "css-grading-0002"
	next := expect[submission](t, submit(), 201)
	expect[ordinaryReview](t, api(h, "POST", "/api/submissions/"+next.ID+"/review", teacher.Token, input), 200)
	checkCompletion(1)
}
