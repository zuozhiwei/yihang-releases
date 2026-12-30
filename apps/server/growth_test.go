package main

import (
	"strings"
	"testing"
	"time"
)

const (
	privateLeaderWork   = "组长自己的工作证据"
	privateLeaderLink   = "https://github.com/school/books/issues/9518"
	privateRegistration = "仅付款双方可见的线下凭证"
	privateDispute      = "仅付款双方可见的异议说明"
)

// Also inspect fields outside the test DTO. A full team snapshot or payment
// record must never be embedded in one person's profile or in the admin list.
func growthRead[T any](t *testing.T, w *jobWorkspace, viewer loginResult, path string, excluded ...string) T {
	t.Helper()
	res := api(w.h, "GET", path, viewer.Token, nil)
	profile := expect[T](t, res, 200)
	for _, forbidden := range append(excluded, privateRegistration, privateDispute, `"history":`, `"paidAt":`, `"recordedAt":`, `"respondedAt":`, `"attempt":`, `"method":`) {
		if strings.Contains(res.Body.String(), forbidden) {
			t.Fatalf("%s leaked %q to %s", path, forbidden, viewer.User.Username)
		}
	}
	return profile
}

// Decode independently of the server's SQL and response structs.
type growthSummaryView struct {
	ID, Username, LastActivityAt                                                    string
	XP, CompletedCount, ProjectCount, AcceptedCount, ContributionCount, LeaderCount int
	CollaboratorCount, FollowupCount                                                int
	FirstPassCount, RevisedCount, OnTimeCount, MilestoneCount                       int
	EarnedFen, ReceivedFen, PendingFen, DisputedFen                                 int
}

type growthProjectView struct {
	JobID, Title, GroupName, ProjectTitle, Status, Duty, ConfirmedAt, DueAt, UpdatedAt string
	IsLeader, FollowedUp                                                               bool
	Version, ShareFen                                                                  int
	CommitURL, DeliveredAt, AcceptedAt, Feedback, PayoutStatus, ReceivedAt             string
	OnTime                                                                             *bool
	Contribution                                                                       *struct{ Summary, URL, CreatedAt string }
	Milestones                                                                         []struct {
		Title, Feedback, PreviousIssue string
		Passed                         *bool
	}
}

type growthProfileView struct {
	growthSummaryView
	Scope                           string
	Total, TaskCount, PersonalCount int
	Items                           []growthProjectView
	Months                          []struct {
		Month                      string
		AcceptedCount, ReceivedFen int
	}
	Abilities []struct {
		Dimension, Evidence, SubmissionID string
		Level                             *int
	}
	PersonalProjects []struct {
		TaskID, Title, SubmissionID, Status, CreatedAt, CommitURL string
		Attempts                                                  int
	}
}

type growthListView struct {
	Items         []growthSummaryView
	Total         int
	Organizations []struct{ ID, Kind, Title string }
}

func (w *jobWorkspace) ownGrowth(t *testing.T, student loginResult, total int, excluded ...string) growthProfileView {
	t.Helper()
	p := growthRead[growthProfileView](t, w, student, "/api/growth/me", excluded...)
	if p.ID != student.User.ID || p.Username != student.User.Username || p.Scope != "self" ||
		p.Total != total || p.ProjectCount != total || len(p.Items) != total {
		t.Fatalf("unexpected profile for %s, want %d projects: %+v", student.User.Username, total, p)
	}
	return p
}

