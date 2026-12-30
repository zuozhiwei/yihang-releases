package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"allstack/internal/content"
)

const (
	readingURL = "/api/me/reading/file-workspace"
	checksURL  = "/api/me/checks"
	checkURL   = checksURL + "/file-workspace"
)

func studentChecks(t *testing.T, h http.Handler, token string) []sharedCheck {
	t.Helper()
	return expect[struct {
		Items []sharedCheck `json:"items"`
	}](t, api(h, "GET", checksURL, token, nil), 200).Items
}

func TestStudentReadingResumesAcrossSessions(t *testing.T) {
	a, h := testApp(t)
	first := account(t, h, "first")
	second := account(t, h, "second")
	record, err := a.courses.Snapshot(t.Context(), "file-workspace", 0)
	if err != nil || len(record.Tutorials) < 2 {
		t.Fatalf("need two courses: %v", err)
	}
	one, two := record.Tutorials[0].ID, record.Tutorials[1].ID
	state := readingState{TaskVersion: record.TaskVersion, CourseID: two, Read: []string{one}}
	expect[failure](t, api(h, "GET", readingURL, "", nil), 401)
	expect[failure](t, api(h, "PUT", readingURL, "", state), 401)
	expect[readingState](t, api(h, "PUT", readingURL, first.Token, state), 200)
	for _, invalid := range []readingState{
		{TaskVersion: 1, CourseID: "web-course"},
		{TaskVersion: 1, CourseID: one, Read: []string{"web-course"}},
		{TaskVersion: 1, CourseID: one, Read: []string{one, one}},
	} {
		expect[failure](t, api(h, "PUT", readingURL, first.Token, invalid), 400)
	}
	other := expect[readingState](t, api(h, "GET", readingURL, second.Token, nil), 200)
	if other.CourseID != "" || other.Read == nil || len(other.Read) != 0 {
		t.Fatalf("reading state leaked: %+v", other)
	}
	device := expect[loginResult](t, api(h, "POST", "/api/auth/login", "", credentials{Username: first.User.Username, Password: testPassword}), 200)
	resumed := expect[readingState](t, api(h, "GET", readingURL, device.Token, nil), 200)
	if resumed.CourseID != two || !slices.Equal(resumed.Read, state.Read) {
		t.Fatalf("invalid bookmark: %+v", resumed)
	}
	state.CourseID, state.Read = one, []string{two}
	expect[readingState](t, api(h, "PUT", readingURL, device.Token, state), 200)
	state.Read = nil
	saved := expect[readingState](t, api(h, "PUT", readingURL, first.Token, state), 200)
	if saved.CourseID != one || len(saved.Read) != 2 || !slices.Contains(saved.Read, one) || !slices.Contains(saved.Read, two) {
		t.Fatalf("progress regressed: %+v", saved)
	}
	profile := expect[user](t, api(h, "GET", "/api/me", first.Token, nil), 200)
	if profile.XP != 0 {
		t.Fatal("bookmark awarded XP outside the progress ledger")
	}
}

