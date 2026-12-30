package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"allstack/internal/content"
	"allstack/internal/database"
)

const (
	testCommit   = "1111111111111111111111111111111111111111"
	testTree     = "2222222222222222222222222222222222222222"
	testPassword = "local-passphrase-1234"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func githubFixture(t *testing.T) http.RoundTripper {
	t.Helper()
	return githubFixtureFiles(t, exampleFiles())
}
func githubFixtureFiles(t *testing.T, files map[string][]byte) http.RoundTripper {
	return fixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" {
			return nil, fmt.Errorf("unexpected GitHub host: %s", r.URL.Host)
		}
		path := r.URL.Path
		version := files
		if strings.HasPrefix(path, "/repos/camp/incomplete/") {
			version = map[string][]byte{"assets/.gitkeep": {}}
		}
		if strings.HasPrefix(path, "/repos/camp/edited/") {
			version = exampleFiles()
			version["notes/readme.txt"] = []byte("我的学习笔记\n内容与验收时不同\n")
		}
		value, object := evidenceObject(r, version)
		status := 200
		switch {
		case object:
		case strings.HasSuffix(path, "/pulls/7"):
			value = map[string]any{
				"head": map[string]any{"sha": testCommit, "repo": map[string]any{"id": 22, "full_name": "fork/learner"}},
				"base": map[string]any{"repo": map[string]any{"id": 11, "full_name": "base/course"}},
			}
		case strings.Contains(path, "/git/commits/"):
			value = map[string]any{"sha": path[strings.LastIndexByte(path, '/')+1:], "message": "课程作品\n详情", "tree": map[string]string{"sha": testTree}}
		case strings.Contains(path, "/git/trees/"):
			entries := []map[string]string{}
			for _, name := range []string{"archive-exercise", "html-profile", "file-workspace", "css-layout", "js-form", "java-cost", "spring-catalog", "mysql-borrows", "sqlite-catalog", "vue-catalog", "nginx-proxy", "library-integration", "linux-project", "示例 作品", manualCostTask, mixedLayoutTask} {
				entries = append(entries, map[string]string{"path": name, "type": "tree", "mode": "040000", "sha": testTree})
			}
			value = map[string]any{"tree": entries}
		case strings.HasPrefix(path, "/repos/"):
			if strings.Contains(path, "unavailable") {
				status = 503
			}
			repoID := 31
			if path == "/repos/fork/learner" {
				repoID = 22
			}
			value = map[string]any{"id": repoID, "full_name": strings.TrimPrefix(path, "/repos/"), "private": false}
		default:
			return nil, fmt.Errorf("unexpected GitHub path: %s", path)
		}
		body, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
}

