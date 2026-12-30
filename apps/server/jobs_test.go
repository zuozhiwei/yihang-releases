package main

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// Use the ordinary organization and identity APIs. None of the team members
// needs a personal submission, XP, or a formal reviewer qualification.
type jobWorkspace struct {
	a                                          *app
	h                                          http.Handler
	admin, publisher, leader, member, outsider loginResult
	group                                      organization
	job                                        jobView
}

func setupJobWorkspace(t *testing.T) *jobWorkspace {
	t.Helper()
	a, h := testApp(t)
	w := &jobWorkspace{
		a: a, h: h, admin: adminAccount(t, h),
		publisher: account(t, h, "publisher"), leader: account(t, h, "team-leader"),
		member: account(t, h, "team-member"), outsider: account(t, h, "another-team"),
	}
	expect[any](t, api(h, "PUT", "/api/admin/users/"+w.publisher.User.ID+"/role", w.admin.Token, map[string]string{"role": "mentor"}), 204)
	w.group = w.createTeam(t, "group", "图书馆开发组", w.leader, w.member)
	return w
}

func (w *jobWorkspace) createTeam(t *testing.T, kind, title string, leader loginResult, rest ...loginResult) organization {
	t.Helper()
	org := expect[organization](t, api(w.h, "POST", "/api/organizations", w.publisher.Token, map[string]string{"title": title, "kind": kind}), 201)
	for _, person := range append([]loginResult{leader}, rest...) {
		expect[organization](t, api(w.h, "POST", "/api/organizations/join", person.Token, map[string]string{"inviteCode": org.InviteCode}), 200)
	}
	expect[any](t, api(w.h, "PUT", "/api/organizations/"+org.ID+"/members/"+leader.User.ID, w.publisher.Token, map[string]string{"role": "leader", "duty": "统筹迭代"}), 204)
	return org
}

// Decode the wire representation independently, including the nested snapshots
// and the viewer-specific actions consumed by both clients.
type jobPayload map[string]any
type jobMemberView struct {
	UserID, ConfirmedAt, Duty string
	ShareFen                  int
	Milestones                []int
	Contribution              *struct{ Summary, URL string }
}
type jobView struct {
	ID, Status, GroupID, LeaderID, PublisherID, ProjectTitle                    string
	Revision, DeliveryCount, ParticipantCount, ConfirmedCount, ContributedCount int
	Actions                                                                     []string
	Members                                                                     []jobMemberView
	Events                                                                      []struct{ Username, Message string }
	Deliveries                                                                  []struct {
		Version                                            int
		RepositoryID                                       int64
		CommitURL, CommitSHA, LeaderID, Summary, TestNotes string
		Members                                            []jobMemberView
		Review                                             *struct {
			ReviewerName, Decision, Feedback string
			Verified                         bool
			Checks                           []struct {
				Passed   bool
				Feedback string
			}
		}
	}
}

func bookJob() jobPayload {
	return jobPayload{
		"title": "图书查询增加库存筛选", "description": "联调页面和 API，允许公开练习代码。",
		"dueAt": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339), "budgetFen": 15001, "projectId": "library-practice",
		"milestones": []jobPayload{
			{"title": "查询页", "criteria": "空结果有提示"},
			{"title": "查询接口", "criteria": "无库存时返回空列表"},
		},
	}
}

func (w *jobWorkspace) publish(t *testing.T) {
	t.Helper()
	w.job = expect[jobView](t, api(w.h, "POST", "/api/jobs", w.publisher.Token, bookJob()), 201)
	if w.job.Status != "open" || w.job.ID == "" || w.job.PublisherID != w.publisher.User.ID || w.job.ProjectTitle == "" || w.job.Revision < 1 {
		t.Fatalf("invalid publication: %+v", w.job)
	}
}

func (w *jobWorkspace) path() string { return "/api/jobs/" + w.job.ID }

func (w *jobWorkspace) post(actor loginResult, action string, body jobPayload) *httptest.ResponseRecorder {
	input := jobPayload{"revision": w.job.Revision}
	maps.Copy(input, body)
	return api(w.h, "POST", w.path()+"/"+action, actor.Token, input)
}

func (w *jobWorkspace) step(t *testing.T, actor loginResult, action string, body jobPayload, status string) {
	t.Helper()
	next := expect[jobView](t, w.post(actor, action, body), 200)
	if next.ID != w.job.ID || next.Revision <= w.job.Revision || next.Status != status {
		t.Fatalf("%s: wanted %s and a new revision, got %s r%d", action, status, next.Status, next.Revision)
	}
	w.job = next
}