func TestGrowthConfirmedDutiesOnly(t *testing.T) {
	w := setupJobWorkspace(t)
	expect[organization](t, api(w.h, "POST", "/api/organizations/join", w.outsider.Token, jobPayload{"inviteCode": w.group.InviteCode}), 200)
	w.publish(t)
	w.step(t, w.leader, "claim", jobPayload{"groupId": w.group.ID}, "planning")
	w.step(t, w.leader, "plan", jobPayload{"members": w.duties()}, "planning")
	w.ownGrowth(t, w.member, 0)
	w.ownGrowth(t, w.leader, 0)
	w.step(t, w.member, "confirm", nil, "planning")
	p := w.ownGrowth(t, w.member, 1)
	j := p.Items[0]
	if p.CollaboratorCount != 0 || p.LastActivityAt != j.ConfirmedAt {
		t.Fatal("only the student has confirmed so far")
	}
	if j.JobID != w.job.ID || j.IsLeader || j.Status != "planning" || j.Duty != "API 和测试" || j.ShareFen != 7500 ||
		j.Version != 0 || j.ConfirmedAt == "" || j.Contribution != nil || j.PayoutStatus != "" || p.EarnedFen != 0 || p.PendingFen != 0 ||
		len(j.Milestones) != 1 || j.Milestones[0].Title != "查询接口" || j.Milestones[0].Passed != nil || p.MilestoneCount != 0 {
		t.Fatalf("wrong assignment or unearned credit: %+v", p)
	}
	w.step(t, w.leader, "confirm", nil, "working")
	w.step(t, w.leader, "comment", jobPayload{"message": "明天一起联调"}, "working")
	if q := w.ownGrowth(t, w.member, 1); q.CollaboratorCount != 1 || q.LastActivityAt != j.ConfirmedAt {
		t.Fatal("a partner's confirmation and comment must not mark me active")
	}
	w.step(t, w.member, "contribute", jobProof("旧分工里的贡献"), "working")
	w.ownGrowth(t, w.outsider, 0)
	w.ownGrowth(t, w.publisher, 0)
	if w.ownGrowth(t, w.member, 1).ContributionCount != 1 {
		t.Fatal("confirmed contribution missing")
	}
	revised := w.duties()
	revised[1]["userId"] = w.outsider.User.ID
	w.step(t, w.leader, "plan", jobPayload{"members": revised}, "planning")
	for _, actor := range []loginResult{w.member, w.leader, w.outsider} {
		if q := w.ownGrowth(t, actor, 0, "旧分工里的贡献"); q.CollaboratorCount != 0 || q.LastActivityAt != "" {
			t.Fatal("replanning should discard obsolete confirmed duties and activity")
		}
	}
	w.step(t, w.outsider, "confirm", nil, "planning")
	w.step(t, w.leader, "confirm", nil, "working")
	w.ownGrowth(t, w.member, 0)
	w.ownGrowth(t, w.outsider, 1, "旧分工里的贡献")
	w.step(t, w.leader, "release", jobPayload{"reason": "重新开放"}, "open")
	for _, actor := range []loginResult{w.leader, w.member, w.outsider} {
		p := w.ownGrowth(t, actor, 0, w.job.ID)
		if p.LeaderCount != 0 || p.ContributionCount != 0 || p.CollaboratorCount != 0 || p.LastActivityAt != "" {
			t.Fatalf("released work still counted: %+v", p)
		}
	}
}

