package main

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// Build eligibility through two real accepted projects. The third student
// either belongs to the same group or has only worked in a separate one.
func setupJobInvites(t *testing.T, separate bool) *jobWorkspace {
	t.Helper()
	w := setupJobWorkspace(t)
	other := *w
	other.member = w.outsider
	if separate {
		other.group = other.createTeam(t, "group", "第二个开发组", w.leader, other.member)
	} else {
		expect[organization](t, api(w.h, "POST", "/api/organizations/join", w.outsider.Token, jobPayload{"inviteCode": w.group.InviteCode}), 200)
	}
	for _, team := range []*jobWorkspace{w, &other} {
		team.beginSkilledJob(t)
		team.firstTeamDelivery(t)
		team.step(t, team.publisher, "review", jobAssessment(1, true), "accepted")
	}
	return w
}

func (w *jobWorkspace) checkJobNotice(t *testing.T, viewer loginResult, want bool) {
	t.Helper()
	items := expect[struct{ Items []notification }](t, api(w.h, "GET", "/api/notifications?limit=100", viewer.Token, nil), 200).Items
	found := slices.ContainsFunc(items, func(n notification) bool { return n.JobID == w.job.ID && n.Kind == "job" })
	if found != want {
		t.Fatalf("job notification for %s: got %v, want %v", viewer.User.Username, found, want)
	}
}

func TestJobInviteLegacyOpenClaim(t *testing.T) {
	w := setupJobWorkspace(t)
	// A public job without a preference still works without any previous
	// accepted work. Reopening it must preserve ordinary public claims.
	w.begin(t)
	w.step(t, w.publisher, "release", jobPayload{"reason": "换组重做"}, "open")
	team := w.createTeam(t, "group", "公开认领组", w.outsider, w.member)
	w.step(t, w.outsider, "claim", jobPayload{"groupId": team.ID}, "planning")
	duties := w.duties()
	duties[0]["userId"] = w.outsider.User.ID
	w.step(t, w.outsider, "plan", jobPayload{"members": duties}, "planning")
	w.step(t, w.member, "confirm", nil, "planning")
	w.step(t, w.outsider, "confirm", nil, "working")
	if w.job.GroupID != team.ID || w.job.LeaderID != w.outsider.User.ID || w.job.ConfirmedCount != 2 {
		t.Fatalf("legacy open claim regressed: %+v", w.job)
	}
}

// Read the public contract independently of the storage model.
type inviteWire struct {
	ID, UserID, Username, Role, Status, InvitedAt, RespondedAt string
	Backup                                                     bool
}
type inviteJobView struct {
	jobView
	Recruiting  bool
	Recruitment *struct {
		Status, GroupID, GroupTitle                            string
		NewGroup, LeaderVacant                                 bool
		TeamSize, AcceptedCount, PendingCount, MemberVacancies int
		Invites                                                []inviteWire
	}
}

func (v inviteJobView) invitation(t *testing.T, who loginResult, status string) string {
	t.Helper()
	if v.Recruitment == nil {
		t.Fatal("missing recruitment")
	}
	for _, item := range v.Recruitment.Invites {
		if item.UserID == who.User.ID {
			if item.ID == "" || item.Username != who.User.Username || item.Status != status ||
				status == "queued" && (!item.Backup || item.InvitedAt != "") ||
				status == "pending" && item.InvitedAt == "" ||
				(status == "accepted" || status == "declined") && item.RespondedAt == "" {
				t.Fatalf("expected %s invitation for %s, got %+v", status, who.User.Username, item)
			}
			return item.ID
		}
	}
	t.Fatalf("missing %s invitation for %s", status, who.User.Username)
	return ""
}

func (w *jobWorkspace) inviteDetail(t *testing.T, who loginResult, hidden ...string) inviteJobView {
	t.Helper()
	res := api(w.h, "GET", w.path(), who.Token, nil)
	detail := expect[inviteJobView](t, res, 200)
	for _, token := range hidden {
		if strings.Contains(res.Body.String(), token) {
			t.Fatalf("job detail leaked %q to %s", token, who.User.Username)
		}
	}
	return detail
}