func (w *jobWorkspace) reject(t *testing.T, actor loginResult, action string, body jobPayload, codes ...int) {
	t.Helper()
	res := w.post(actor, action, body)
	if !slices.Contains(codes, res.Code) {
		t.Fatalf("%s by %s: HTTP %d want %v, %s", action, actor.User.Username, res.Code, codes, res.Body.String())
	}
}

func (w *jobWorkspace) duties() []jobPayload {
	return []jobPayload{
		{"userId": w.leader.User.ID, "duty": "筛选页面", "milestones": []int{0}, "shareFen": 7501},
		{"userId": w.member.User.ID, "duty": "API 和测试", "milestones": []int{1}, "shareFen": 7500},
	}
}

func (w *jobWorkspace) begin(t *testing.T) {
	t.Helper()
	w.publish(t)
	w.step(t, w.leader, "claim", jobPayload{"groupId": w.group.ID}, "planning")
	w.step(t, w.leader, "plan", jobPayload{"members": w.duties()}, "planning")
	w.step(t, w.member, "confirm", nil, "planning")
	w.step(t, w.leader, "confirm", nil, "working")
	if w.job.GroupID != w.group.ID || w.job.LeaderID != w.leader.User.ID || w.job.ParticipantCount != 2 || w.job.ConfirmedCount != 2 {
		t.Fatalf("wrong team state: %+v", w.job)
	}
}

func jobProof(message string) jobPayload {
	return jobPayload{"summary": message, "url": "https://github.com/school/books/issues/12"}
}

func jobRevision(sha string) jobPayload {
	return jobPayload{"commitUrl": "https://github.com/school/books/commit/" + sha, "summary": "库存筛选和异常处理", "testNotes": "运行测试并检索库存为零的书。"}
}

func jobAssessment(version int, passed bool) jobPayload {
	return jobPayload{"version": version, "verified": true, "feedback": "已在固定版本复跑", "checks": []jobPayload{
		{"passed": true, "feedback": "空结果有提示"},
		{"passed": passed, "feedback": "核对无库存时的列表"},
	}}
}