func TestGrowthRevisionMilestonesAndReceipts(t *testing.T) {
	w := setupJobWorkspace(t)
	w.begin(t)
	memberProfile := func() growthProfileView {
		t.Helper()
		return w.ownGrowth(t, w.member, 1, privateLeaderWork, privateLeaderLink)
	}
	w.step(t, w.leader, "contribute", jobPayload{"summary": privateLeaderWork, "url": privateLeaderLink}, "working")
	w.step(t, w.member, "contribute", jobProof("第一版检查记录"), "working")
	w.step(t, w.leader, "deliver", jobRevision(testCommit), "submitted")
	p := memberProfile()
	if p.Items[0].Version != 1 || len(p.Items[0].Milestones) != 1 || p.Items[0].Milestones[0].Passed != nil {
		t.Fatal("a submitted milestone must not have a decision")
	}
	assessment := jobAssessment(1, false)
	assessment["checks"].([]jobPayload)[1]["feedback"] = "库存判断会跳过最后一项"
	w.step(t, w.publisher, "review", assessment, "changes_requested")
	p = memberProfile()
	if p.AcceptedCount != 0 || p.RevisedCount != 0 || p.MilestoneCount != 0 || p.EarnedFen != 0 ||
		p.ContributionCount != 1 || len(p.Items[0].Milestones) != 1 || p.Items[0].Milestones[0].Passed == nil ||
		*p.Items[0].Milestones[0].Passed || p.Items[0].Milestones[0].Feedback != "库存判断会跳过最后一项" {
		t.Fatalf("a returned delivery is not an accepted revision: %+v", p)
	}
	leader := w.ownGrowth(t, w.leader, 1, "第一版检查记录")
	if leader.MilestoneCount != 0 || leader.LeaderCount != 1 || !leader.Items[0].IsLeader || len(leader.Items[0].Milestones) != 1 ||
		leader.Items[0].Milestones[0].Passed == nil || !*leader.Items[0].Milestones[0].Passed {
		t.Fatal("one successful check must not count as acceptance of the team delivery")
	}
	w.step(t, w.member, "contribute", jobProof("补齐末项"), "changes_requested")
	w.step(t, w.member, "contribute", jobProof("补齐末项和边界回归"), "changes_requested")
	if after := w.ownGrowth(t, w.leader, 1); after.LastActivityAt != leader.Items[0].DeliveredAt || after.FollowupCount != 0 || after.Items[0].FollowedUp {
		t.Fatal("another person's fixes were incorrectly attributed to the leader")
	}
	if after := memberProfile(); after.FollowupCount != 1 || !after.Items[0].FollowedUp {
		t.Fatal("multiple fixes to one returned job must count once")
	}
	revised := jobRevision(strings.Repeat("b", 40))
	w.step(t, w.leader, "deliver", revised, "submitted")
	if m := memberProfile().Items[0].Milestones; len(m) != 1 || m[0].Passed != nil || m[0].PreviousIssue != "库存判断会跳过最后一项" {
		t.Fatal("a resubmission must not inherit the verdict on the returned version")
	}
	w.step(t, w.publisher, "review", jobAssessment(2, true), "accepted")
	p = memberProfile()
	j := p.Items[0]
	if p.AcceptedCount != 1 || p.FirstPassCount != 0 || p.RevisedCount != 1 || p.ContributionCount != 1 || p.LeaderCount != 0 ||
		p.CollaboratorCount != 1 || p.FollowupCount != 1 || !j.FollowedUp ||
		p.MilestoneCount != 1 || p.OnTimeCount != 1 || p.LastActivityAt == "" || p.XP != 0 || p.CompletedCount != 0 || p.PersonalCount != 0 {
		t.Fatalf("a revision must contribute exactly once and must not affect individual learning: %+v", p)
	}
	if j.Status != "accepted" || j.Version != 2 || j.CommitURL != revised["commitUrl"] || j.AcceptedAt == "" || j.DeliveredAt == "" ||
		j.GroupName != w.group.Title || j.ProjectTitle != w.job.ProjectTitle || j.OnTime == nil || !*j.OnTime || j.Feedback != "已在固定版本复跑" ||
		j.Contribution == nil || j.Contribution.Summary != "补齐末项和边界回归" || j.Contribution.CreatedAt != p.LastActivityAt ||
		len(j.Milestones) != 1 || j.Milestones[0].Passed == nil || !*j.Milestones[0].Passed || j.Milestones[0].Title != "查询接口" ||
		j.Milestones[0].Feedback != "核对无库存时的列表" || j.Milestones[0].PreviousIssue != "库存判断会跳过最后一项" {
		t.Fatalf("wrong accepted snapshot or feedback: %+v", j)
	}

	checkPayment := func(status string, received, disputed int) {
		t.Helper()
		p := memberProfile()
		j := p.Items[0]
		if p.EarnedFen != 7500 || p.ReceivedFen != received || p.PendingFen != 7500-received || p.DisputedFen != disputed ||
			j.PayoutStatus != status || (j.ReceivedAt != "") != (status == "confirmed") {
			t.Fatalf("expected %s with %d received and %d disputed: %+v", status, received, disputed, p)
		}
		if len(p.Months) != 6 {
			t.Fatalf("expected six months, got %+v", p.Months)
		}
		last := p.Months[5]
		if last.AcceptedCount != 1 || last.ReceivedFen != received {
			t.Fatalf("wrong monthly activity for %s: %+v", status, p.Months)
		}
	}
	checkPayment("pending", 0, 0)
	record := paymentFor(w.member, 7500, privateRegistration)
	w.step(t, w.publisher, "record_payment", record, "accepted")
	checkPayment("recorded", 0, 0)
	if memberProfile().LastActivityAt != j.Contribution.CreatedAt {
		t.Fatal("a publisher's payment must not mark a student active")
	}
	w.step(t, w.member, "dispute_payment", jobPayload{"attempt": 1, "reason": privateDispute}, "accepted")
	checkPayment("disputed", 0, 7500)
	disputeAt := w.paymentDetail(t, w.member).payout(t, w.member, 7500, "disputed")[0].RespondedAt
	if memberProfile().LastActivityAt != disputeAt {
		t.Fatal("member's dispute must count as their own activity")
	}
	w.step(t, w.publisher, "record_payment", paymentFor(w.member, 7500, privateRegistration), "accepted")
	checkPayment("recorded", 0, 0)
	if memberProfile().LastActivityAt != disputeAt {
		t.Fatal("a payment correction must not erase the member's most recent response")
	}
	w.step(t, w.member, "confirm_receipt", jobPayload{"attempt": 2, "amountFen": 7500}, "accepted")
	checkPayment("confirmed", 7500, 0)
	if m := memberProfile(); m.LastActivityAt != m.Items[0].ReceivedAt {
		t.Fatal("personal receipt missing from latest activity")
	}
	leader = w.ownGrowth(t, w.leader, 1, "补齐末项和边界回归")
	if leader.LastActivityAt != leader.Items[0].DeliveredAt || leader.FollowupCount != 0 || leader.Items[0].FollowedUp {
		t.Fatal("another member's receipt or fix was counted as the leader's activity")
	}
	if leader.EarnedFen != 7501 || leader.PendingFen != 7501 || leader.ReceivedFen != 0 || leader.DisputedFen != 0 {
		t.Fatalf("team receipt leaked into a different member's earnings: %+v", leader)
	}
	for _, viewer := range []loginResult{w.publisher, w.admin} {
		other := growthRead[growthProfileView](t, w, viewer, "/api/growth/"+w.member.User.ID, privateLeaderWork, privateLeaderLink)
		want := memberProfile().growthSummaryView
		if viewer == w.publisher {
			want.LastActivityAt = j.Contribution.CreatedAt
			if len(other.Items) != 1 || other.Items[0].PayoutStatus != "" || other.Items[0].ReceivedAt != "" {
				t.Fatal("managed profile should show aggregates without receipt details")
			}
		}
		if other.growthSummaryView != want {
			t.Fatalf("wrong summary for %s: %+v", viewer.User.Username, other)
		}
	}
	list := growthRead[growthListView](t, w, w.admin, "/api/admin/growth?q=member", privateLeaderWork, privateLeaderLink, "补齐末项和边界回归")
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0] != memberProfile().growthSummaryView {
		t.Fatalf("list and detail disagree: %+v", list)
	}
}