func (w *jobWorkspace) inviteUpdate(t *testing.T, actor loginResult, action string, body jobPayload) inviteJobView {
	t.Helper()
	next := expect[inviteJobView](t, w.post(actor, action, body), 200)
	if next.ID != w.job.ID || next.Revision <= w.job.Revision || next.Status != "open" || next.GroupID != "" {
		t.Fatalf("invitation should update the revision without claiming the job: %+v", next)
	}
	w.job = next.jobView
	return next
}

func (w *jobWorkspace) checkInvitedScope(t *testing.T, visible ...loginResult) {
	t.Helper()
	for _, actor := range []loginResult{w.admin, w.publisher, w.leader, w.member, w.outsider} {
		list := expect[struct {
			Total int
			Items []inviteJobView
		}](t, api(w.h, "GET", "/api/jobs?scope=invited", actor.Token, nil), 200)
		if slices.Contains(visible, actor) {
			if list.Total != 1 || len(list.Items) != 1 || list.Items[0].ID != w.job.ID || !list.Items[0].Recruiting || list.Items[0].Recruitment != nil {
				t.Fatalf("bad invited summary for %s: %+v", actor.User.Username, list)
			}
		} else if list.Total != 0 || len(list.Items) != 0 {
			t.Fatalf("inactive or unrelated invite for %s: %+v", actor.User.Username, list)
		}
	}
}

func inviteChoice(who loginResult, role string, backup bool) jobPayload {
	return jobPayload{"userId": who.User.ID, "role": role, "backup": backup}
}

func (w *jobWorkspace) primaryPicks() []jobPayload {
	return []jobPayload{inviteChoice(w.leader, "leader", false), inviteChoice(w.member, "member", false)}
}