func TestJobTeamDeliveryReview(t *testing.T) {
	w := setupJobWorkspace(t)
	w.begin(t)
	w.step(t, w.publisher, "comment", jobPayload{"message": "请补充空结果用例"}, "working")
	w.step(t, w.leader, "contribute", jobProof("完成筛选页面"), "working")
	first := jobRevision(testCommit)
	w.reject(t, w.leader, "deliver", first, 409)
	w.reject(t, w.member, "contribute", jobPayload{"summary": "接口", "url": "http://example.org/report"}, 400)
	w.step(t, w.member, "contribute", jobProof("第一版接口"), "working")
	w.reject(t, w.member, "deliver", first, 403)
	for _, url := range []string{
		"https://github.com/school/books", "https://github.com/school/books/commit/1234567",
		"https://example.org/school/books/commit/" + testCommit, "https://github.com/school/books/pull/1",
	} {
		input := maps.Clone(first)
		input["commitUrl"] = url
		w.reject(t, w.leader, "deliver", input, 400)
	}
	w.step(t, w.leader, "deliver", first, "submitted")
	if w.job.DeliveryCount != 1 || len(w.job.Deliveries) != 1 || len(w.job.Deliveries[0].Members) != 2 || w.job.ContributedCount != 2 {
		t.Fatal("first delivery must freeze contributions from both members")
	}
	w.reject(t, w.leader, "release", jobPayload{"reason": "放弃"}, 403, 409)
	w.reject(t, w.member, "contribute", jobProof("验收期间不能改材料"), 403, 409)
	for _, user := range []loginResult{w.leader, w.member, w.admin} {
		w.reject(t, user, "review", jobAssessment(1, true), 403)
	}
	for _, fields := range []jobPayload{
		{"verified": false},
		{"checks": []jobPayload{{"passed": true, "feedback": "只评一项"}}},
		{"checks": []jobPayload{{"passed": true, "feedback": "通过"}, {"feedback": "缺少结论"}}},
		{"checks": []jobPayload{{"passed": true, "feedback": "通过"}, {"passed": true, "feedback": "  "}}},
	} {
		input := jobAssessment(1, true)
		maps.Copy(input, fields)
		w.reject(t, w.publisher, "review", input, 400)
	}
	w.step(t, w.publisher, "review", jobAssessment(1, false), "changes_requested")
	w.reject(t, w.leader, "plan", jobPayload{"members": w.duties()}, 403, 409)
	w.reject(t, w.leader, "deliver", first, 400, 409)
	w.step(t, w.member, "contribute", jobProof("增加空列表断言"), "changes_requested")
	second := jobRevision(strings.Repeat("a", 40))
	w.step(t, w.leader, "deliver", second, "submitted")
	// The caller knows the fresh job revision but is looking at an old delivery.
	w.reject(t, w.publisher, "review", jobAssessment(1, true), 409)
	w.step(t, w.publisher, "review", jobAssessment(2, true), "accepted")
	w.reject(t, w.publisher, "review", jobAssessment(2, false), 403, 409)
	w.reject(t, w.leader, "deliver", jobRevision(strings.Repeat("b", 40)), 403, 409)
	got := expect[jobView](t, api(w.h, "GET", w.path(), w.member.Token, nil), 200)
	if !slices.ContainsFunc(got.Events, func(e struct{ Username, Message string }) bool {
		return e.Username == w.publisher.User.Username && strings.Contains(e.Message, "补充空结果用例")
	}) {
		t.Fatal("lost the publisher's clarification")
	}
	if got.Status != "accepted" || got.DeliveryCount != 2 || len(got.Deliveries) != 2 || slices.Contains(got.Actions, "deliver") {
		t.Fatalf("final job: %+v", got)
	}
	for i, src := range []jobPayload{first, second} {
		d := got.Deliveries[i]
		decision := []string{"changes_requested", "accepted"}[i]
		if d.Version != i+1 || d.CommitURL != src["commitUrl"] || d.LeaderID != w.leader.User.ID || d.TestNotes != src["testNotes"] ||
			d.RepositoryID != 31 || d.CommitSHA != strings.TrimPrefix(d.CommitURL, "https://github.com/school/books/commit/") ||
			d.Review == nil || d.Review.ReviewerName != w.publisher.User.Username || !d.Review.Verified || d.Review.Decision != decision ||
			len(d.Review.Checks) != 2 || !d.Review.Checks[0].Passed || d.Review.Checks[1].Passed != (i == 1) {
			t.Fatalf("broken delivery v%d: %+v", i+1, d)
		}
		idx := slices.IndexFunc(d.Members, func(m jobMemberView) bool { return m.UserID == w.member.User.ID })
		if idx < 0 {
			t.Fatal("missing member snapshot")
		}
		m := d.Members[idx]
		if m.ConfirmedAt == "" || m.ShareFen != 7500 || !slices.Equal(m.Milestones, []int{1}) || m.Contribution == nil ||
			m.Contribution.Summary != []string{"第一版接口", "增加空列表断言"}[i] {
			t.Fatalf("lost historical evidence on v%d: %+v", i+1, m)
		}
	}
	for _, actor := range []loginResult{w.leader, w.member, w.publisher, w.outsider} {
		notices := expect[struct {
			Items []struct{ Kind, JobID string }
		}](t, api(w.h, "GET", "/api/notifications", actor.Token, nil), 200)
		found := false
		for _, n := range notices.Items {
			if n.Kind == "job" && n.JobID == w.job.ID {
				found = true
			}
		}
		if found != (actor.User.ID != w.outsider.User.ID) {
			t.Fatalf("wrong alert visibility for %s", actor.User.Username)
		}
	}
	for _, table := range []string{"submissions", "xp_ledger", "completions", "rating_rounds", "abilities"} {
		assertRows(t, w.a.db, "SELECT count(*) FROM "+table, 0)
	}
}