func TestGrowthMentorScopeAndPagination(t *testing.T) {
	w := setupJobWorkspace(t)
	// The same student collaborates in two groups. A third mentor publishes
	// a job in the first group without belonging to either group.
	mentor := w.outsider
	expect[any](t, api(w.h, "PUT", "/api/admin/users/"+mentor.User.ID+"/role", w.admin.Token, jobPayload{"role": "mentor"}), 204)
	publisherJob, hidden := *w, *w
	publisherJob.publisher = mentor
	hidden.publisher = w.admin
	hidden.leader = account(t, w.h, "other-leader")
	hidden.group = hidden.createTeam(t, "group", "另一个组织内部组", hidden.leader, w.member)
	for _, team := range []*jobWorkspace{w, &publisherJob, &hidden} {
		team.begin(t)
		team.firstTeamDelivery(t)
		team.step(t, team.publisher, "review", jobAssessment(1, true), "accepted")
	}
	hidden.step(t, hidden.publisher, "record_payment", paymentFor(w.member, 7500, privateRegistration), "accepted")
	hidden.step(t, w.member, "confirm_receipt", jobPayload{"amountFen": 7500, "attempt": 1}, "accepted")

	expect[any](t, api(w.h, "PUT", checkURL, w.member.Token, passingReport(t, w.a, "file-workspace")), 204)
	project := sampleSubmission("library-practice", "growth-individual-project", "https://github.com/student/private-project", "")
	project.SelfTest = passingReport(t, w.a, project.TaskID)
	syncPass(t, w.h, w.member.Token, project)
	submitTestProject(t, w.a, w.h, w.member.Token, project)
	project.IdempotencyKey = "growth-individual-project-v2"
	project.CommitSHA = strings.Repeat("a", 40)
	personal := submitTestProject(t, w.a, w.h, w.member.Token, project)
	path := "/api/growth/" + w.member.User.ID
	all := w.ownGrowth(t, w.member, 3)
	if all.FirstPassCount != 3 || all.AcceptedCount != 3 || all.RevisedCount != 0 || all.OnTimeCount != 3 || all.ContributionCount != 3 ||
		all.CollaboratorCount != 2 || all.FollowupCount != 0 || all.LastActivityAt != personal.CreatedAt ||
		all.EarnedFen != 22500 || all.PendingFen != 15000 || all.ReceivedFen != 7500 || all.Items[0].JobID != hidden.job.ID ||
		all.CompletedCount != 1 || all.XP <= 0 || all.TaskCount < all.CompletedCount || len(all.Abilities) != len(dimensions) ||
		all.PersonalCount != 1 || len(all.PersonalProjects) != 1 || all.PersonalProjects[0].SubmissionID != personal.ID ||
		all.PersonalProjects[0].TaskID != project.TaskID || all.PersonalProjects[0].Attempts != 2 ||
		all.PersonalProjects[0].CommitURL != project.Repository+"/commit/"+project.CommitSHA {
		t.Fatalf("wrong team or independent work totals: %+v", all)
	}
	for _, actor := range []loginResult{w.member, w.admin} {
		page := growthRead[growthProfileView](t, w, actor, path+"?limit=1&offset=1")
		if page.Total != 3 || page.growthSummaryView != all.growthSummaryView || len(page.Items) != 1 || page.Items[0].JobID != publisherJob.job.ID ||
			(actor == w.admin && page.Scope != "admin") || len(page.PersonalProjects) != 1 {
			t.Fatalf("paging lost other projects or income for %s: %+v", actor.User.Username, page)
		}
	}
	managed := func(viewer loginResult, count int) growthProfileView {
		t.Helper()
		p := growthRead[growthProfileView](t, w, viewer, path, hidden.group.Title, hidden.job.ID, personal.ID, project.Repository)
		if p.Scope != "managed" || p.Total != count || len(p.Items) != count || p.AcceptedCount != count ||
			p.CollaboratorCount != 1 ||
			p.ProjectCount != count || p.EarnedFen != 7500*count || p.ReceivedFen != 0 || p.PendingFen != 7500*count ||
			p.PersonalCount != 0 || len(p.PersonalProjects) != 0 || len(p.Months) != 6 || p.Months[5].ReceivedFen != 0 ||
			p.Months[5].AcceptedCount != count {
			t.Fatalf("excessive or insufficient access for %s: %+v", viewer.User.Username, p)
		}
		return p
	}
	managed(w.publisher, 2) // organization owner, no mentor relationship
	expect[failure](t, api(w.h, "GET", path, w.leader.Token, nil), 403)
	expect[failure](t, api(w.h, "GET", path, mentor.Token, nil), 403)
	addMentorTestXP(t, w.a, mentor.User.ID, 1000)
	expect[mentorRelation](t, api(w.h, "POST", "/api/mentors", w.member.Token, jobPayload{"username": mentor.User.Username}), 201)
	expect[failure](t, api(w.h, "GET", path, mentor.Token, nil), 403)
	relation := "/api/mentors/" + w.member.User.ID
	expect[any](t, api(w.h, "PATCH", relation, mentor.Token, jobPayload{"status": "confirmed"}), 200)
	if managed(mentor, 1).Items[0].JobID != publisherJob.job.ID {
		t.Fatal("mentor must see only their own publication before joining a group")
	}
	expect[organization](t, api(w.h, "POST", "/api/organizations/join", mentor.Token, jobPayload{"inviteCode": w.group.InviteCode}), 200)
	managed(mentor, 2)
	// Removing teaching privileges keeps the pair connected but immediately
	// removes access to team projects, even in a shared group.
	expect[any](t, api(w.h, "PUT", "/api/admin/users/"+mentor.User.ID+"/role", w.admin.Token, jobPayload{"role": "student"}), 204)
	peer := growthRead[growthProfileView](t, w, mentor, path, hidden.group.Title, w.group.ID, publisherJob.job.ID, personal.ID, project.Repository)
	if peer.Scope != "peer" || peer.CompletedCount != all.CompletedCount || peer.XP != all.XP ||
		peer.LastActivityAt != "" || len(peer.Months)+len(peer.Items)+len(peer.PersonalProjects) != 0 ||
		peer.ProjectCount+peer.PersonalCount+peer.EarnedFen+peer.ReceivedFen+peer.PendingFen+peer.DisputedFen != 0 {
		t.Fatalf("ordinary mentor should see learning only: %+v", peer)
	}
	expect[any](t, api(w.h, "PATCH", relation, mentor.Token, jobPayload{"status": "ended"}), 200)
	expect[failure](t, api(w.h, "GET", path, mentor.Token, nil), 403)
}