func TestJobInviteQueuePrivacyAndRosterLock(t *testing.T) {
	w := setupJobInvites(t, false)
	w.publish(t)
	picks := append(w.primaryPicks(), inviteChoice(w.outsider, "member", true))
	start := jobPayload{"groupId": w.group.ID, "picks": picks}
	for _, viewer := range []loginResult{w.leader, w.member, w.admin} {
		w.reject(t, viewer, "invite_start", start, 403)
	}
	offer := w.inviteUpdate(t, w.publisher, "invite_start", start)
	rec := offer.Recruitment
	if !offer.Recruiting || rec == nil || rec.NewGroup || rec.GroupID != w.group.ID || rec.GroupTitle != w.group.Title ||
		rec.Status != "inviting" || rec.TeamSize != 2 || rec.PendingCount != 2 || rec.AcceptedCount != 0 || len(rec.Invites) != 3 {
		t.Fatalf("wrong initial recruitment: %+v", rec)
	}
	leaderID := offer.invitation(t, w.leader, "pending")
	memberID := offer.invitation(t, w.member, "pending")
	reserveID := offer.invitation(t, w.outsider, "queued")
	w.checkInvitedScope(t, w.leader, w.member)
	w.checkJobNotice(t, w.leader, true)
	w.checkJobNotice(t, w.member, true)
	w.checkJobNotice(t, w.outsider, false)
	if w.inviteDetail(t, w.outsider, leaderID, memberID, reserveID).Recruitment != nil {
		t.Fatal("queued student has not yet been invited")
	}
	// Public readers, uninvited administrators and invitees cannot enumerate
	// other invitations through the public timeline or a direct job URL.
	other := account(t, w.h, "not-invited")
	for _, actor := range []loginResult{w.admin, other} {
		view := w.inviteDetail(t, actor, leaderID, memberID, reserveID, w.group.InviteCode, w.member.User.Username, w.outsider.User.Username)
		if view.Recruitment != nil || !view.Recruiting {
			t.Fatal("private roster leaked or public claim still available")
		}
	}
	personal := w.inviteDetail(t, w.member, leaderID, reserveID, w.outsider.User.Username, w.leader.User.Username)
	if personal.invitation(t, w.member, "pending") != memberID || len(personal.Recruitment.Invites) != 1 ||
		!slices.Contains(personal.Actions, "invite_accept") || !slices.Contains(personal.Actions, "invite_decline") {
		t.Fatal("missing personal response actions")
	}
	w.reject(t, w.leader, "claim", jobPayload{"groupId": w.group.ID}, 403, 409)
	w.reject(t, w.publisher, "invite_confirm", nil, 403, 409)
	w.reject(t, w.member, "invite_accept", jobPayload{"inviteId": leaderID}, 403, 409)
	w.reject(t, w.member, "invite_accept", jobPayload{"inviteId": memberID, "revision": offer.Revision + 1}, 409)
	w.reject(t, w.member, "invite_accept", jobPayload{"inviteId": memberID, "userId": w.leader.User.ID}, 400)
	w.reject(t, w.outsider, "invite_accept", jobPayload{"inviteId": reserveID}, 403, 409)
	w.reject(t, w.admin, "invite_cancel", nil, 403)
	w.inviteUpdate(t, w.leader, "invite_accept", jobPayload{"inviteId": leaderID})
	w.inviteUpdate(t, w.member, "invite_decline", jobPayload{"inviteId": memberID})
	current := w.inviteDetail(t, w.publisher)
	current.invitation(t, w.member, "declined")
	if current.invitation(t, w.outsider, "pending") != reserveID || current.Recruitment.PendingCount != 1 || current.Recruitment.AcceptedCount != 1 || current.Recruitment.MemberVacancies != 0 {
		t.Fatalf("backup did not fill a single vacancy: %+v", current.Recruitment)
	}
	w.checkInvitedScope(t, w.leader, w.outsider)
	w.checkJobNotice(t, w.outsider, true)
	w.checkJobNotice(t, w.publisher, true)
	w.inviteDetail(t, w.leader, memberID, reserveID, w.member.User.Username)
	w.reject(t, w.member, "invite_accept", jobPayload{"inviteId": memberID}, 403, 409)
	w.inviteUpdate(t, w.outsider, "invite_accept", jobPayload{"inviteId": reserveID})
	w.reject(t, w.leader, "invite_confirm", nil, 403)
	w.inviteUpdate(t, w.publisher, "invite_confirm", nil)
	confirmed := w.inviteDetail(t, w.leader, memberID, w.member.User.Username)
	if confirmed.Recruitment == nil || confirmed.Recruitment.Status != "confirmed" || len(confirmed.Recruitment.Invites) != 2 ||
		!slices.Contains(confirmed.Actions, "claim") {
		t.Fatalf("wrong confirmed view: %+v", confirmed)
	}
	confirmed.invitation(t, w.outsider, "accepted")
	w.checkInvitedScope(t, w.leader, w.outsider)
	w.reject(t, w.outsider, "invite_decline", jobPayload{"inviteId": reserveID}, 403, 409)
	w.reject(t, w.outsider, "claim", jobPayload{"groupId": w.group.ID}, 403, 409)
	w.reject(t, w.leader, "claim", jobPayload{"groupId": "another-group"}, 400, 403, 409)
	w.step(t, w.leader, "claim", jobPayload{"groupId": w.group.ID}, "planning")
	claimed := w.inviteDetail(t, w.leader, memberID)
	if claimed.Recruiting || claimed.Recruitment == nil || claimed.Recruitment.Status != "claimed" ||
		len(claimed.Recruitment.Invites) != 2 || claimed.ConfirmedCount != 0 {
		t.Fatalf("claim did not preserve the roster or preconfirmed duties: %+v", claimed)
	}
	w.checkInvitedScope(t)
	w.checkJobNotice(t, w.member, false)
	w.checkJobNotice(t, w.outsider, true)
	// The rejected member still belongs to this organization. Ordinary
	// membership must not let the leader substitute them into a locked slot.
	w.reject(t, w.leader, "plan", jobPayload{"members": w.duties()}, 400, 403, 409)
	duties := w.duties()
	duties[1]["userId"] = w.outsider.User.ID
	w.step(t, w.leader, "plan", jobPayload{"members": duties}, "planning")
	w.reject(t, w.member, "confirm", nil, 403)
	w.step(t, w.leader, "confirm", nil, "planning")
	w.step(t, w.outsider, "confirm", nil, "working")
	w.reject(t, w.leader, "plan", jobPayload{"members": w.duties()}, 400, 403, 409)
	w.member = w.outsider
	w.firstTeamDelivery(t)
	w.step(t, w.publisher, "review", jobAssessment(1, true), "accepted")
	w.paymentDetail(t, w.publisher).payout(t, w.outsider, 7500, "pending")
}