func TestStudentCheckSummaryIsolationAndValidation(t *testing.T) {
	a, h := testApp(t)
	student := account(t, h, "student")
	other := account(t, h, "another")
	good := passingReport(t, a, "file-workspace")
	expect[failure](t, api(h, "GET", checksURL, "", nil), 401)
	expect[failure](t, api(h, "PUT", checkURL, "", good), 401)
	expect[any](t, api(h, "PUT", checkURL, student.Token, good), 204)
	if items := studentChecks(t, h, other.Token); len(items) != 0 {
		t.Fatalf("another student read private reports: %+v", items)
	}
	if items := studentChecks(t, h, student.Token); len(items) != 1 || items[0].Report.Status != "passed" || items[0].CreatedAt == "" {
		t.Fatalf("no latest pass: %+v", items)
	}
	failureRun := passingReport(t, a, "file-workspace")
	failureRun.Results[0].Status = "environment_not_ready"
	// The envelope still says passed. The latest set of cases is authoritative.
	expect[any](t, api(h, "PUT", checkURL, student.Token, failureRun), 204)
	for _, modify := range []func(*selfTest){
		func(v *selfTest) { v.Results = nil },
		func(v *selfTest) { v.Results[0].CaseID = "unknown" },
		func(v *selfTest) { v.Results = append(v.Results, v.Results[0]) },
		func(v *selfTest) { v.Results[0].Status = "unexpected" },
	} {
		bad := passingReport(t, a, "file-workspace")
		modify(bad)
		expect[failure](t, api(h, "PUT", checkURL, student.Token, bad), 400)
	}
	for _, field := range []string{"actual", "details", "databaseDSN", "projectDir", "logs", "message"} {
		payload, _ := json.Marshal(good)
		var expanded map[string]any
		if err := json.Unmarshal(payload, &expanded); err != nil {
			t.Fatal(err)
		}
		expanded["results"].([]any)[0].(map[string]any)[field] = "private"
		expect[failure](t, api(h, "PUT", checkURL, student.Token, expanded), 400)
	}
	wrongRule := *good
	wrongRule.RuleVersion++
	expect[failure](t, api(h, "PUT", checkURL, student.Token, wrongRule), 409)
	items := studentChecks(t, h, student.Token)
	if len(items) != 1 || items[0].Report.Status != "assertion_failed" || items[0].Report.Results[0].Status != "environment_not_ready" {
		t.Fatalf("latest failure was masked: %+v", items)
	}
	short := *good
	short.Results = short.Results[:len(short.Results)-1]
	expect[any](t, api(h, "PUT", checkURL, student.Token, short), 204)
	if items := studentChecks(t, h, student.Token); len(items) != 1 || items[0].Report.Status == "passed" {
		t.Fatalf("incomplete run marked passed: %+v", items)
	}
}

func TestStudentOldVersionIsNotCurrent(t *testing.T) {
	a, h := testApp(t)
	student := account(t, h, "learner")
	admin := adminAccount(t, h)
	report := passingReport(t, a, "file-workspace")
	record, err := a.courses.Snapshot(t.Context(), "file-workspace", 0)
	if err != nil {
		t.Fatal(err)
	}
	state := readingState{TaskVersion: record.TaskVersion, CourseID: record.Tutorials[0].ID, Read: []string{record.Tutorials[0].ID}}
	expect[readingState](t, api(h, "PUT", readingURL, student.Token, state), 200)
	expect[any](t, api(h, "PUT", checkURL, student.Token, report), 204)
	record.Title += " · 修订"
	expect[content.Record](t, api(h, "PUT", "/api/admin/drafts/tasks/"+record.ID, admin.Token, record), 200)
	expect[content.Batch](t, api(h, "POST", "/api/admin/publish", admin.Token, nil), 200)
	expect[failure](t, api(h, "PUT", readingURL, student.Token, state), 409)
	expect[failure](t, api(h, "PUT", checkURL, student.Token, report), 409)
	if items := studentChecks(t, h, student.Token); len(items) != 0 {
		t.Fatalf("stale report after update: %+v", items)
	}
	current := expect[readingState](t, api(h, "GET", readingURL, student.Token, nil), 200)
	if current.TaskVersion <= state.TaskVersion || len(current.Read) > 0 || current.CourseID != "" {
		t.Fatalf("stale bookmark after update: %+v", current)
	}
	expect[any](t, api(h, "PUT", checkURL, student.Token, passingReport(t, a, record.ID)), 204)
}

func TestStudentGuestReadingAndChecksMerge(t *testing.T) {
	a, h := testApp(t)
	student := account(t, h, "learner")
	guest := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	good := passingReport(t, a, "file-workspace")
	expect[any](t, api(h, "PUT", checkURL, student.Token, good), 204)
	expect[readingState](t, api(h, "PUT", readingURL, student.Token, readingState{TaskVersion: 1, CourseID: "computer-course", Read: []string{"computer-course"}}), 200)
	if _, err := a.db.Exec("UPDATE learning_checks SET updated_at='2000-01-01T00:00:00.000Z' WHERE user_id=?", student.User.ID); err != nil {
		t.Fatal(err)
	}
	good.Results[0].Status = "assertion_failed"
	expect[any](t, api(h, "PUT", checkURL, guest.Token, good), 204)
	state := readingState{TaskVersion: 1, CourseID: "file-workspace-verify", Read: []string{"file-workspace-verify"}}
	expect[readingState](t, api(h, "PUT", readingURL, guest.Token, state), 200)
	for range 2 {
		expect[user](t, api(h, "POST", "/api/auth/merge", student.Token, map[string]string{"guestToken": guest.Token}), 200)
	}
	merged := expect[readingState](t, api(h, "GET", readingURL, student.Token, nil), 200)
	if merged.CourseID != state.CourseID || len(merged.Read) != 2 {
		t.Fatalf("missing merged reading progress: %+v", merged)
	}
	if items := studentChecks(t, h, student.Token); len(items) != 1 || items[0].Report.Status != "assertion_failed" {
		t.Fatalf("missing merged latest check: %+v", items)
	}
	expect[failure](t, api(h, "GET", checksURL, guest.Token, nil), 401)
	expect[failure](t, api(h, "GET", readingURL, guest.Token, nil), 401)
}