func TestGrowthStudentDirectory(t *testing.T) {
	w := setupJobWorkspace(t)
	guest := expect[loginResult](t, api(w.h, "POST", "/api/auth/guest", "", nil), 201)
	path := "/api/admin/growth"
	expect[failure](t, api(w.h, "GET", "/api/growth/me", "", nil), 401)
	expect[failure](t, api(w.h, "GET", "/api/growth/me", guest.Token, nil), 403)
	expect[failure](t, api(w.h, "GET", "/api/growth/"+w.member.User.ID, w.outsider.Token, nil), 403)
	for _, actor := range []loginResult{w.publisher, w.member, guest} {
		expect[failure](t, api(w.h, "GET", path, actor.Token, nil), 403)
	}
	get := func(query string, total, size int) growthListView {
		t.Helper()
		list := growthRead[growthListView](t, w, w.admin, path+query, w.group.InviteCode)
		if list.Total != total || len(list.Items) != size {
			t.Fatalf("%s: expected %d matching students and %d items, got %+v", query, total, size, list)
		}
		return list
	}
	all := get("", 3, 3)
	if len(all.Organizations) != 1 || all.Organizations[0].ID != w.group.ID || all.Organizations[0].Kind != "group" || all.Organizations[0].Title != w.group.Title {
		t.Fatalf("unexpected filter options: %+v", all.Organizations)
	}
	group := "?organizationId=" + w.group.ID
	get(group, 2, 2)
	get("?q=publisher", 0, 0)
	get("?q=_", 0, 0)
	get("?q=%25", 0, 0)
	get("?q=TEAM-", 2, 2)
	get(group+"&q=another-team", 0, 0)
	if get(group+"&q=member", 1, 1).Items[0].ID != w.member.User.ID {
		t.Fatal("combined student and team filters returned the wrong person")
	}
	if get("?q=team-&limit=1&offset=0", 2, 1).Items[0].ID == get("?q=team-&limit=1&offset=1", 2, 1).Items[0].ID {
		t.Fatal("same student on both pages")
	}
	get(group+"&limit=1&offset=2", 2, 0)
}