func TestJobInviteConcurrentRepliesAndProjectClaim(t *testing.T) {
	w := setupJobInvites(t, true)
	w.publish(t)
	const title = "跨组开发小队"
	picks := append(w.primaryPicks(), inviteChoice(w.outsider, "member", false))
	offer := w.inviteUpdate(t, w.publisher, "invite_start", jobPayload{"newGroupTitle": title, "picks": picks})
	if offer.Recruitment == nil || !offer.Recruitment.NewGroup || offer.Recruitment.GroupID != "" || offer.Recruitment.GroupTitle != title {
		t.Fatalf("premature or incorrect group proposal: %+v", offer.Recruitment)
	}
	assertRows(t, w.a.db, "SELECT count(*) FROM organizations", 2)
	// Three clients saw the same revision. Each reply is bound to its own
	// invitation, so a concurrent reply by someone else must not block it.
	replies := make(chan *httptest.ResponseRecorder, 3)
	for _, actor := range []loginResult{w.leader, w.member, w.outsider} {
		invite := offer.invitation(t, actor, "pending")
		go func() { replies <- w.post(actor, "invite_accept", jobPayload{"inviteId": invite}) }()
	}
	for range 3 {
		result := expect[inviteJobView](t, <-replies, 200)
		if result.Recruitment == nil || len(result.Recruitment.Invites) != 1 {
			t.Fatal("acceptance response returned the full roster")
		}
	}
	accepted := w.inviteDetail(t, w.publisher)
	if accepted.Recruitment == nil || accepted.Recruitment.AcceptedCount != 3 || accepted.Recruitment.PendingCount != 0 ||
		accepted.Revision != offer.Revision+3 {
		t.Fatalf("lost concurrent replies: %+v", accepted)
	}
	w.reject(t, w.publisher, "invite_confirm", nil, 409) // publisher's view is stale
	w.job = accepted.jobView
	w.reject(t, w.member, "invite_accept", jobPayload{"inviteId": offer.invitation(t, w.member, "pending")}, 403, 409)
	w.inviteUpdate(t, w.publisher, "invite_confirm", nil)
	w.checkInvitedScope(t, w.leader, w.member, w.outsider)
	w.reject(t, w.leader, "claim", jobPayload{"groupId": w.group.ID}, 400, 403, 409)
	// A stale approval cannot enroll someone whose platform role changed.
	roles := "/api/admin/users/" + w.member.User.ID + "/role"
	expect[any](t, api(w.h, "PUT", roles, w.admin.Token, jobPayload{"role": "mentor"}), 204)
	w.reject(t, w.leader, "claim", jobPayload{"groupId": ""}, 403, 409)
	expect[any](t, api(w.h, "PUT", roles, w.admin.Token, jobPayload{"role": "student"}), 204)
	assertRows(t, w.a.db, "SELECT count(*) FROM organizations", 2)
	for range 2 {
		go func() { replies <- w.post(w.leader, "claim", jobPayload{"groupId": ""}) }()
	}
	first, second := <-replies, <-replies
	if first.Code != 200 {
		first, second = second, first
	}
	claimed := expect[inviteJobView](t, first, 200)
	expect[failure](t, second, 409)
	if claimed.Status != "planning" || claimed.GroupID == "" || claimed.GroupID == w.group.ID ||
		claimed.LeaderID != w.leader.User.ID || claimed.Recruitment == nil || claimed.Recruitment.GroupID != claimed.GroupID {
		t.Fatalf("claim failed to create the project group: %+v", claimed)
	}
	w.job = claimed.jobView
	assertRows(t, w.a.db, "SELECT count(*) FROM organizations", 3)
	roster := expect[struct {
		organization
		Members []membership
	}](t, api(w.h, "GET", "/api/organizations/"+claimed.GroupID, w.publisher.Token, nil), 200)
	if roster.OwnerID != w.publisher.User.ID || roster.Title != title || roster.Kind != "group" || len(roster.Members) != 4 {
		t.Fatalf("unexpected new group: %+v", roster)
	}
	expected := map[string]string{w.publisher.User.ID: "owner", w.leader.User.ID: "leader", w.member.User.ID: "member", w.outsider.User.ID: "member"}
	for _, m := range roster.Members {
		if m.Role != expected[m.UserID] {
			t.Fatalf("wrong position in new group: %+v", m)
		}
		delete(expected, m.UserID)
	}
	if len(expected) != 0 {
		t.Fatal("new roster missing accepted members")
	}
	for _, actor := range []loginResult{w.member, w.outsider} {
		list := expect[struct{ Items []organization }](t, api(w.h, "GET", "/api/organizations", actor.Token, nil), 200)
		if len(list.Items) != 2 {
			t.Fatal("joining the project group modified prior memberships")
		}
	}
	w.checkInvitedScope(t)
	w.reject(t, w.leader, "plan", jobPayload{"members": w.duties()}, 400, 403, 409) // omitted third member
	w.step(t, w.publisher, "release", jobPayload{"reason": "项目范围有变"}, "open")
	if view := w.inviteDetail(t, w.publisher); view.Recruitment != nil || view.Recruiting {
		t.Fatal("released project retains a locked roster")
	}
	w.step(t, w.leader, "claim", jobPayload{"groupId": w.group.ID}, "planning")
	w.step(t, w.leader, "plan", jobPayload{"members": w.duties()}, "planning")
}