func TestStudentSiteStaticOnly(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APP_STUDENT_DIR", root)
	empty := http.NewServeMux()
	studentSite(empty)
	if got := api(empty, "GET", "/learn/", "", nil).Code; got != 404 {
		t.Fatalf("unbuilt site returned %d", got)
	}
	if err := os.Mkdir(filepath.Join(root, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	for path, contents := range map[string]string{"index.html": "<h1>学习地图</h1>", "assets/lesson.js": "const lesson = 1", "private.txt": "private"} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	_, h := testApp(t)
	page := api(h, "GET", "/learn/", "", nil)
	csp := page.Header().Get("Content-Security-Policy")
	if page.Code != 200 || !strings.Contains(page.Body.String(), "学习地图") || !strings.Contains(csp, "frame-ancestors 'none'") ||
		!strings.Contains(csp, "frame-src https://player.bilibili.com https://www.youtube-nocookie.com https://player.vimeo.com;") ||
		page.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("unexpected entry response %d %v", page.Code, page.Header())
	}
	script := api(h, "GET", "/learn/assets/lesson.js", "", nil)
	if script.Code != 200 || script.Body.String() != "const lesson = 1" {
		t.Fatalf("static asset HTTP %d", script.Code)
	}
	for _, path := range []string{"/learn/private.txt", "/learn/assets/", "/learn/_apprentice", "/_apprentice"} {
		if result := api(h, "GET", path, "", nil); result.Code != 404 {
			t.Fatalf("%s unexpected HTTP %d", path, result.Code)
		}
	}
}

func TestStudentGuestSameMillisecondBookmark(t *testing.T) {
	a, h := testApp(t)
	student := account(t, h, "learner")
	guest := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	state := readingState{TaskVersion: 1, CourseID: "computer-course", Read: []string{"computer-course", "file-workspace-verify"}}
	expect[readingState](t, api(h, "PUT", readingURL, guest.Token, state), 200)
	if _, err := a.db.Exec("UPDATE lesson_reading SET updated_at='2000-01-01T00:00:00.000Z' WHERE user_id=?", guest.User.ID); err != nil {
		t.Fatal(err)
	}
	before := expect[readingState](t, api(h, "GET", readingURL, guest.Token, nil), 200)
	expect[user](t, api(h, "POST", "/api/auth/merge", student.Token, map[string]string{"guestToken": guest.Token}), 200)
	after := expect[readingState](t, api(h, "GET", readingURL, student.Token, nil), 200)
	if before.CourseID != state.CourseID || before.CourseID != after.CourseID {
		t.Fatalf("merge moved the current course: %+v -> %+v", before, after)
	}
}

func TestEmptyManualCasesCannotClaimPass(t *testing.T) {
	a, h := testApp(t)
	learner := account(t, h, "manual")
	publishReviewFixture(t, a, manualCostTask)
	task, err := a.courses.Snapshot(t.Context(), manualCostTask, 0)
	if err != nil {
		t.Fatal(err)
	}
	in := sampleSubmission(task.ID, "manual-empty-report", "https://github.com/course/learner", task.ID)
	in.SelfTest = &selfTest{TaskVersion: task.TaskVersion, RuleVersion: task.RuleVersion, Status: "passed"}
	expect[failure](t, api(h, "POST", "/api/submissions", learner.Token, in), 400)
	in.SelfTest = nil
	work := expect[submission](t, api(h, "POST", "/api/submissions", learner.Token, in), 201)
	if work.Status != "pending_review" || work.SelfTest != nil {
		t.Fatal("expected manual review without local verdict")
	}
}