func testApp(t *testing.T) (*app, http.Handler) {
	t.Helper()
	t.Setenv("GITHUB_CLIENT_ID", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("APP_RATING_REVIEWERS", "3")
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "server.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	application, err := newApp(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	application.github.client.Transport = githubFixture(t)
	if err := application.bootstrap(ctx, "owner", testPassword); err != nil {
		t.Fatal(err)
	}
	return application, application.routes()
}

func api(h http.Handler, method, path, token string, value any) *httptest.ResponseRecorder {
	var reader io.Reader
	if value != nil {
		data, err := json.Marshal(value)
		if err != nil {
			panic(err)
		}
		reader = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	return res
}

func expect[T any](t *testing.T, result *httptest.ResponseRecorder, want int) T {
	t.Helper()
	if result.Code != want {
		t.Fatalf("status=%d want=%d body=%s", result.Code, want, result.Body.String())
	}
	var decoded T
	if want != 204 {
		if err := json.Unmarshal(result.Body.Bytes(), &decoded); err != nil {
			t.Fatal(err)
		}
	}
	return decoded
}

func account(t *testing.T, h http.Handler, name string) loginResult {
	t.Helper()
	return expect[loginResult](t, api(h, "POST", "/api/auth/register", "", credentials{Username: name, Password: testPassword}), 201)
}

func adminAccount(t *testing.T, h http.Handler) loginResult {
	t.Helper()
	return expect[loginResult](t, api(h, "POST", "/api/auth/login", "", credentials{Username: "owner", Password: testPassword}), 200)
}

func sampleSubmission(task, key, repo, dir string) submissionInput {
	return submissionInput{TaskID: task, TaskVersion: 1, IdempotencyKey: key, Repository: repo, CommitSHA: testCommit, Directory: dir, Notes: "说明", AINotes: "本次未使用 AI。"}
}

func passingReport(t *testing.T, a *app, id string) *selfTest {
	t.Helper()
	record, err := a.courses.Snapshot(t.Context(), id, 0)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Cases []struct {
			CaseID string `json:"caseId"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(record.Rule, &body); err != nil {
		t.Fatal(err)
	}
	report := &selfTest{WorktreeDigest: exampleDigest(t), TaskVersion: record.TaskVersion, RuleVersion: record.RuleVersion, Status: "passed"}
	for _, item := range body.Cases {
		report.Results = append(report.Results, struct {
			CaseID string `json:"caseId"`
			Status string `json:"status"`
		}{item.CaseID, "passed"})
	}
	return report
}

func TestSubmissionMentorConcurrencyAndGuestMerge(t *testing.T) {
	a, h := testApp(t)
	admin := adminAccount(t, h)
	student := account(t, h, "student")
	mentorA := account(t, h, "mentor-a")
	mentorB := account(t, h, "mentor-b")
	for _, mentor := range []loginResult{mentorA, mentorB} {
		addMentorTestXP(t, a, mentor.User.ID, 1000)
		expect[mentorRelation](t, api(h, "POST", "/api/mentors", student.Token, map[string]string{"username": mentor.User.Username}), 201)
		expect[any](t, api(h, "PATCH", "/api/mentors/"+student.User.ID, mentor.Token, map[string]string{"status": "confirmed"}), 200)
	}
	publishReviewFixture(t, a, manualCostTask)
	passMentorTask(t, a, mentorA, manualCostTask)
	passMentorTask(t, a, mentorB, manualCostTask)
	pr := sampleSubmission(manualCostTask, "ordinary-request-1", "https://github.com/base/course/pull/7", "示例 作品")
	current := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, pr), 201)
	if current.RepositoryID != 22 || current.PRRepositoryID != 11 || current.Repository != "https://github.com/fork/learner" || current.CommitSHA != testCommit {
		t.Fatalf("PR evidence resolved incorrectly: %+v", current)
	}
	retry := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, pr), 200)
	if current.ID != retry.ID {
		t.Fatal("idempotent repeat created another submission")
	}
	reviewBody := map[string]any{"decision": "passed", "feedback": "验证了第 7 天和第 8 天的费用。", "scores": fullReviewScores()}
	expect[failure](t, api(h, "POST", "/api/submissions/"+current.ID+"/review", student.Token, reviewBody), 403)
	expect[failure](t, api(h, "POST", "/api/submissions/"+current.ID+"/review", admin.Token, reviewBody), 403)
	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for _, mentor := range []loginResult{mentorA, mentorB} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses <- api(h, "POST", "/api/submissions/"+current.ID+"/review", mentor.Token, reviewBody).Code
		}()
	}
	wg.Wait()
	close(statuses)
	count := 0
	for status := range statuses {
		if status == 200 {
			count++
		} else if status != 403 {
			t.Fatalf("unexpected second review status %d", status)
		}
	}
	if count != 1 {
		t.Fatalf("accepted %d competing reviews", count)
	}
	detail := expect[submission](t, api(h, "GET", "/api/submissions/"+current.ID, student.Token, nil), 200)
	if detail.Status != "passed" || detail.Review == nil {
		t.Fatalf("review not persisted: %+v", detail)
	}

	guest := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	auto := sampleSubmission(publishOnlineFixture(t, a, "file-workspace"), "auto-guest-request", "https://github.com/fork/computer-lab", "file-workspace")
	auto.SelfTest = passingReport(t, a, auto.TaskID)
	syncPass(t, h, guest.Token, auto)
	syncPass(t, h, student.Token, auto)
	expect[submission](t, api(h, "POST", "/api/submissions", guest.Token, auto), 201)
	auto.IdempotencyKey = "auto-user-request"
	expect[submission](t, api(h, "POST", "/api/submissions", student.Token, auto), 201)
	merged := expect[user](t, api(h, "POST", "/api/auth/merge", student.Token, map[string]string{"guestToken": guest.Token}), 200)
	if merged.XP != 45 {
		t.Fatalf("regular and deduplicated auto award: got XP %d", merged.XP)
	}
	again := expect[user](t, api(h, "POST", "/api/auth/merge", student.Token, map[string]string{"guestToken": guest.Token}), 200)
	if again.XP != merged.XP {
		t.Fatal("retry changed XP")
	}
	expect[failure](t, api(h, "POST", "/api/auth/merge", mentorA.Token, map[string]string{"guestToken": guest.Token}), 409)
	expect[failure](t, api(h, "GET", "/api/me", guest.Token, nil), 401)
}

func TestPendingMetadataAndImmutablePublishedSnapshot(t *testing.T) {
	a, h := testApp(t)
	admin := adminAccount(t, h)
	student := account(t, h, "student")
	version := publishReviewFixture(t, a, manualCostTask)
	syncPath := fmt.Sprintf("/api/content/sync?sinceVersion=%d", version)
	input := sampleSubmission(manualCostTask, "manual-pending-1", "https://github.com/example/unavailable", manualCostTask)
	s := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, input), 202)
	if s.Status != "verification_pending" || s.RepositoryID != 0 || s.CommitSHA != testCommit {
		t.Fatalf("pending metadata entered as verified: %+v", s)
	}
	old, err := a.courses.Snapshot(t.Context(), input.TaskID, 0)
	if err != nil {
		t.Fatal(err)
	}
	edit := old
	edit.Markdown = "新的教程正文"
	expect[content.Record](t, api(h, "PUT", "/api/admin/drafts/tasks/"+edit.ID, admin.Token, edit), 200)
	unchanged := expect[content.Batch](t, api(h, "GET", syncPath, "", nil), 200)
	if unchanged.ToVersion != version || len(unchanged.Upserts) != 0 {
		t.Fatal("draft leaked")
	}
	expected := expect[content.Batch](t, api(h, "POST", "/api/admin/publish", admin.Token, nil), 200)
	if expected.ToVersion != version+1 {
		t.Fatalf("publication version %d", expected.ToVersion)
	}
	delta := expect[content.Batch](t, api(h, "GET", syncPath, "", nil), 200)
	if len(delta.Upserts["tasks"]) != 1 || delta.Upserts["tasks"][0].Markdown != edit.Markdown {
		t.Fatal("published update not returned")
	}
	reloaded := expect[submission](t, api(h, "GET", "/api/submissions/"+s.ID, student.Token, nil), 200)
	var frozen content.Record
	if err := json.Unmarshal(reloaded.Snapshot, &frozen); err != nil {
		t.Fatal(err)
	}
	if frozen.Markdown != old.Markdown || frozen.TaskVersion != 1 {
		t.Fatal("historical task was overwritten")
	}
	invalid := input
	invalid.IdempotencyKey = "invalid-path-1234"
	invalid.Directory = "../archive"
	expect[failure](t, api(h, "POST", "/api/submissions", student.Token, invalid), 400)
	invalid.IdempotencyKey = "missing-directory-1"
	invalid.Directory = ""
	expect[failure](t, api(h, "POST", "/api/submissions", student.Token, invalid), 400)
}

func TestRatingBlindScoresDisputeAndEvidence(t *testing.T) {
	a, h := testApp(t)
	admin := adminAccount(t, h)
	student := account(t, h, "student")
	input := sampleSubmission("library-rating", "rating-submission-1", "https://github.com/learner/library", "")
	expect[failure](t, api(h, "POST", "/api/submissions", student.Token, input), 403)
	// This fixture pre-associates the external account. Public GitHub OAuth is
	// tested with a fake transport separately from the rating workflow.
	if _, err := a.db.Exec("UPDATE users SET github_id=112,github_login='learner' WHERE id=?", student.User.ID); err != nil {
		t.Fatal(err)
	}
	s := submitTestProject(t, a, h, student.Token, input)
	round := expect[rating](t, api(h, "POST", "/api/ratings", student.Token, map[string]string{"submissionId": s.ID}), 201)
	reviewers := []loginResult{account(t, h, "review-one"), account(t, h, "review-two"), account(t, h, "review-three")}
	people := []string{}
	for _, r := range reviewers {
		people = append(people, r.User.ID)
		expect[any](t, api(h, "PUT", "/api/admin/users/"+r.User.ID+"/qualifications", admin.Token, map[string][]string{"dimensions": dimensions}), 204)
	}
	expect[rating](t, api(h, "POST", "/api/admin/ratings/"+round.ID+"/assign", admin.Token, map[string][]string{"reviewerIds": people}), 200)

	task, err := a.courses.Snapshot(t.Context(), input.TaskID, 1)
	if err != nil {
		t.Fatal(err)
	}
	scores := func(level int) scoreInput {
		v := scoreInput{Evidence: "干净检出和复跑记录"}
		for _, criterion := range task.Rubric {
			item := dimensionScore{Dimension: criterion.ID, Conclusion: "passed", Level: &level, RequiredMet: true, Evidence: "固定提交和复跑记录"}
			if criterion.ID == "communication" || criterion.ID == "coordination" {
				item = dimensionScore{Dimension: criterion.ID, Conclusion: "not_evaluated", Issues: "本次没有实际协作证据。"}
			}
			v.Scores = append(v.Scores, item)
		}
		return v
	}
	scorePath := "/api/ratings/" + round.ID + "/score"
	expect[rating](t, api(h, "POST", scorePath, reviewers[0].Token, scores(1)), 200)
	for _, actor := range []loginResult{reviewers[1], student, admin} {
		v := expect[rating](t, api(h, "GET", "/api/ratings/"+round.ID, actor.Token, nil), 200)
		if len(v.Reviews) != 0 || len(v.Results) != 0 || v.ReceivedCount != 1 {
			t.Fatalf("blind score leaked to %s", actor.User.Username)
		}
	}
	expect[rating](t, api(h, "POST", scorePath, reviewers[1].Token, scores(2)), 200)
	v := expect[rating](t, api(h, "POST", scorePath, reviewers[2].Token, scores(3)), 200)
	if v.Status != "needs_review" {
		t.Fatalf("rating status = %s", v.Status)
	}
	me := func() []ability {
		return expect[struct {
			Abilities []ability `json:"abilities"`
		}](t, api(h, "GET", "/api/me", student.Token, nil), 200).Abilities
	}
	for _, dimension := range me() {
		if dimension.Level != nil {
			t.Fatalf("intermediate level leaked: %+v", dimension)
		}
	}
	resolution := scores(2)
	resolution.Reason = "补充答辩与复跑记录对应固定提交，复核授予 2 级。"
	v = expect[rating](t, api(h, "POST", "/api/admin/ratings/"+round.ID+"/resolve", admin.Token, resolution), 200)
	if v.Status != "effective" {
		t.Fatalf("rating status = %s", v.Status)
	}
	if levels := me(); levels[0].Level == nil || *levels[0].Level != 2 || levels[6].Level != nil {
		t.Fatalf("incorrect formal levels: %+v", levels)
	}
	expect[any](t, api(h, "POST", "/api/admin/ratings/"+round.ID+"/revoke", admin.Token, map[string]string{"dimension": "frontend", "reason": "撤销并保留原证据。"}), 204)
	if levels := me(); levels[0].Level != nil {
		t.Fatalf("revoked level still effective: %+v", levels[0])
	}
	changed := task
	changed.Rubric[0].Criteria = []string{"新版固定标准"}
	expect[content.Record](t, api(h, "PUT", "/api/admin/drafts/projects/library-rating", admin.Token, changed), 200)
	expect[content.Batch](t, api(h, "POST", "/api/admin/publish", admin.Token, nil), 200)
	input.TaskVersion = 2
	input.CommitSHA = "3333333333333333333333333333333333333333"
	input.IdempotencyKey = "rating-submission-2"
	newSubmission := submitTestProject(t, a, h, student.Token, input)
	if newSubmission.CommitSHA != input.CommitSHA || newSubmission.RubricVersion != s.RubricVersion+1 {
		t.Fatalf("revised source or rubric not pinned: %+v", newSubmission)
	}
	newRound := expect[rating](t, api(h, "POST", "/api/ratings", student.Token, map[string]string{"submissionId": newSubmission.ID}), 201)
	if newRound.ID == round.ID || newRound.ReceivedCount != 0 {
		t.Fatal("revision reused the old rating")
	}
	before := expect[rating](t, api(h, "GET", "/api/ratings/"+round.ID, student.Token, nil), 200)
	if before.Snapshot.TaskVersion != 1 || before.Snapshot.RubricVersion != 1 || before.ReceivedCount != 3 ||
		before.Snapshot.Rubric[0].Criteria[0] == "新版固定标准" {
		t.Fatal("old review or standard was rewritten")
	}
	assertRows(t, a.db, "SELECT count(*) FROM rating_scores", 3)
	assertRows(t, a.db, "SELECT count(*) FROM audit WHERE action IN ('rating.resolve','rating.revoke')", 2)
}

func assertRows(t *testing.T, db *sql.DB, query string, want int) {
	t.Helper()
	var count int
	err := db.QueryRow(query).Scan(&count)
	if err != nil || count != want {
		t.Fatalf("count=%d want=%d err=%v", count, want, err)
	}
}

func TestGuestTutorialRewardsAndRetriedSubmissionAfterMerge(t *testing.T) {
	a, h := testApp(t)
	guest := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	student := account(t, h, "student")
	path := "/api/progress/file-workspace"
	record, err := a.courses.Snapshot(t.Context(), "file-workspace", 0)
	if err != nil {
		t.Fatal(err)
	}
	state := readingState{TaskVersion: record.TaskVersion, CourseID: record.Tutorials[0].ID}
	for _, c := range record.Tutorials {
		state.Read = append(state.Read, c.ID)
	}
	for _, actor := range []loginResult{guest, student} {
		partial := state
		partial.Read = partial.Read[:1]
		expect[readingState](t, api(h, "PUT", readingURL, actor.Token, partial), 200)
		expect[failure](t, api(h, "POST", path, actor.Token, map[string]any{"taskVersion": 1, "completed": true}), 409)
		expect[readingState](t, api(h, "PUT", readingURL, actor.Token, state), 200)
		for range 2 {
			updated := expect[taskProgress](t, api(h, "POST", path, actor.Token, map[string]any{"taskVersion": 1, "completed": true}), 200)
			if updated.TutorialCompletedAt == nil {
				t.Fatal("tutorial completion not persisted")
			}
		}
	}
	auto := sampleSubmission(publishOnlineFixture(t, a, "file-workspace"), "guest-autokey-001", "https://github.com/fork/learner", "file-workspace")
	auto.SelfTest = passingReport(t, a, auto.TaskID)
	syncPass(t, h, guest.Token, auto)
	previous := expect[submission](t, api(h, "POST", "/api/submissions", guest.Token, auto), 201)
	merged := expect[user](t, api(h, "POST", "/api/auth/merge", student.Token, map[string]string{"guestToken": guest.Token}), 200)
	if merged.XP != 25 {
		t.Fatalf("tutorial and complete awards: XP=%d", merged.XP)
	}
	retry := expect[submission](t, api(h, "POST", "/api/submissions", student.Token, auto), 200)
	if retry.ID != previous.ID {
		t.Fatal("canonical account repeated the claimed submission")
	}
}

func TestOrganizationMembershipAndNotificationOwnership(t *testing.T) {
	a, h := testApp(t)
	admin := adminAccount(t, h)
	mentor := account(t, h, "mentor")
	student := account(t, h, "student")
	other := account(t, h, "unrelated")
	expect[any](t, api(h, "PUT", "/api/admin/users/"+mentor.User.ID+"/role", admin.Token, map[string]string{"role": "mentor"}), 204)
	form := map[string]string{"kind": "group", "title": "图书借阅实践小组", "projectId": "library-practice", "notes": "二人协作记录"}
	expect[failure](t, api(h, "POST", "/api/organizations", student.Token, form), 403)
	org := expect[organization](t, api(h, "POST", "/api/organizations", mentor.Token, form), 201)
	path := "/api/organizations/" + org.ID
	expect[failure](t, api(h, "GET", path, other.Token, nil), 403)
	member := expect[organization](t, api(h, "POST", "/api/organizations/join", student.Token, map[string]string{"inviteCode": org.InviteCode}), 200)
	if member.InviteCode != "" || member.Role != "member" {
		t.Fatalf("unexpected member data: %+v", member)
	}
	expect[taskAssignment](t, api(h, "PUT", path+"/assignments/archive-exercise", mentor.Token, nil), 200)
	expect[any](t, api(h, "PUT", path+"/members/"+student.User.ID, mentor.Token, map[string]string{"role": "leader", "duty": "接口和前端联调"}), 204)
	detail := expect[struct {
		Members     []membership     `json:"members"`
		Assignments []taskAssignment `json:"assignments"`
	}](t, api(h, "GET", path, student.Token, nil), 200)
	if len(detail.Assignments) != 1 || len(detail.Members) != 2 {
		t.Fatalf("unexpected organization detail: %+v", detail)
	}
	addMentorTestXP(t, a, mentor.User.ID, 1000)
	expect[mentorRelation](t, api(h, "POST", "/api/mentors", student.Token, map[string]string{"username": mentor.User.Username}), 201)
	notificationPage := expect[struct {
		Items []notification `json:"items"`
	}](t, api(h, "GET", "/api/notifications", mentor.Token, nil), 200)
	if len(notificationPage.Items) != 1 {
		t.Fatalf("expected notification %v", notificationPage)
	}
	note := "/api/notifications/" + fmt.Sprint(notificationPage.Items[0].ID)
	expect[failure](t, api(h, "PATCH", note, student.Token, nil), 404)
	expect[any](t, api(h, "PATCH", note, mentor.Token, nil), 204)
}

func TestGitHubDeviceBindingConfigurationAndPolling(t *testing.T) {
	a, h := testApp(t)
	student := account(t, h, "student")
	path := "/api/github/device"
	unconfigured := expect[failure](t, api(h, "POST", path, student.Token, nil), 503)
	if unconfigured.Code != "GITHUB_NOT_CONFIGURED" {
		t.Fatalf("unexpected status: %s", unconfigured.Code)
	}
	a.github.clientID = "oauth-fixture"
	polls := 0
	a.github.client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		var value string
		switch r.URL.String() {
		case "https://github.com/login/device/code":
			if err := r.ParseForm(); err != nil || r.Form.Get("client_id") != "oauth-fixture" {
				return nil, fmt.Errorf("unexpected device request: %v", err)
			}
			value = `{"device_code":"fixture-device-secret","user_code":"ABCD-1234","verification_uri":"https://github.com/login/device","expires_in":900,"interval":5}`
		case "https://github.com/login/oauth/access_token":
			if err := r.ParseForm(); err != nil || r.Form.Get("device_code") != "fixture-device-secret" {
				return nil, fmt.Errorf("unexpected token request: %v", err)
			}
			polls++
			value = `{"error":"authorization_pending"}`
			if polls == 2 {
				value = `{"access_token":"fixture-secret"}`
			}
		case "https://api.github.com/user":
			if r.Header.Get("Authorization") != "Bearer fixture-secret" {
				return nil, fmt.Errorf("oauth token missing")
			}
			value = `{"id":889,"login":"fixture-account"}`
		default:
			return nil, fmt.Errorf("unexpected URL %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(value))}, nil
	})
	device := expect[struct {
		ID       string `json:"id"`
		Interval int64  `json:"interval"`
	}](t, api(h, "POST", path, student.Token, nil), 201)
	if device.ID == "" || device.Interval != 5 {
		t.Fatalf("missing user device response: %+v", device)
	}
	pollPath := path + "/" + device.ID
	expect[failure](t, api(h, "POST", pollPath, student.Token, nil), 429)
	for _, want := range []int{202, 200} {
		if _, err := a.db.Exec("UPDATE github_device SET next_poll=0 WHERE id=?", device.ID); err != nil {
			t.Fatal(err)
		}
		expect[any](t, api(h, "POST", pollPath, student.Token, nil), want)
	}
	me := expect[user](t, api(h, "GET", "/api/me", student.Token, nil), 200)
	if me.GitHubStatus != "verified" || me.GitHubLogin != "fixture-account" {
		t.Fatalf("identity not saved: %+v", me)
	}
	assertRows(t, a.db, "SELECT count(*) FROM github_device", 0)
}