func TestJobInviteVacancyAndCancel(t *testing.T) {
	w := setupJobInvites(t, false)
	w.publish(t)
	start := jobPayload{"groupId": w.group.ID, "picks": w.primaryPicks()}
	round := w.inviteUpdate(t, w.publisher, "invite_start", start)
	leaderID := round.invitation(t, w.leader, "pending")
	memberID := round.invitation(t, w.member, "pending")
	add := jobPayload{"userId": w.outsider.User.ID, "role": "member"}
	w.reject(t, w.publisher, "invite_add", add, 400, 403, 409)
	w.reject(t, w.leader, "invite_remove", jobPayload{"inviteId": memberID}, 403)
	removed := w.inviteUpdate(t, w.publisher, "invite_remove", jobPayload{"inviteId": memberID})
	removed.invitation(t, w.member, "removed")
	if removed.Recruitment.MemberVacancies != 1 || removed.Recruitment.LeaderVacant {
		t.Fatalf("unexpected vacancy: %+v", removed.Recruitment)
	}
	w.checkInvitedScope(t, w.leader)
	w.reject(t, w.member, "invite_accept", jobPayload{"inviteId": memberID}, 403, 409)
	w.reject(t, w.publisher, "invite_add", jobPayload{"userId": w.member.User.ID, "role": "member"}, 400, 403, 409)
	added := w.inviteUpdate(t, w.publisher, "invite_add", add)
	replacementID := added.invitation(t, w.outsider, "pending")
	w.reject(t, w.outsider, "invite_accept", jobPayload{"inviteId": replacementID, "revision": round.Revision}, 409)
	w.inviteUpdate(t, w.outsider, "invite_accept", jobPayload{"inviteId": replacementID})
	w.inviteUpdate(t, w.outsider, "invite_decline", jobPayload{"inviteId": replacementID})
	w.reject(t, w.publisher, "invite_add", add, 400, 403, 409)
	w.inviteUpdate(t, w.publisher, "invite_cancel", nil)
	w.checkInvitedScope(t)
	for _, actor := range []loginResult{w.member, w.leader, w.outsider} {
		w.checkJobNotice(t, actor, false)
	}
	// Old IDs cannot be replayed against the same user in the next round,
	// even with the new revision or with an earlier valid revision.
	second := w.inviteUpdate(t, w.publisher, "invite_start", start)
	newLeader := second.invitation(t, w.leader, "pending")
	if leaderID == newLeader {
		t.Fatal("invitation identifier reused")
	}
	w.reject(t, w.leader, "invite_accept", jobPayload{"inviteId": leaderID}, 403, 409)
	w.reject(t, w.leader, "invite_accept", jobPayload{"inviteId": newLeader, "revision": round.Revision}, 409)
	w.inviteUpdate(t, w.leader, "invite_accept", jobPayload{"inviteId": newLeader})
	w.inviteUpdate(t, w.member, "invite_accept", jobPayload{"inviteId": second.invitation(t, w.member, "pending")})
	w.inviteUpdate(t, w.publisher, "invite_confirm", nil)
	cancelled := w.inviteUpdate(t, w.publisher, "invite_cancel", nil)
	if cancelled.Recruiting || cancelled.Recruitment != nil {
		t.Fatal("cancel did not restore an ordinary listing")
	}
	w.checkInvitedScope(t)
	w.step(t, w.leader, "claim", jobPayload{"groupId": w.group.ID}, "planning")
	duties := w.duties()
	duties[1]["userId"] = w.outsider.User.ID
	w.step(t, w.leader, "plan", jobPayload{"members": duties}, "planning")
}