func TestGrowthShanghaiCalendar(t *testing.T) {
	w := setupJobWorkspace(t)
	w.begin(t)
	w.firstTeamDelivery(t)
	w.step(t, w.publisher, "review", jobAssessment(1, true), "accepted")
	w.step(t, w.publisher, "record_payment", paymentFor(w.member, 7500, ""), "accepted")
	w.step(t, w.member, "confirm_receipt", jobPayload{"amountFen": 7500, "attempt": 1}, "accepted")

	// Move the fixture's dates back to simulate a late delivery accepted just
	// after midnight in Shanghai and a receipt in a different calendar month.
	zone := time.FixedZone("UTC+8", 8*60*60)
	now := time.Now().In(zone)
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, zone)
	accepted := start.AddDate(0, -3, 0).Add(time.Minute)
	received := start.AddDate(0, -1, 0).Add(time.Minute)
	for query, when := range map[string]time.Time{
		"UPDATE team_jobs SET terms=json_set(terms,'$.dueAt',?) WHERE id=?":                     accepted.Add(-2 * time.Hour),
		"UPDATE team_deliveries SET snapshot=json_set(snapshot,'$.createdAt',?) WHERE job_id=?": accepted.Add(-time.Hour),
		"UPDATE team_reviews SET review=json_set(review,'$.createdAt',?) WHERE job_id=?":        accepted,
		"UPDATE team_receipts SET responded_at=? WHERE job_id=?":                                received,
	} {
		if _, err := w.a.db.Exec(query, when.UTC().Format(time.RFC3339), w.job.ID); err != nil {
			t.Fatal(err)
		}
	}
	p := w.ownGrowth(t, w.member, 1)
	if len(p.Months) != 6 || p.OnTimeCount != 0 || p.Items[0].OnTime == nil || *p.Items[0].OnTime {
		t.Fatalf("incorrect period or late delivery flag: %+v", p)
	}
	acceptedCounts := []int{0, 0, 1, 0, 0, 0}
	receipts := []int{0, 0, 0, 0, 7500, 0}
	for i, month := range p.Months {
		want := start.AddDate(0, i-5, 0).Format("2006-01")
		if month.Month != want || month.AcceptedCount != acceptedCounts[i] || month.ReceivedFen != receipts[i] {
			t.Fatalf("wrong month at %s: %+v", want, p.Months)
		}
	}
}