func TestJobPublicationPlanAndReconfirmation(t *testing.T) {
	w := setupJobWorkspace(t)
	guest := expect[loginResult](t, api(w.h, "POST", "/api/auth/guest", "", nil), 201)
	expect[failure](t, api(w.h, "GET", "/api/jobs", "", nil), 401)
	expect[failure](t, api(w.h, "GET", "/api/jobs", guest.Token, nil), 403)
	for _, actor := range []loginResult{guest, w.member, w.leader} {
		expect[failure](t, api(w.h, "POST", "/api/jobs", actor.Token, bookJob()), 403)
	}
	for _, fields := range []jobPayload{
		{"budgetFen": -1}, {"budgetFen": 1.25}, {"title": strings.Repeat("书", 81)},
		{"milestones": []jobPayload{}}, {"milestones": []jobPayload{{"title": "查询", "criteria": " "}}},
		{"dueAt": "2020-01-01T00:00:00Z"}, {"dueAt": "明天"}, {"projectId": "file-workspace"},
	} {
		body := bookJob()
		maps.Copy(body, fields)
		expect[failure](t, api(w.h, "POST", "/api/jobs", w.publisher.Token, body), 400)
	}
	w.publish(t)
	class := w.createTeam(t, "class", "课程班", w.leader, w.member)
	w.reject(t, w.leader, "claim", jobPayload{"groupId": class.ID}, 400, 403)
	claim := jobPayload{"groupId": w.group.ID}
	for _, actor := range []loginResult{w.member, w.publisher, w.outsider, w.admin} {
		w.reject(t, actor, "claim", claim, 403)
	}
	w.step(t, w.leader, "claim", claim, "planning")
	w.reject(t, w.member, "plan", jobPayload{"members": w.duties()}, 403)
	for _, patch := range []jobPayload{
		{"userId": w.leader.User.ID}, {"userId": w.publisher.User.ID}, {"userId": w.outsider.User.ID},
		{"duty": " "}, {"shareFen": 7499}, {"shareFen": -1}, {"milestones": []int{}},
		{"milestones": []int{0}}, {"milestones": []int{1, 1}}, {"milestones": []int{2}},
	} {
		members := w.duties()
		maps.Copy(members[1], patch)
		w.reject(t, w.leader, "plan", jobPayload{"members": members}, 400, 403)
	}
	solo := w.duties()[:1]
	solo[0]["milestones"], solo[0]["shareFen"] = []int{0, 1}, 15001
	w.reject(t, w.leader, "plan", jobPayload{"members": solo}, 400)
	plan := jobPayload{"members": w.duties()}
	w.step(t, w.leader, "plan", plan, "planning")
	r := w.job.Revision
	w.step(t, w.member, "confirm", nil, "planning")
	w.reject(t, w.leader, "confirm", jobPayload{"revision": r}, 409)
	w.reject(t, w.leader, "confirm", jobPayload{"userId": w.member.User.ID}, 400)
	w.reject(t, w.member, "contribute", jobProof("未确认完毕"), 403, 409)
	w.step(t, w.leader, "confirm", nil, "working")
	w.step(t, w.member, "contribute", jobProof("先前的工作"), "working")
	revised := w.duties()
	revised[1]["duty"] = "新增接口异常场景"
	w.step(t, w.leader, "plan", jobPayload{"members": revised}, "planning")
	if w.job.ConfirmedCount != 0 || w.job.ContributedCount != 0 || len(w.job.Members) != 2 {
		t.Fatal("stale plan counters")
	}
	for _, m := range w.job.Members {
		if m.ConfirmedAt != "" || m.Contribution != nil {
			t.Fatal("accepted earlier consent or evidence on revised duty")
		}
	}
}