func TestJobInviteValidationAndVisibility(t *testing.T) {
	w := setupJobInvites(t, true)
	novice := account(t, w.h, "novice")
	expect[organization](t, api(w.h, "POST", "/api/organizations/join", novice.Token, jobPayload{"inviteCode": w.group.InviteCode}), 200)
	class := w.createTeam(t, "class", "课堂", w.leader, w.member)
	other := *w
	other.publisher = w.admin
	foreign := other.createTeam(t, "group", "其他师父的组", w.leader, w.member)
	w.publish(t)
	before := w.matchState(t)
	for _, body := range []jobPayload{
		{"picks": w.primaryPicks()},
		{"groupId": w.group.ID, "newGroupTitle": "不能同时选择", "picks": w.primaryPicks()},
		{"newGroupTitle": strings.Repeat("字", 61), "picks": w.primaryPicks()},
		{"groupId": class.ID, "picks": w.primaryPicks()},
		{"groupId": foreign.ID, "picks": w.primaryPicks()},
		{"groupId": w.group.ID, "picks": w.primaryPicks()[:1]},
		{"groupId": w.group.ID, "picks": append(w.primaryPicks(), inviteChoice(w.member, "member", true))},
		{"groupId": w.group.ID, "picks": append(w.primaryPicks(), inviteChoice(w.outsider, "member", true))},
		{"groupId": w.group.ID, "picks": []jobPayload{inviteChoice(w.member, "leader", false), inviteChoice(w.leader, "member", false)}},
		{"newGroupTitle": "测试", "picks": []jobPayload{inviteChoice(w.leader, "leader", false), inviteChoice(novice, "member", false)}},
		{"newGroupTitle": "测试", "picks": []jobPayload{inviteChoice(w.leader, "leader", false), inviteChoice(w.publisher, "member", false)}},
		{"newGroupTitle": "测试", "picks": []jobPayload{inviteChoice(w.leader, "member", false), inviteChoice(w.member, "member", false)}},
	} {
		w.reject(t, w.publisher, "invite_start", body, 400, 403, 409)
	}
	if w.matchState(t) != before {
		t.Fatal("invalid invitations changed job, membership or notification state")
	}
	w.checkInvitedScope(t)
	// A successful but unrelated project is not matching evidence.
	unrelated := bookJob()
	unrelated["milestones"] = []jobPayload{{"title": "数据表", "criteria": "索引可用", "skills": []string{"database"}}}
	w.job = expect[jobView](t, api(w.h, "POST", "/api/jobs", w.publisher.Token, unrelated), 201)
	w.reject(t, w.publisher, "invite_start", jobPayload{"groupId": w.group.ID, "picks": w.primaryPicks()}, 400, 403, 409)
}