func TestGrowthRatingEvidenceIsPrivate(t *testing.T) {
	w := setupJobWorkspace(t)
	// The existing test transport provides GitHub metadata but not OAuth.
	if _, err := w.a.db.Exec("UPDATE users SET github_id=313,github_login='student' WHERE id=?", w.member.User.ID); err != nil {
		t.Fatal(err)
	}
	input := sampleSubmission("library-rating", "growth-rating-work", "https://github.com/student/rated-library", "")
	sub := submitTestProject(t, w.a, w.h, w.member.Token, input)
	round := expect[rating](t, api(w.h, "POST", "/api/ratings", w.member.Token, jobPayload{"submissionId": sub.ID}), 201)
	reviewers := []loginResult{w.leader, w.outsider, w.admin}
	ids := []string{}
	for _, r := range reviewers {
		ids = append(ids, r.User.ID)
		expect[any](t, api(w.h, "PUT", "/api/admin/users/"+r.User.ID+"/qualifications", w.admin.Token, jobPayload{"dimensions": dimensions}), 204)
	}
	ratingPath := "/api/admin/ratings/" + round.ID
	expect[rating](t, api(w.h, "POST", ratingPath+"/assign", w.admin.Token, jobPayload{"reviewerIds": ids}), 200)
	task, err := w.a.courses.Snapshot(t.Context(), input.TaskID, 1)
	if err != nil {
		t.Fatal(err)
	}
	const personalEvidence = "个人评审记录与项目内部链接"
	score := scoreInput{Evidence: "按固定版本复跑"}
	level := 1
	for _, d := range task.Rubric {
		score.Scores = append(score.Scores, dimensionScore{Dimension: d.ID, Conclusion: "passed", Level: &level, RequiredMet: true, Evidence: personalEvidence})
	}
	for i, r := range reviewers {
		expect[rating](t, api(w.h, "POST", "/api/ratings/"+round.ID+"/score", r.Token, score), 200)
		if i < 2 {
			w.ownGrowth(t, w.member, 0, personalEvidence)
		}
	}
	path := "/api/growth/" + w.member.User.ID
	for _, actor := range []loginResult{w.member, w.admin} {
		p := growthRead[growthProfileView](t, w, actor, path)
		found := false
		for _, ability := range p.Abilities {
			if ability.Dimension == "frontend" && ability.Level != nil && *ability.Level == 1 && ability.SubmissionID == sub.ID && strings.Contains(ability.Evidence, personalEvidence) {
				found = true
			}
		}
		if !found {
			t.Fatalf("effective ability missing for %s: %+v", actor.User.Username, p.Abilities)
		}
	}
	managed := growthRead[growthProfileView](t, w, w.publisher, path, personalEvidence, sub.ID, input.Repository)
	if managed.LastActivityAt != "" {
		t.Fatalf("managed profile leaked the private submission time: %s", managed.LastActivityAt)
	}
	expect[any](t, api(w.h, "POST", ratingPath+"/revoke", w.admin.Token, jobPayload{"dimension": "frontend", "reason": "需要重新评估"}), 204)
	for _, a := range w.ownGrowth(t, w.member, 0).Abilities {
		if a.Dimension == "frontend" && (a.Level != nil || a.Evidence != "" || a.SubmissionID != "") {
			t.Fatal("revoked ability is still displayed")
		}
	}
}