func TestJobClaimRaceAndReleasePrivacy(t *testing.T) {
	w := setupJobWorkspace(t)
	other := w.createTeam(t, "group", "第二队", w.outsider)
	w.publish(t)
	type claimant struct {
		actor loginResult
		org   organization
	}
	teams := []claimant{{w.leader, w.group}, {w.outsider, other}}
	responses := make(chan *httptest.ResponseRecorder, len(teams))
	start := make(chan struct{})
	for _, team := range teams {
		go func() {
			<-start
			responses <- w.post(team.actor, "claim", jobPayload{"groupId": team.org.ID})
		}()
	}
	close(start)
	var winning jobView
	codes := []int{}
	for range teams {
		res := <-responses
		codes = append(codes, res.Code)
		if res.Code == 200 {
			winning = expect[jobView](t, res, 200)
		}
	}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{200, 409}) {
		t.Fatalf("competing claims: %v", codes)
	}
	w.job = winning
	winner, loser := teams[0], teams[1]
	if winning.LeaderID == loser.actor.User.ID {
		winner, loser = loser, winner
	}
	if winning.GroupID != winner.org.ID || winning.LeaderID != winner.actor.User.ID {
		t.Fatal("mismatched claim group and leader")
	}
	secret := "上轮私有验收说明"
	w.step(t, winner.actor, "comment", jobPayload{"message": secret}, "planning")
	expect[failure](t, api(w.h, "GET", w.path(), loser.actor.Token, nil), 403)
	w.reject(t, loser.actor, "comment", jobPayload{"message": "无权留言"}, 403)
	checkList := func(actor loginResult, scope string, visible bool) {
		t.Helper()
		items := expect[struct {
			Items []jobView
			Total int
		}](t, api(w.h, "GET", "/api/jobs?scope="+scope, actor.Token, nil), 200)
		if len(items.Items) != items.Total || (items.Total == 1) != visible || items.Total > 1 {
			t.Fatalf("%s list for %s: %+v", scope, actor.User.Username, items)
		}
	}
	checkList(loser.actor, "all", false)
	checkList(winner.actor, "mine", true)
	checkList(w.publisher, "published", true)
	checkList(w.admin, "all", true)
	checkList(winner.actor, "open", false)
	w.step(t, winner.actor, "release", jobPayload{"reason": "原团队需调整"}, "open")
	for _, path := range []string{w.path(), "/api/jobs?scope=open"} {
		res := api(w.h, "GET", path, loser.actor.Token, nil)
		if res.Code != 200 {
			t.Fatal("released task should be available")
		}
		for _, value := range []string{secret, "原团队需调整", winner.actor.User.Username, winner.org.ID, winner.org.Title, winner.org.InviteCode} {
			if strings.Contains(res.Body.String(), value) {
				t.Fatalf("released task leaks %q", value)
			}
		}
	}
	checkList(loser.actor, "open", true)
	w.step(t, loser.actor, "claim", jobPayload{"groupId": loser.org.ID}, "planning")
	if len(w.job.Members) != 0 || w.job.LeaderID != loser.actor.User.ID {
		t.Fatal("new claim inherited prior group")
	}
	w.step(t, w.publisher, "release", jobPayload{"reason": "调整招募安排"}, "open")
	w.reject(t, loser.actor, "cancel", jobPayload{"reason": "不是发布人"}, 403)
	w.step(t, w.publisher, "cancel", jobPayload{"reason": "课程计划调整"}, "cancelled")
	checkList(winner.actor, "open", false)
	w.reject(t, winner.actor, "claim", jobPayload{"groupId": winner.org.ID}, 403, 409)
}

func TestJobLeaderTakeoverUsesCurrentRoleAndFrozenRoster(t *testing.T) {
	w := setupJobWorkspace(t)
	orgPath := "/api/organizations/" + w.group.ID
	setRole := func(actor loginResult, role string) {
		t.Helper()
		expect[any](t, api(w.h, "PUT", orgPath+"/members/"+actor.User.ID, w.publisher.Token, map[string]string{"role": role}), 204)
	}
	w.begin(t)
	w.step(t, w.leader, "contribute", jobProof("原组长负责筛选页面"), "working")
	w.step(t, w.member, "contribute", jobProof("第一版接口"), "working")
	first := jobRevision(testCommit)
	w.step(t, w.leader, "deliver", first, "submitted")
	w.step(t, w.publisher, "review", jobAssessment(1, false), "changes_requested")
	expect[organization](t, api(w.h, "POST", "/api/organizations/join", w.outsider.Token, jobPayload{"inviteCode": w.group.InviteCode}), 200)
	setRole(w.leader, "member")
	setRole(w.outsider, "leader")
	w.reject(t, w.outsider, "takeover", nil, 403, 409)
	revised := jobRevision(strings.Repeat("c", 40))
	w.reject(t, w.leader, "deliver", revised, 403, 409)
	setRole(w.outsider, "member")
	setRole(w.member, "leader")
	w.step(t, w.member, "takeover", nil, "changes_requested")
	w.step(t, w.member, "contribute", jobProof("修复空结果场景"), "changes_requested")
	w.step(t, w.member, "deliver", revised, "submitted")
	if w.job.LeaderID != w.member.User.ID || len(w.job.Deliveries) != 2 || w.job.Deliveries[0].LeaderID != w.leader.User.ID || w.job.Deliveries[1].LeaderID != w.member.User.ID {
		t.Fatal("lead change should preserve original delivery ownership")
	}
}