func TestJobInviteLeaderBackupAndTakeover(t *testing.T) {
	w := setupJobInvites(t, false)
	setRole := func(actor loginResult, role string) {
		t.Helper()
		expect[any](t, api(w.h, "PUT", "/api/organizations/"+w.group.ID+"/members/"+actor.User.ID, w.publisher.Token, jobPayload{"role": role}), 204)
	}
	setRole(w.outsider, "leader")
	w.publish(t)
	picks := append(w.primaryPicks(), inviteChoice(w.outsider, "leader", true))
	start := jobPayload{"groupId": w.group.ID, "picks": picks}
	offer := w.inviteUpdate(t, w.publisher, "invite_start", start)
	// A vacant member slot must not promote a queued leader.
	removed := w.inviteUpdate(t, w.publisher, "invite_remove", jobPayload{"inviteId": offer.invitation(t, w.member, "pending")})
	removed.invitation(t, w.outsider, "queued")
	if removed.Recruitment.MemberVacancies != 1 {
		t.Fatal("a leader backup wrongly filled the member vacancy")
	}
	w.inviteUpdate(t, w.publisher, "invite_cancel", nil)
	offer = w.inviteUpdate(t, w.publisher, "invite_start", start)
	w.inviteUpdate(t, w.leader, "invite_decline", jobPayload{"inviteId": offer.invitation(t, w.leader, "pending")})
	promoted := w.inviteDetail(t, w.publisher)
	newLeader := promoted.invitation(t, w.outsider, "pending")
	w.reject(t, w.outsider, "invite_accept", jobPayload{"inviteId": newLeader, "revision": offer.Revision}, 409)
	w.inviteUpdate(t, w.outsider, "invite_accept", jobPayload{"inviteId": newLeader})
	w.inviteUpdate(t, w.member, "invite_accept", jobPayload{"inviteId": offer.invitation(t, w.member, "pending")})
	w.inviteUpdate(t, w.publisher, "invite_confirm", nil)
	claim := jobPayload{"groupId": w.group.ID}
	w.reject(t, w.leader, "claim", claim, 403, 409)
	setRole(w.outsider, "member")
	w.reject(t, w.outsider, "claim", claim, 400, 403, 409)
	setRole(w.outsider, "leader")
	w.step(t, w.outsider, "claim", claim, "planning")
	// The original leader is still an organization leader but declined
	// this project, so they cannot take it over and escape the roster lock.
	setRole(w.outsider, "member")
	w.reject(t, w.leader, "takeover", nil, 403, 409)
	setRole(w.member, "leader")
	w.step(t, w.member, "takeover", nil, "planning")
	duties := w.duties()
	duties[0]["userId"] = w.outsider.User.ID
	w.step(t, w.member, "plan", jobPayload{"members": duties}, "planning")
}

