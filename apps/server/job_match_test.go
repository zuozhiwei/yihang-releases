package main

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const matchPreviewPath = "/api/job-matching"

// Counts cover the mutations that a preview must never perform. Include the
// revision sum so that a silent change to an existing job is also visible.
func (w *jobWorkspace) matchState(t *testing.T) string {
	t.Helper()
	var state string
	err := w.a.db.QueryRow(`SELECT json_array(
        (SELECT count(*) FROM team_jobs), (SELECT coalesce(sum(revision),0) FROM team_jobs),
        (SELECT count(*) FROM team_duties), (SELECT count(*) FROM team_events),
        (SELECT count(*) FROM notifications), (SELECT count(*) FROM organizations),
        (SELECT count(*) FROM members), (SELECT count(*) FROM xp_ledger),
        (SELECT count(*) FROM abilities))`).Scan(&state)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func TestJobMatchAccessAndValidation(t *testing.T) {
	w := setupJobWorkspace(t)
	guest := expect[loginResult](t, api(w.h, "POST", "/api/auth/guest", "", nil), 201)
	for _, viewer := range []loginResult{{}, guest, w.member, w.leader} {
		code := 403
		if viewer.Token == "" {
			code = 401
		}
		expect[failure](t, api(w.h, "GET", matchPreviewPath+"/organizations", viewer.Token, nil), code)
		expect[failure](t, api(w.h, "POST", matchPreviewPath, viewer.Token, matchRequest()), code)
	}
	before := w.matchState(t)
	for _, fields := range []jobPayload{
		{"title": strings.Repeat("字", 81)}, {"milestones": slices.Repeat(matchRequest()["milestones"].([]jobPayload), 5)},
		{"description": strings.Repeat("字", 3001)}, {"teamSize": 1}, {"teamSize": 31}, {"teamSize": 2.5},
		{"projectId": "file-workspace"}, {"milestones": []jobPayload{}}, {"milestones": []jobPayload{{"title": "阶段一", "criteria": " "}}},
		{"userId": w.outsider.User.ID},
	} {
		body := matchRequest()
		maps.Copy(body, fields)
		expect[failure](t, api(w.h, "POST", matchPreviewPath, w.publisher.Token, body), 400)
	}
	for _, skills := range [][]string{{"sql"}, {"frontend", "frontend"}, {""}} {
		for _, path := range []string{matchPreviewPath, "/api/jobs"} {
			body := matchRequest()
			if path == "/api/jobs" {
				body = bookJob()
			}
			body["milestones"].([]jobPayload)[0]["skills"] = skills
			expect[failure](t, api(w.h, "POST", path, w.publisher.Token, body), 400)
		}
	}
	for _, viewer := range []loginResult{w.admin, w.publisher} {
		body := matchRequest()
		body["organizationId"] = "missing"
		expect[failure](t, api(w.h, "POST", matchPreviewPath, viewer.Token, body), 403)
	}
	if w.matchState(t) != before {
		t.Fatal("invalid previews modified team or learning data")
	}
}

// Independent wire views catch accidental changes to names and index bases.
type matchCandidateView struct {
	UserID, Username string
	Skills, Reasons  []string
	Milestones       []int
	Evidence         []struct {
		Kind, Title, Detail string
		Skills              []string
	}
	AcceptedCount, LeaderCount, OnTimeCount, FollowupCount, CollaboratorCount, ActiveCount int
	CanLead                                                                                bool
}

type matchResultView struct {
	PoolCount, MatchedCount, TeamSize int
	Requirements                      []struct {
		Title, Source         string
		Skills, MissingSkills []string
	}
	Leader                *matchCandidateView
	Members, Alternatives []matchCandidateView
	ReadyGroup            *struct{ ID, Title string }
}

func matchRequest() jobPayload {
	return jobPayload{
		"title": "联合作业", "description": "按阶段独立完成",
		"milestones": []jobPayload{
			{"title": "第一阶段", "criteria": "按步骤重现结果", "skills": []string{"frontend"}},
			{"title": "第二阶段", "criteria": "清单逐项通过", "skills": []string{"backend"}},
		},
	}
}

func (w *jobWorkspace) preview(t *testing.T, viewer loginResult, body jobPayload, forbidden ...string) matchResultView {
	t.Helper()
	res := api(w.h, "POST", matchPreviewPath, viewer.Token, body)
	out := expect[matchResultView](t, res, 200)
	for _, secret := range append(forbidden, privateLeaderLink, privateLeaderWork, privateRegistration, privateDispute,
		"https://", w.group.InviteCode, `"payouts":`, `"receivedFen":`, `"amountFen":`, `"shareFen":`, `"budgetFen":`, `"submissionId":`, `"commitUrl":`) {
		if strings.Contains(res.Body.String(), secret) {
			t.Fatalf("preview leaked %q to %s", secret, viewer.User.Username)
		}
	}
	if len(out.Requirements) != len(body["milestones"].([]jobPayload)) {
		t.Fatalf("missing requirements: %+v", out)
	}
	return out
}

func (m matchResultView) expectEmpty(t *testing.T, pool int) {
	t.Helper()
	if m.PoolCount != pool || m.MatchedCount != 0 || m.Leader != nil || len(m.Members) != 0 || len(m.Alternatives) != 0 || m.ReadyGroup != nil {
		t.Fatalf("expected no matches for pool size %d: %+v", pool, m)
	}
	for _, r := range m.Requirements {
		if !slices.Equal(r.MissingSkills, r.Skills) {
			t.Fatalf("missing skill coverage when no one qualifies: %+v", r)
		}
	}
}

func TestJobMatchOrganizationAndStudentPool(t *testing.T) {
	w := setupJobWorkspace(t)
	class := w.createTeam(t, "class", "实训班", w.member)
	other := *w
	other.publisher = w.admin
	private := other.createTeam(t, "group", "管理范围外", w.outsider)
	expect[organization](t, api(w.h, "POST", "/api/organizations/join", w.publisher.Token, jobPayload{"inviteCode": private.InviteCode}), 200)
	for _, viewer := range []loginResult{w.admin, w.publisher} {
		res := api(w.h, "GET", matchPreviewPath+"/organizations", viewer.Token, nil)
		orgs := expect[struct{ Items []organization }](t, res, 200).Items
		want := map[string]organization{class.ID: class, w.group.ID: w.group}
		if viewer == w.admin {
			want[private.ID] = private
		}
		for _, item := range orgs {
			org, ok := want[item.ID]
			if !ok || item.Title != org.Title || item.Kind != org.Kind || item.OwnerID != "" || item.InviteCode != "" {
				t.Fatalf("unexpected organization for %s: %+v", viewer.User.Username, item)
			}
			delete(want, item.ID)
		}
		if len(want) > 0 {
			t.Fatalf("missing organization options: %+v", want)
		}
	}
	before := w.matchState(t)
	request := matchRequest()
	all := w.preview(t, w.admin, request)
	all.expectEmpty(t, 3)
	if all.TeamSize != 3 || all.Requirements[0].Source != "manual" {
		t.Fatalf("wrong defaults: %+v", all)
	}
	w.preview(t, w.publisher, request).expectEmpty(t, 2) // no duplicate memberships
	request["organizationId"] = class.ID
	request["teamSize"] = 30
	request["title"], request["description"] = "", ""
	classOnly := w.preview(t, w.publisher, request)
	classOnly.expectEmpty(t, 1)
	if classOnly.TeamSize != 30 {
		t.Fatal("valid requested size was lost")
	}
	request["organizationId"] = private.ID
	expect[failure](t, api(w.h, "POST", matchPreviewPath, w.publisher.Token, request), 403)
	w.preview(t, w.admin, request).expectEmpty(t, 1)
	if w.matchState(t) != before {
		t.Fatal("preview changed records")
	}
	addMentorTestXP(t, w.a, w.publisher.User.ID, 1000)
	expect[mentorRelation](t, api(w.h, "POST", "/api/mentors", w.outsider.Token, jobPayload{"username": w.publisher.User.Username}), 201)
	relation := "/api/mentors/" + w.outsider.User.ID
	w.preview(t, w.publisher, matchRequest()).expectEmpty(t, 2)
	expect[any](t, api(w.h, "PATCH", relation, w.publisher.Token, jobPayload{"status": "confirmed"}), 200)
	w.preview(t, w.publisher, matchRequest()).expectEmpty(t, 3)
	expect[any](t, api(w.h, "PATCH", relation, w.publisher.Token, jobPayload{"status": "ended"}), 200)
	w.preview(t, w.publisher, matchRequest()).expectEmpty(t, 2)
}

func (w *jobWorkspace) beginSkilledJob(t *testing.T) {
	t.Helper()
	body := bookJob()
	delete(body, "projectId")
	body["milestones"] = matchRequest()["milestones"]
	type posted struct {
		jobView
		Milestones []struct{ Skills []string }
	}
	created := expect[posted](t, api(w.h, "POST", "/api/jobs", w.publisher.Token, body), 201)
	w.job = created.jobView
	read := expect[posted](t, api(w.h, "GET", w.path(), w.member.Token, nil), 200)
	if len(read.Milestones) != 2 || !reflect.DeepEqual(created.Milestones, read.Milestones) ||
		!slices.Equal(read.Milestones[0].Skills, []string{"frontend"}) || !slices.Equal(read.Milestones[1].Skills, []string{"backend"}) {
		t.Fatalf("skills did not survive publication: %+v", read.Milestones)
	}
	w.step(t, w.leader, "claim", jobPayload{"groupId": w.group.ID}, "planning")
	w.step(t, w.leader, "plan", jobPayload{"members": w.duties()}, "planning")
	w.step(t, w.member, "confirm", nil, "planning")
	w.step(t, w.leader, "confirm", nil, "working")
}

func TestJobMatchPersonalMilestonesAndTeam(t *testing.T) {
	w := setupJobWorkspace(t)
	w.beginSkilledJob(t)
	request := matchRequest()
	request["teamSize"] = 2
	request["organizationId"] = w.group.ID
	w.step(t, w.leader, "contribute", jobPayload{"summary": privateLeaderWork, "url": privateLeaderLink}, "working")
	w.step(t, w.member, "contribute", jobProof("第一版私有凭证"), "working")
	w.step(t, w.leader, "deliver", jobRevision(testCommit), "submitted")
	w.preview(t, w.publisher, request).expectEmpty(t, 2)
	w.step(t, w.publisher, "review", jobAssessment(1, false), "changes_requested")
	w.preview(t, w.publisher, request).expectEmpty(t, 2)
	w.step(t, w.member, "contribute", jobProof("第二版私有凭证"), "changes_requested")
	w.step(t, w.leader, "deliver", jobRevision(strings.Repeat("b", 40)), "submitted")
	w.step(t, w.publisher, "review", jobAssessment(2, true), "accepted")
	w.step(t, w.publisher, "record_payment", paymentFor(w.member, 7500, privateRegistration), "accepted")
	w.step(t, w.member, "dispute_payment", jobPayload{"attempt": 1, "reason": privateDispute}, "accepted")
	// One additional assignment is in progress. It affects workload only.
	w.begin(t)
	before := w.matchState(t)
	result := w.preview(t, w.publisher, request, "第一版私有凭证", "第二版私有凭证", "已在固定版本复跑")
	repeat := w.preview(t, w.publisher, request)
	if !reflect.DeepEqual(result, repeat) || w.matchState(t) != before {
		t.Fatal("preview must be repeatable without changing the workspace")
	}
	if result.PoolCount != 2 || result.TeamSize != 2 || result.MatchedCount != 2 || result.Leader == nil || len(result.Members) != 1 ||
		len(result.Alternatives) != 0 || result.ReadyGroup == nil || result.ReadyGroup.ID != w.group.ID || result.ReadyGroup.Title != w.group.Title {
		t.Fatalf("missing matching pair or ready group: %+v", result)
	}
	for i, c := range []matchCandidateView{*result.Leader, result.Members[0]} {
		actor := []loginResult{w.leader, w.member}[i]
		skill := []string{"frontend", "backend"}[i]
		if c.UserID != actor.User.ID || c.Username != actor.User.Username || c.CanLead != (i == 0) || c.LeaderCount != 1-i ||
			c.FollowupCount != i || c.AcceptedCount != 1 || c.OnTimeCount != 1 || c.CollaboratorCount != 1 || c.ActiveCount != 1 ||
			!slices.Equal(c.Milestones, []int{i}) || !slices.Equal(c.Skills, []string{skill}) || len(c.Reasons) == 0 ||
			len(c.Evidence) != 1 || c.Evidence[0].Kind != "team" || c.Evidence[0].Title == "" || c.Evidence[0].Detail == "" ||
			!slices.Contains(c.Evidence[0].Skills, skill) || len(result.Requirements[i].MissingSkills) > 0 {
			t.Fatalf("bad attribution or duplicate credit for %s: %+v", actor.User.Username, c)
		}
	}
	w.step(t, w.publisher, "release", jobPayload{"reason": "撤销后续任务"}, "open")
	released := w.preview(t, w.admin, request)
	if released.Leader == nil || len(released.Members) != 1 || released.Leader.ActiveCount != 0 || released.Members[0].ActiveCount != 0 {
		t.Fatal("released assignments still count toward workload")
	}
	// The leader's accepted work covered only the first milestone.
	request["milestones"] = matchRequest()["milestones"].([]jobPayload)[1:]
	one := w.preview(t, w.publisher, request)
	if one.MatchedCount != 1 || one.ReadyGroup != nil || one.Leader != nil || len(one.Members) != 1 || one.Members[0].UserID != w.member.User.ID {
		t.Fatalf("assigned the leader credit for a teammate's work: %+v", one)
	}
	request["milestones"] = []jobPayload{{"title": "数据库设计", "criteria": "验证约束", "skills": []string{"database"}}}
	w.preview(t, w.publisher, request).expectEmpty(t, 2)
}

func TestJobMatchInvisibleTeamHistory(t *testing.T) {
	w := setupJobWorkspace(t)
	hidden := *w
	hidden.publisher = w.admin
	hidden.group = hidden.createTeam(t, "group", "仅在私有项目可见的小组", w.leader, w.member)
	hidden.beginSkilledJob(t)
	hidden.firstTeamDelivery(t)
	hidden.step(t, w.admin, "review", jobAssessment(1, true), "accepted")
	// A teacher may manage these students without being allowed to read
	// their work in a different group.
	request := matchRequest()
	allowed := w.preview(t, w.admin, request)
	if allowed.PoolCount != 3 || allowed.MatchedCount != 2 {
		t.Fatalf("admin did not see the accepted team: %+v", allowed)
	}
	w.preview(t, w.publisher, request, hidden.group.Title, hidden.job.ID).expectEmpty(t, 2)
	request["organizationId"] = hidden.group.ID
	expect[failure](t, api(w.h, "POST", matchPreviewPath, w.publisher.Token, request), 403)
	expect[organization](t, api(w.h, "POST", "/api/organizations/join", w.publisher.Token, jobPayload{"inviteCode": hidden.group.InviteCode}), 200)
	expect[failure](t, api(w.h, "POST", matchPreviewPath, w.publisher.Token, request), 403)
	delete(request, "organizationId")
	if accessible := w.preview(t, w.publisher, request); accessible.MatchedCount != 2 {
		t.Fatalf("visible work did not qualify: %+v", accessible)
	}
}

func TestJobMatchSkillSourcesAndEmptyPool(t *testing.T) {
	w := setupJobWorkspace(t)
	// This mentor has neither a roster nor a confirmed relationship.
	expect[any](t, api(w.h, "PUT", "/api/admin/users/"+w.outsider.User.ID+"/role", w.admin.Token, jobPayload{"role": "mentor"}), 204)
	body := jobPayload{
		"title": "Nginx 部署", "description": "发布说明", "projectId": "library-practice",
		"milestones": []jobPayload{
			{"title": "Vue 页面", "criteria": "根据需求澄清记录核对", "skills": []string{"communication"}},
			{"title": "Vue 组件", "criteria": "支持主流浏览器"},
			{"title": "阶段三", "criteria": "按要求完成"},
		},
	}
	result := w.preview(t, w.outsider, body)
	result.expectEmpty(t, 0)
	for i, source := range []string{"manual", "milestone", "task"} {
		requirement := result.Requirements[i]
		skill := []string{"communication", "frontend", "deployment"}[i]
		if requirement.Source != source || !slices.Equal(requirement.Skills, []string{skill}) {
			t.Fatalf("wrong %s requirement: %+v", source, requirement)
		}
	}
	// An opaque milestone cannot borrow skills from the linked project or
	// a different milestone. Substrings like 'go' in 'logo' are not evidence.
	body["title"] = "logo"
	unknown := w.preview(t, w.admin, body)
	unknown.expectEmpty(t, 2)
	if unknown.Requirements[2].Source != "unknown" || len(unknown.Requirements[2].Skills) > 0 {
		t.Fatalf("invented a requirement: %+v", unknown.Requirements[2])
	}
}

func TestJobMatchPrivatePracticeEvidence(t *testing.T) {
	w := setupJobWorkspace(t)
	addMentorTestXP(t, w.a, w.publisher.User.ID, 1000)
	expect[mentorRelation](t, api(w.h, "POST", "/api/mentors", w.member.Token, jobPayload{"username": w.publisher.User.Username}), 201)
	expect[any](t, api(w.h, "PATCH", "/api/mentors/"+w.member.User.ID, w.publisher.Token, jobPayload{"status": "confirmed"}), 200)
	passMentorTask(t, w.a, w.publisher, "library-practice")
	input := sampleSubmission("library-practice", "match-practice-v1", "https://github.com/student/solo", "")
	input.SelfTest = passingReport(t, w.a, input.TaskID)
	syncPass(t, w.h, w.member.Token, input)
	input.Notes = "私人项目说明"
	const feedback = "只有师徒能读的评审反馈"
	for i, key := range []string{"match-practice-v1", "match-practice-v2"} {
		input.IdempotencyKey = key
		if i == 1 {
			input.CommitSHA = strings.Repeat("c", 40)
		}
		sub := submitTestProject(t, w.a, w.h, w.member.Token, input)
		if i == 0 {
			w.preview(t, w.admin, matchRequest()).expectEmpty(t, 3)
		}
		if sub.Grade == nil || sub.Grade.Automatic != 60 || sub.Grade.Total != nil {
			t.Fatalf("mixed grade before review: %+v", sub.Grade)
		}
		scored := expect[ordinaryReview](t, api(w.h, "POST", "/api/submissions/"+sub.ID+"/review", w.publisher.Token, jobPayload{"decision": "passed", "feedback": feedback, "scores": map[string]int{"quality": 18, "standards": 9, "understanding": 8}}), 200)
		if scored.Grade == nil || scored.Grade.Total == nil || *scored.Grade.Total != 95 || scored.Grade.Functionality != nil {
			t.Fatalf("expected 60 + 35: %+v", scored.Grade)
		}
	}
	// Passing the same independent challenge twice is still one project,
	// never two team acceptances. Mentors cannot use private projects to rank.
	w.preview(t, w.publisher, matchRequest(), feedback, input.Notes).expectEmpty(t, 2)
	result := w.preview(t, w.admin, matchRequest(), feedback, input.Notes)
	if result.MatchedCount != 1 || result.Leader != nil || len(result.Members) != 1 {
		t.Fatalf("expected one contributor: %+v", result)
	}
	c := result.Members[0]
	if c.UserID != w.member.User.ID || c.AcceptedCount != 0 || c.CanLead || len(c.Evidence) != 1 ||
		c.Evidence[0].Kind != "personal" || !slices.Equal(c.Milestones, []int{0, 1}) {
		t.Fatalf("incorrect independent project evidence: %+v", c)
	}
}

func TestJobMatchEffectiveRatingsOnly(t *testing.T) {
	w := setupJobWorkspace(t)
	// Skip external OAuth. Submission, reviewer assignment, independent
	// scoring and revocation go through the same handlers as production.
	if _, err := w.a.db.Exec("UPDATE users SET github_id=827,github_login='student' WHERE id=?", w.member.User.ID); err != nil {
		t.Fatal(err)
	}
	input := sampleSubmission("library-rating", "match-rating-v1", "https://github.com/student/rated", "")
	sub := submitTestProject(t, w.a, w.h, w.member.Token, input)
	reviewers := []loginResult{w.admin, w.leader, w.outsider}
	ids := []string{}
	for _, r := range reviewers {
		ids = append(ids, r.User.ID)
		expect[any](t, api(w.h, "PUT", "/api/admin/users/"+r.User.ID+"/qualifications", w.admin.Token, jobPayload{"dimensions": dimensions}), 204)
	}
	round := expect[rating](t, api(w.h, "POST", "/api/ratings", w.member.Token, jobPayload{"submissionId": sub.ID}), 201)
	path := "/api/admin/ratings/" + round.ID
	expect[rating](t, api(w.h, "POST", path+"/assign", w.admin.Token, jobPayload{"reviewerIds": ids}), 200)
	level := 2
	const privateScore = "正式评级内部记录"
	score := scoreInput{Evidence: "私有复跑细节"}
	task, err := w.a.courses.Snapshot(t.Context(), input.TaskID, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range task.Rubric {
		item := dimensionScore{Dimension: d.ID, Conclusion: "not_evaluated", Issues: "缺少证据"}
		if d.ID == "frontend" {
			item = dimensionScore{Dimension: d.ID, Conclusion: "passed", Level: &level, RequiredMet: true, Evidence: privateScore}
		}
		score.Scores = append(score.Scores, item)
	}
	for _, r := range reviewers {
		w.preview(t, w.publisher, matchRequest(), sub.ID, privateScore).expectEmpty(t, 2)
		expect[rating](t, api(w.h, "POST", "/api/ratings/"+round.ID+"/score", r.Token, score), 200)
	}
	for _, viewer := range []loginResult{w.admin, w.publisher} {
		result := w.preview(t, viewer, matchRequest(), privateScore, score.Evidence, sub.ID, round.ID)
		if result.MatchedCount != 1 || result.Leader != nil || len(result.Members) != 1 || !slices.Equal(result.Requirements[1].MissingSkills, []string{"backend"}) {
			t.Fatalf("unassessed skills were recommended: %+v", result)
		}
		c := result.Members[0]
		if c.UserID != w.member.User.ID || len(c.Evidence) != 1 || c.Evidence[0].Kind != "rating" || !slices.Equal(c.Milestones, []int{0}) {
			t.Fatalf("unexpected rating evidence: %+v", c)
		}
	}
	expect[any](t, api(w.h, "POST", path+"/revoke", w.admin.Token, jobPayload{"dimension": "frontend", "reason": "撤销该项正式评级"}), 204)
	w.preview(t, w.publisher, matchRequest(), privateScore, round.ID).expectEmpty(t, 2)
	w.preview(t, w.admin, matchRequest(), privateScore, round.ID).expectEmpty(t, 3)
}

func TestJobMatchPrioritizesCoverageAndCurrentRoles(t *testing.T) {
	w := setupJobWorkspace(t)
	expect[organization](t, api(w.h, "POST", "/api/organizations/join", w.outsider.Token, jobPayload{"inviteCode": w.group.InviteCode}), 200)
	w.beginSkilledJob(t)
	duties := w.duties()
	duties[0]["shareFen"], duties[1]["shareFen"] = 5001, 5000
	duties = append(duties, jobPayload{"userId": w.outsider.User.ID, "duty": "兼容性适配", "shareFen": 5000, "milestones": []int{0}})
	w.step(t, w.leader, "plan", jobPayload{"members": duties}, "planning")
	w.step(t, w.leader, "confirm", nil, "planning")
	w.step(t, w.member, "confirm", nil, "planning")
	w.step(t, w.outsider, "confirm", nil, "working")
	w.step(t, w.outsider, "contribute", jobProof("浏览器适配"), "working")
	w.firstTeamDelivery(t)
	w.step(t, w.publisher, "review", jobAssessment(1, true), "accepted")
	request := matchRequest()
	request["teamSize"] = 2
	result := w.preview(t, w.admin, request)
	if result.MatchedCount != 3 || result.Leader == nil || result.Leader.UserID != w.leader.User.ID || result.Leader.CollaboratorCount != 2 ||
		len(result.Members) != 1 || result.Members[0].UserID != w.member.User.ID || len(result.Alternatives) != 1 || result.Alternatives[0].UserID != w.outsider.User.ID {
		t.Fatalf("the only backend contributor must take priority over another frontend contributor: %+v", result)
	}
	// Historical leadership is useful evidence but does not grant claim
	// permissions once the student is no longer a group leader.
	expect[any](t, api(w.h, "PUT", "/api/organizations/"+w.group.ID+"/members/"+w.leader.User.ID, w.publisher.Token, jobPayload{"role": "member"}), 204)
	result = w.preview(t, w.admin, request)
	if result.Leader == nil || result.Leader.UserID != w.leader.User.ID || result.Leader.CanLead || result.Leader.LeaderCount != 1 || result.ReadyGroup != nil {
		t.Fatalf("former leader incorrectly treated as ready to claim: %+v", result)
	}
}

func TestJobMatchNeedsOneCommonGroup(t *testing.T) {
	w := setupJobWorkspace(t)
	other := *w
	other.member = w.outsider
	other.group = other.createTeam(t, "group", "第二组", w.leader, other.member)
	for _, team := range []*jobWorkspace{w, &other} {
		team.beginSkilledJob(t)
		team.firstTeamDelivery(t)
		team.step(t, w.publisher, "review", jobAssessment(1, true), "accepted")
	}
	// Each teammate has worked with this leader in a different group.
	// Pairwise overlap alone cannot make a three-person team ready to claim.
	request := matchRequest()
	result := w.preview(t, w.publisher, request)
	if result.MatchedCount != 3 || result.Leader == nil || result.Leader.UserID != w.leader.User.ID || len(result.Members) != 2 || result.ReadyGroup != nil {
		t.Fatalf("separate groups marked as one ready team: %+v", result)
	}
	expect[organization](t, api(w.h, "POST", "/api/organizations/join", w.outsider.Token, jobPayload{"inviteCode": w.group.InviteCode}), 200)
	result = w.preview(t, w.publisher, request)
	if result.ReadyGroup == nil || result.ReadyGroup.ID != w.group.ID || len(result.Members) != 2 {
		t.Fatalf("missing common group after joining: %+v", result)
	}
}

func TestJobMatchSharedMilestoneRequiresPersonalEvidence(t *testing.T) {
	w := setupJobWorkspace(t)
	body := bookJob()
	body["milestones"] = []jobPayload{
		{"title": "联调", "criteria": "可提交和重新加载", "skills": []string{"frontend", "backend"}},
		{"title": "复核", "criteria": "外部复跑", "skills": []string{"testing"}},
	}
	w.job = expect[jobView](t, api(w.h, "POST", "/api/jobs", w.publisher.Token, body), 201)
	w.step(t, w.leader, "claim", jobPayload{"groupId": w.group.ID}, "planning")
	duties := w.duties()
	duties[1]["milestones"] = []int{0, 1}
	duties[1]["duty"] = "负责联调和复跑"
	w.step(t, w.leader, "plan", jobPayload{"members": duties}, "planning")
	w.step(t, w.member, "confirm", nil, "planning")
	w.step(t, w.leader, "confirm", nil, "working")
	w.step(t, w.leader, "contribute", jobProof("实现页面刷新"), "working")
	w.step(t, w.member, "contribute", jobProof("联调 API，附部署日志"), "working")
	w.step(t, w.leader, "deliver", jobRevision(testCommit), "submitted")
	w.step(t, w.publisher, "review", jobAssessment(1, true), "accepted")
	body = matchRequest()
	body["milestones"].([]jobPayload)[1]["skills"] = []string{"backend", "deployment", "testing"}
	got := w.preview(t, w.publisher, body, "实现页面刷新", "附部署日志")
	if got.Leader == nil || !slices.Equal(got.Leader.Skills, []string{"frontend"}) || len(got.Members) != 1 ||
		!slices.Equal(got.Members[0].Skills, []string{"backend", "testing"}) ||
		!slices.Equal(got.Requirements[1].MissingSkills, []string{"deployment"}) {
		t.Fatalf("shared milestone or unrelated free text misattributed: %+v", got)
	}
}