func TestJobPracticeAndDeadline(t *testing.T) {
	w := setupJobWorkspace(t)
	expire := func() {
		t.Helper()
		// Simulate passage of the deadline without sleeping or relying on wall-clock races.
		if _, err := w.a.db.Exec(`UPDATE team_jobs SET terms=json_set(terms,'$.dueAt','2020-01-01T00:00:00Z') WHERE id=?`, w.job.ID); err != nil {
			t.Fatal(err)
		}
	}
	terms := bookJob()
	delete(terms, "projectId")
	terms["budgetFen"] = 0
	w.job = expect[jobView](t, api(w.h, "POST", "/api/jobs", w.admin.Token, terms), 201)
	expire()
	expired := expect[jobView](t, api(w.h, "GET", w.path(), w.leader.Token, nil), 200)
	if slices.Contains(expired.Actions, "claim") {
		t.Fatal("expired task still offers claim")
	}
	w.reject(t, w.leader, "claim", jobPayload{"groupId": w.group.ID}, 403, 409)
	w.begin(t)
	expire()
	w.step(t, w.leader, "contribute", jobProof("后续联调记录"), "working")
	w.step(t, w.member, "contribute", jobProof("后续测试记录"), "working")
	w.step(t, w.leader, "deliver", jobRevision(testCommit), "submitted")
	w.step(t, w.publisher, "review", jobAssessment(1, true), "accepted")
}

func TestJobFreshRosterAndReleasedEvidence(t *testing.T) {
	w := setupJobWorkspace(t)
	path := "/api/organizations/" + w.group.ID + "/members/"
	w.begin(t)
	w.step(t, w.member, "contribute", jobProof("原团队内部讨论"), "working")
	expect[organization](t, api(w.h, "POST", "/api/organizations/join", w.outsider.Token, jobPayload{"inviteCode": w.group.InviteCode}), 200)
	expect[any](t, api(w.h, "PUT", path+w.outsider.User.ID, w.publisher.Token, jobPayload{"role": "leader"}), 204)
	// A second leader in the same organization cannot replace the owner of an active job.
	w.reject(t, w.outsider, "takeover", nil, 403)
	w.reject(t, w.outsider, "contribute", jobProof("非分工成员"), 403)
	expect[any](t, api(w.h, "PUT", path+w.leader.User.ID, w.publisher.Token, jobPayload{"role": "member"}), 204)
	w.step(t, w.outsider, "takeover", nil, "planning")
	if w.job.LeaderID != w.outsider.User.ID || len(w.job.Members) != 0 || w.job.ConfirmedCount != 0 || w.job.ContributedCount != 0 {
		t.Fatal("a replacement outside the plan must obtain fresh commitments")
	}
	w.reject(t, w.leader, "plan", jobPayload{"members": w.duties()}, 403)
	w.reject(t, w.outsider, "plan", jobPayload{"members": w.duties()}, 400)
	duties := w.duties()
	duties[0]["userId"] = w.outsider.User.ID
	w.step(t, w.outsider, "plan", jobPayload{"members": duties}, "planning")
	w.step(t, w.member, "confirm", nil, "planning")
	w.step(t, w.outsider, "confirm", nil, "working")
	w.step(t, w.member, "contribute", jobProof("新计划验收附件"), "working")
	w.reject(t, w.outsider, "release", jobPayload{"reason": " "}, 400)
	w.step(t, w.publisher, "release", jobPayload{"reason": "重新开放"}, "open")
	if len(w.job.Members) != 0 || w.job.GroupID != "" || w.job.LeaderID != "" || w.job.ParticipantCount != 0 || w.job.ContributedCount != 0 {
		t.Fatal("group, duty or counter left on the released job")
	}
	assertRows(t, w.a.db, "SELECT count(*) FROM notifications WHERE kind='job' AND job_id IS NOT NULL", 0)
	viewer := account(t, w.h, "viewer")
	res := api(w.h, "GET", w.path(), viewer.Token, nil)
	if res.Code != 200 {
		t.Fatal(res.Code)
	}
	for _, s := range []string{"原团队内部讨论", "新计划验收附件", "school/books/issues", w.member.User.ID, w.outsider.User.ID, w.group.Title} {
		if strings.Contains(res.Body.String(), s) {
			t.Fatalf("prior group data %q leaked", s)
		}
	}
}