func TestJobInviteExpirationAndWithdrawal(t *testing.T) {
	w := setupJobInvites(t, false)
	w.publish(t)
	offer := w.inviteUpdate(t, w.publisher, "invite_start", jobPayload{"newGroupTitle": "临时小队", "picks": w.primaryPicks()})
	w.inviteUpdate(t, w.leader, "invite_accept", jobPayload{"inviteId": offer.invitation(t, w.leader, "pending")})
	w.checkInvitedScope(t, w.leader, w.member)
	// Advance the deadline in the disposable fixture instead of sleeping.
	if _, err := w.a.db.Exec(`UPDATE team_jobs SET terms=json_set(terms,'$.dueAt','2020-01-01T00:00:00Z') WHERE id=?`, w.job.ID); err != nil {
		t.Fatal(err)
	}
	w.checkInvitedScope(t)
	w.reject(t, w.member, "invite_accept", jobPayload{"inviteId": offer.invitation(t, w.member, "pending")}, 403, 409)
	w.reject(t, w.publisher, "invite_confirm", nil, 403, 409)
	w.reject(t, w.leader, "claim", jobPayload{"groupId": ""}, 403, 409)
	w.step(t, w.publisher, "cancel", jobPayload{"reason": "截止后撤回"}, "cancelled")
	if v := w.inviteDetail(t, w.publisher); v.Recruitment != nil || v.Recruiting {
		t.Fatal("withdrawal retained an invitation round")
	}
	assertRows(t, w.a.db, "SELECT count(*) FROM organizations", 1)
}

func TestJobInviteReserveOrder(t *testing.T) {
	w := setupJobInvites(t, false)
	fourth := *w
	fourth.member = account(t, w.h, "reserve-last")
	expect[organization](t, api(w.h, "POST", "/api/organizations/join", fourth.member.Token, jobPayload{"inviteCode": w.group.InviteCode}), 200)
	fourth.beginSkilledJob(t)
	fourth.firstTeamDelivery(t)
	fourth.step(t, w.publisher, "review", jobAssessment(1, true), "accepted")
	w.publish(t)
	picks := append(w.primaryPicks(), inviteChoice(w.outsider, "member", true), inviteChoice(fourth.member, "member", true))
	offer := w.inviteUpdate(t, w.publisher, "invite_start", jobPayload{"groupId": w.group.ID, "picks": picks})
	w.inviteUpdate(t, w.member, "invite_decline", jobPayload{"inviteId": offer.invitation(t, w.member, "pending")})
	first := w.inviteDetail(t, w.publisher)
	first.invitation(t, fourth.member, "queued")
	w.checkJobNotice(t, fourth.member, false)
	second := w.inviteUpdate(t, w.publisher, "invite_remove", jobPayload{"inviteId": first.invitation(t, w.outsider, "pending")})
	second.invitation(t, w.outsider, "removed")
	second.invitation(t, fourth.member, "pending")
	w.checkJobNotice(t, fourth.member, true)
	if second.Recruitment.PendingCount != 2 || second.Recruitment.MemberVacancies != 0 {
		t.Fatal("incorrect reserve order or vacancy count")
	}
	// Re-evaluate a backup's eligibility at promotion time. Losing the first
	// backup must not block either the withdrawal or the next invitation.
	w.inviteUpdate(t, w.publisher, "invite_cancel", nil)
	offer = w.inviteUpdate(t, w.publisher, "invite_start", jobPayload{"groupId": w.group.ID, "picks": picks})
	expect[any](t, api(w.h, "PUT", "/api/admin/users/"+w.outsider.User.ID+"/role", w.admin.Token, jobPayload{"role": "mentor"}), 204)
	w.inviteUpdate(t, w.member, "invite_decline", jobPayload{"inviteId": offer.invitation(t, w.member, "pending")})
	current := w.inviteDetail(t, w.publisher)
	current.invitation(t, w.outsider, "removed")
	current.invitation(t, fourth.member, "pending")
	w.checkJobNotice(t, w.outsider, false)
	w.checkJobNotice(t, fourth.member, true)
}