// encoding/json normally maps absent or null integers to zero. Zero has a
// business meaning here (practice, no allocation, or the first milestone).
func TestJobRequiresExplicitZeros(t *testing.T) {
	w := setupJobWorkspace(t)
	practice := bookJob()
	practice["budgetFen"] = 0
	for _, omit := range []bool{true, false} {
		bad := maps.Clone(practice)
		if omit {
			delete(bad, "budgetFen")
		} else {
			bad["budgetFen"] = nil
		}
		if res := api(w.h, "POST", "/api/jobs", w.publisher.Token, bad); res.Code != 400 {
			t.Errorf("omitted=%t: invalid budget got HTTP %d", omit, res.Code)
		}
	}
	w.job = expect[jobView](t, api(w.h, "POST", "/api/jobs", w.publisher.Token, practice), 201)
	w.step(t, w.leader, "claim", jobPayload{"groupId": w.group.ID}, "planning")
	duties := w.duties()
	for _, d := range duties {
		d["shareFen"] = 0
	}
	// Each variant would be valid if the missing value were coerced to zero.
	for _, field := range []string{"missing", "null", "index"} {
		members := []jobPayload{maps.Clone(duties[0]), duties[1]}
		switch field {
		case "missing":
			delete(members[0], "shareFen")
		case "null":
			members[0]["shareFen"] = nil
		case "index":
			members[0]["milestones"] = []any{nil}
		}
		res := w.post(w.leader, "plan", jobPayload{"members": members})
		if res.Code != 400 {
			t.Errorf("%s: invalid duty got HTTP %d", field, res.Code)
			w.job = expect[jobView](t, api(w.h, "GET", w.path(), w.leader.Token, nil), 200)
		}
	}
	w.step(t, w.leader, "plan", jobPayload{"members": duties}, "planning")
}

func TestJobGitHubVerificationBeforeDelivery(t *testing.T) {
	w := setupJobWorkspace(t)
	w.begin(t)
	w.step(t, w.leader, "contribute", jobProof("页面"), "working")
	w.step(t, w.member, "contribute", jobProof("接口"), "working")

	// Reuse the test-only GitHub transport. A teammate can still make a change
	// during the network call, invalidating the leader's original revision.
	transport := w.a.github.client.Transport
	var calls []string
	changed := false
	w.a.github.client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.URL.Path)
		if w.a.db.Stats().InUse != 0 {
			t.Fatal("GitHub verification held the only SQLite connection")
		}
		if !changed && r.URL.Path == "/repos/school/books/git/commits/"+testCommit {
			changed = true
			w.step(t, w.member, "contribute", jobProof("更新接口复测证据"), "working")
		}
		return transport.RoundTrip(r)
	})
	ensureUnchanged := func() {
		t.Helper()
		got := expect[jobView](t, api(w.h, "GET", w.path(), w.leader.Token, nil), 200)
		if got.Revision != w.job.Revision || got.Status != "working" || len(got.Deliveries) != 0 || !reflect.DeepEqual(got.Events, w.job.Events) || !reflect.DeepEqual(got.Members, w.job.Members) {
			t.Fatal("failed delivery wrote activity, evidence, status or version")
		}
	}
	version := jobRevision(testCommit)
	for _, actor := range []loginResult{w.member, w.publisher, w.outsider, w.admin} {
		w.reject(t, actor, "deliver", version, 403)
	}
	if len(calls) > 0 {
		t.Fatalf("unauthorized GitHub requests: %v", calls)
	}
	unavailable := maps.Clone(version)
	unavailable["commitUrl"] = "https://github.com/school/unavailable/commit/" + testCommit
	result := expect[failure](t, w.post(w.leader, "deliver", unavailable), 503)
	if result.Code != verificationPending.Code || !slices.Contains(calls, "/repos/school/unavailable") {
		t.Fatalf("expected a retryable verification failure, got %+v, calls %v", result, calls)
	}
	ensureUnchanged()
	w.reject(t, w.leader, "deliver", version, 409)
	if !changed {
		t.Fatalf("not verified against the exact commit: %v", calls)
	}
	ensureUnchanged()
	w.step(t, w.leader, "deliver", version, "submitted")
	got := expect[jobView](t, api(w.h, "GET", w.path(), w.publisher.Token, nil), 200)
	if len(got.Deliveries) != 1 || got.Deliveries[0].RepositoryID != 31 || got.Deliveries[0].CommitSHA != testCommit || !reflect.DeepEqual(got.Deliveries[0].Members, got.Members) {
		t.Fatalf("retry did not freeze verified source and refreshed evidence: %+v", got.Deliveries)
	}
}
