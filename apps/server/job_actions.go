package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// The server uses the same authorization and phase checks when rendering a
// job and when committing a command. Never trust roles from the request body.
func jobActions(ctx context.Context, tx jobQuery, j jobSummary, u user) ([]string, error) {
	actions := []string{}
	publisher := u.ID == j.PublisherID
	if u.Role == "guest" {
		return nil, denied()
	}
	if j.Status == "open" {
		due, err := time.Parse(time.RFC3339, j.DueAt)
		if err != nil {
			return nil, err
		}
		beforeDue := due.After(time.Now())
		if j.Recruiting {
			return openRecruitmentActions(ctx, tx, j, u, beforeDue)
		}
		if publisher {
			actions = append(actions, "cancel")
			if beforeDue && (u.Role == "admin" || u.Role == "mentor") {
				actions = append(actions, "invite_start")
			}
			return actions, nil
		}
		if beforeDue {
			var eligible bool
			err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM members m JOIN organizations o ON o.id=m.organization_id
    WHERE m.user_id=? AND m.role='leader' AND o.kind='group')`, u.ID).Scan(&eligible)
			if err != nil {
				return nil, err
			}
			if eligible {
				actions = append(actions, "claim")
			}
		}
		return actions, nil
	}
	var inGroup, leaderNow, otherLeaderActive, assigned, confirmed bool
	err := tx.QueryRowContext(ctx, `SELECT
   EXISTS(SELECT 1 FROM members WHERE organization_id=?1 AND user_id=?2),
   EXISTS(SELECT 1 FROM members WHERE organization_id=?1 AND user_id=?2 AND role='leader'),
   EXISTS(SELECT 1 FROM members WHERE organization_id=?1 AND user_id=?3 AND role='leader'),
   EXISTS(SELECT 1 FROM team_duties WHERE job_id=?4 AND user_id=?2),
   EXISTS(SELECT 1 FROM team_duties WHERE job_id=?4 AND user_id=?2 AND confirmed_at IS NOT NULL)`,
		j.GroupID, u.ID, j.LeaderID, j.ID).Scan(&inGroup, &leaderNow, &otherLeaderActive, &assigned, &confirmed)
	if err != nil {
		return nil, err
	}
	if !publisher && !inGroup && u.Role != "admin" {
		return nil, denied()
	}
	if j.Status == "accepted" {
		return payoutActions(ctx, tx, j, u)
	}
	if j.Status == "cancelled" {
		return actions, nil
	}
	leader := u.ID == j.LeaderID && leaderNow
	if leaderNow && !otherLeaderActive && !publisher && (j.DeliveryCount == 0 || assigned) {
		var allowed bool
		if err := tx.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM job_recruitments WHERE job_id=?1)
            OR EXISTS(SELECT 1 FROM job_invitations WHERE job_id=?1 AND user_id=?2 AND status='accepted')`, j.ID, u.ID).Scan(&allowed); err != nil {
			return nil, err
		}
		if allowed {
			actions = append(actions, "takeover")
		}
	}
	if j.DeliveryCount == 0 {
		if leader {
			actions = append(actions, "plan")
		}
		if leader || publisher {
			actions = append(actions, "release")
		}
	}
	switch j.Status {
	case "planning":
		if assigned && !confirmed {
			actions = append(actions, "confirm")
		}
	case "working", "changes_requested":
		if assigned && confirmed {
			actions = append(actions, "contribute")
		}
		if leader && assigned && j.ParticipantCount >= 2 && j.ConfirmedCount == j.ParticipantCount && j.ContributedCount == j.ParticipantCount {
			actions = append(actions, "deliver")
		}
	case "submitted":
		if publisher {
			actions = append(actions, "review")
		}
	}
	return append(actions, "comment"), nil
}

// Decode the command-specific form before opening the transaction. The same
// revision guards the work, discussion and reviews against stale browser tabs.
type jobCommand struct {
	start    inviteStart
	add      invitePick
	inviteID string
	Revision int       `json:"revision"`
	GroupID  string    `json:"groupId"`
	Members  []jobDuty `json:"members"`
	URL      string    `json:"url"`
	deliveryInput
	Version int `json:"version"`
	reviewInput
	payment        paymentRegistration
	receipt        receiptResponse
	verifiedCommit verification
	Message        string `json:"message"`
	Reason         string `json:"reason"`
}

func authorizeJobChange(ctx context.Context, tx jobQuery, id, action string, revision int, u user) (jobSummary, error) {
	j, err := scanJob(tx.QueryRowContext(ctx, jobFields+" WHERE j.id=?", id))
	if err != nil {
		return j, err
	}
	if action == "claim" && j.Status != "open" {
		return j, conflict("任务已被认领或撤回，请刷新。")
	}
	actions, err := jobActions(ctx, tx, j, u)
	if err != nil {
		return j, err
	}
	// A reply has its own identity and issue revision. Other invitations in
	// this round may have progressed independently since the student's read.
	reply := action == "invite_accept" || action == "invite_decline"
	if revision > j.Revision || (revision != j.Revision && !reply) {
		return j, conflict("任务已有新进展，请刷新后核对最新记录。")
	}
	if !slices.Contains(actions, action) {
		switch {
		case action == "claim" && u.ID != j.PublisherID:
			due, _ := time.Parse(time.RFC3339, j.DueAt)
			if !due.After(time.Now()) {
				return j, conflict("任务已截止，不能再认领。")
			}
		case action == "deliver" && u.ID == j.LeaderID:
			return j, conflict("请确认仍是本组组长，且全员已确认分工、提交贡献，任务处于可交付状态。")
		case action == "review" && u.ID == j.PublisherID:
			return j, conflict("没有可验收的交付版本。")
		}
		return j, denied()
	}
	return j, nil
}

func (a *app) changeJob(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	id, action := r.PathValue("id"), r.PathValue("action")
	var cmd jobCommand
	if err := readJobCommand(w, r, action, &cmd); err != nil {
		return err
	}
	if cmd.Revision < 1 {
		return bad("请提供当前任务版本。")
	}
	var out teamJob
	ctx := r.Context()
	if action == "deliver" {
		// Authorize before sending any request. Keep network I/O outside SQLite,
		// then recheck both the role and revision in the write transaction.
		if _, err := authorizeJobChange(ctx, a.db, id, action, cmd.Revision, u); err != nil {
			return err
		}
		if err := a.verifyJobDelivery(ctx, id, &cmd); err != nil {
			return err
		}
	}
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		j, err := authorizeJobChange(ctx, tx, id, action, cmd.Revision, u)
		if err != nil {
			return err
		}
		previousGroup, cycle := j.GroupID, j.cycle
		j.UpdatedAt = jobTime()
		message, err := applyJobCommand(ctx, tx, &j, u, action, cmd)
		if err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `UPDATE team_jobs SET status=?,group_id=NULLIF(?,''),leader_id=NULLIF(?,''),cycle=?,updated_at=?,revision=revision+1
   WHERE id=? AND revision=?`, j.Status, j.GroupID, j.LeaderID, j.cycle, j.UpdatedAt, id, j.Revision)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil {
			return err
		} else if n != 1 {
			return conflict("任务已更新，请刷新。")
		}
		// Settlement actions have a private ledger. Keep payer/payee activity
		// out of the group feed and never log free-form payment text.
		switch {
		case strings.HasPrefix(action, "invite_"):
			// Invitation responses are private. changeRecruitment sends
			// targeted notices and leaves the public event stream untouched.
		case action == "record_payment" || action == "confirm_receipt" || action == "dispute_payment":
			if err := notifyPayment(ctx, tx, j, u, action, cmd, message); err != nil {
				return err
			}
		default:
			if _, err = tx.ExecContext(ctx, `INSERT INTO team_events(job_id,revision,cycle,actor_id,kind,message,created_at) VALUES(?,?,?,?,?,?,?)`,
				id, j.Revision+1, cycle, u.ID, action, message, j.UpdatedAt); err != nil {
				return err
			}
			if err := notifyJob(ctx, tx, j, u, action, message, previousGroup); err != nil {
				return err
			}
		}
		// Keep the locked roster until release notifications have been scoped.
		if action == "release" {
			if err := endRecruitment(ctx, tx, j); err != nil {
				return err
			}
		}
		if action != "comment" {
			if err := audited(ctx, tx, u, "job."+action, id, message); err != nil {
				return err
			}
		}
		out, err = jobDetail(ctx, tx, id, u)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, out)
}

func applyJobCommand(ctx context.Context, tx *sql.Tx, j *jobSummary, u user, action string, c jobCommand) (string, error) {
	if strings.HasPrefix(action, "invite_") {
		return changeRecruitment(ctx, tx, *j, u, action, c)
	}
	switch action {
	case "record_payment", "confirm_receipt", "dispute_payment":
		return applyPayment(ctx, tx, *j, u, action, c)
	case "claim":
		if j.Recruiting {
			return claimRecruitment(ctx, tx, j, u, c.GroupID)
		}
		o, err := organizationAccess(ctx, tx, c.GroupID, u, false)
		if err != nil {
			return "", err
		}
		if o.Kind != "group" || o.Role != "leader" || u.ID == j.PublisherID {
			return "", denied()
		}
		j.GroupID, j.LeaderID, j.Status = o.ID, u.ID, "planning"
		return "代表「" + o.Title + "」认领任务", nil
	case "plan":
		if err := setJobPlan(ctx, tx, *j, c.Members); err != nil {
			return "", err
		}
		j.Status = "planning"
		return fmt.Sprintf("提交了 %d 人分工方案，请逐人确认", len(c.Members)), nil
	case "confirm":
		_, err := tx.ExecContext(ctx, `UPDATE team_duties SET confirmed_at=? WHERE job_id=? AND user_id=? AND confirmed_at IS NULL`, j.UpdatedAt, j.ID, u.ID)
		if j.ConfirmedCount+1 == j.ParticipantCount {
			j.Status = "working"
			return "确认分工，全员已就绪，可以提交贡献", err
		}
		return "确认了自己的分工与份额", err
	case "contribute":
		if !jobText(&c.Summary, 2000) || !jobLink(c.URL) {
			return "", bad("请填写 1 至 2000 字的贡献说明及有效的 HTTPS 证据链接。")
		}
		data, err := json.Marshal(contribution{jobEvidence: jobEvidence{Summary: c.Summary, URL: c.URL}, CreatedAt: j.UpdatedAt})
		if err != nil {
			return "", err
		}
		_, err = tx.ExecContext(ctx, "UPDATE team_duties SET evidence=? WHERE job_id=? AND user_id=?", string(data), j.ID, u.ID)
		return "更新了个人贡献及证据", err
	case "deliver":
		if err := storeDelivery(ctx, tx, *j, c.deliveryInput, c.verifiedCommit); err != nil {
			return "", err
		}
		j.Status = "submitted"
		return fmt.Sprintf("提交了团队交付 v%d，等待发布人验收", j.DeliveryCount+1), nil
	case "review":
		if c.Version != j.DeliveryCount {
			return "", conflict("请打开最新交付版本后再验收。")
		}
		decision, err := storeJobReview(ctx, tx, *j, u, c.reviewInput)
		if err != nil {
			return "", err
		}
		j.Status = decision
		if decision == "accepted" {
			if err := freezePayouts(ctx, tx, *j); err != nil {
				return "", err
			}
			return fmt.Sprintf("验收通过 v%d，全部里程碑达标", c.Version), nil
		}
		return fmt.Sprintf("退回 v%d，请查看逐项意见并修改", c.Version), nil
	case "comment":
		if !jobText(&c.Message, 1000) {
			return "", bad("留言应为 1 至 1000 字。")
		}
		return c.Message, nil
	case "takeover":
		j.LeaderID = u.ID
		// If the replacement is outside the original plan there is no consent
		// for that team structure. Ask everyone to confirm a fresh plan.
		var planned bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM team_duties WHERE job_id=? AND user_id=?)", j.ID, u.ID).Scan(&planned); err != nil {
			return "", err
		}
		if !planned && j.ParticipantCount > 0 {
			if _, err := tx.ExecContext(ctx, "DELETE FROM team_duties WHERE job_id=?", j.ID); err != nil {
				return "", err
			}
			j.Status = "planning"
			return "接管任务，需要重新安排分工并确认", nil
		}
		return "接管任务，成为本次任务的负责组长", nil
	case "cancel", "release":
		if !jobText(&c.Reason, 500) {
			return "", bad("请填写 1 至 500 字的原因。")
		}
		if action == "cancel" {
			if err := endRecruitment(ctx, tx, *j); err != nil {
				return "", err
			}
			j.Status = "cancelled"
			return "撤回任务，" + c.Reason, nil
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM team_duties WHERE job_id=?", j.ID); err != nil {
			return "", err
		}
		// Don't leave old notifications deep-linking to the next team's work.
		if _, err := tx.ExecContext(ctx, "UPDATE notifications SET job_id=NULL WHERE job_id=?", j.ID); err != nil {
			return "", err
		}
		j.Status, j.GroupID, j.LeaderID = "open", "", ""
		j.cycle++
		return "解除认领，" + c.Reason, nil
	}
	return "", bad("未知操作。")
}

func jobLink(raw string) bool {
	if len(raw) > 512 || strings.ContainsAny(raw, " \t\r\n\\") {
		return false
	}
	link, err := url.Parse(raw)
	return err == nil && link.Scheme == "https" && link.Hostname() != "" && link.User == nil
}

func setJobPlan(ctx context.Context, tx *sql.Tx, j jobSummary, plan []jobDuty) error {
	if len(plan) < 2 || len(plan) > 30 {
		return bad("请安排 2 至 30 名成员，包含负责组长。")
	}
	if err := checkInvitedPlan(ctx, tx, j, plan); err != nil {
		return err
	}
	seen := map[string]bool{}
	covered := map[int]bool{}
	var total int64
	for i := range plan {
		duty := &plan[i]
		if seen[duty.UserID] || duty.UserID == j.PublisherID || !jobText(&duty.Duty, 500) || len(duty.Milestones) == 0 {
			return bad("请分配不同的组员，逐人填写分工并选择里程碑，发布人不能参与交付。")
		}
		seen[duty.UserID] = true
		var member bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM members WHERE organization_id=? AND user_id=? AND role IN ('leader','member'))`, j.GroupID, duty.UserID).Scan(&member); err != nil {
			return err
		}
		if !member {
			return bad("只能选择本小组的组长和组员。")
		}
		if duty.ShareFen == nil || *duty.ShareFen < 0 || *duty.ShareFen > *j.BudgetFen {
			return bad("分配金额超出任务预算。")
		}
		total += *duty.ShareFen
		own := map[int]bool{}
		for _, m := range duty.Milestones {
			if m == nil || *m < 0 || *m >= len(j.Milestones) || own[*m] {
				return bad("所选里程碑无效或重复。")
			}
			own[*m], covered[*m] = true, true
		}
	}
	if !seen[j.LeaderID] || len(covered) != len(j.Milestones) {
		return bad("负责组长必须参与，每个里程碑都需要负责人。")
	}
	if total != *j.BudgetFen {
		return bad("成员份额合计必须等于任务预算。")
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM team_duties WHERE job_id=?", j.ID); err != nil {
		return err
	}
	for _, duty := range plan {
		data, err := json.Marshal(duty.Milestones)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO team_duties(job_id,user_id,duty,milestones,share_fen) VALUES(?,?,?,?,?)`, j.ID, duty.UserID, duty.Duty, string(data), duty.ShareFen); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) verifyJobDelivery(ctx context.Context, id string, cmd *jobCommand) error {
	in := &cmd.deliveryInput
	ref, err := parseGitHub(in.CommitURL, "")
	if err != nil || !jobLink(in.CommitURL) || ref.sha == "" || !strings.EqualFold(in.CommitURL, githubRoot+ref.name()+"/commit/"+ref.sha) {
		return bad("请粘贴 GitHub 固定提交的 HTTPS 链接，包含完整的 40 位 SHA。")
	}
	if !jobText(&in.Summary, 3000) || !jobText(&in.TestNotes, 3000) {
		return bad("请填写交付说明和可复跑步骤，每项最多 3000 字。")
	}
	var repeated bool
	if err = a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM team_deliveries WHERE job_id=? AND sha=?)", id, ref.sha).Scan(&repeated); err != nil {
		return err
	}
	if repeated {
		return conflict("该版本已提交，请修正后使用新的提交 SHA。")
	}
	cmd.verifiedCommit, err = a.github.verify(ctx, ref, "")
	if isVerificationPending(err) {
		return failure{503, verificationPending.Code, "GitHub 暂时无法核验，尚未交付。请保留本页，稍后重试。"}
	}
	return err
}

func storeDelivery(ctx context.Context, tx *sql.Tx, j jobSummary, in deliveryInput, v verification) error {
	if v.RepositoryID <= 0 || !fullSHA.MatchString(v.CommitSHA) {
		return verificationPending
	}
	in.CommitURL = v.Repository + "/commit/" + v.CommitSHA
	members, err := jobMembers(ctx, tx, j.ID)
	if err != nil {
		return err
	}
	snapshot := jobDelivery{deliveryInput: in, RepositoryID: v.RepositoryID, Repository: v.Repository, CommitSHA: v.CommitSHA, Version: j.DeliveryCount + 1, LeaderID: j.LeaderID, LeaderName: j.LeaderName, CreatedAt: j.UpdatedAt, Members: members}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO team_deliveries(job_id,version,sha,snapshot) VALUES(?,?,?,?)", j.ID, snapshot.Version, v.CommitSHA, string(raw))
	if unique(err) {
		return conflict("该版本已提交，请修正后使用新的提交 SHA。")
	}
	return err
}

func storeJobReview(ctx context.Context, tx *sql.Tx, j jobSummary, u user, in reviewInput) (string, error) {
	if !in.Verified || !jobText(&in.Feedback, 2000) || len(in.Checks) != len(j.Milestones) {
		return "", bad("请核对固定版本、逐项验收并填写总评。")
	}
	decision := "accepted"
	for i := range in.Checks {
		c := &in.Checks[i]
		if c.Passed == nil || !jobText(&c.Feedback, 1000) {
			return "", bad(fmt.Sprintf("请填写第 %d 项的明确结论与复验反馈。", i+1))
		}
		if !*c.Passed {
			decision = "changes_requested"
		}
	}
	raw, err := json.Marshal(jobReview{reviewInput: in, Decision: decision, ReviewerName: u.Username, CreatedAt: j.UpdatedAt})
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO team_reviews(job_id,version,reviewer_id,review) VALUES(?,?,?,?)", j.ID, j.DeliveryCount, u.ID, string(raw))
	if unique(err) {
		return "", conflict("该版本已经完成验收。")
	}
	return decision, err
}

func notifyJob(ctx context.Context, tx *sql.Tx, j jobSummary, u user, action, message, previousGroup string) error {
	if action == "cancel" {
		return nil
	}
	id, group := j.ID, j.GroupID
	if action == "release" {
		id = ""
		group = previousGroup
	}
	if action == "comment" {
		message = "留下了新的任务留言"
	}
	// Major milestones notify the group. Intermediate updates are relevant to
	// the working roster, not every other learner in a large group.
	wholeGroup := slices.Contains([]string{"claim", "plan", "release", "takeover", "deliver", "review"}, action)
	text := "「" + j.Title + "」" + u.Username + " " + message
	_, err := tx.ExecContext(ctx, `INSERT INTO notifications(user_id,kind,message,job_id,organization_id)
  SELECT target,'job',?,NULLIF(?,''),? FROM (
   SELECT ?4 AS target UNION SELECT user_id FROM members WHERE organization_id=?3 AND ?5
     AND NOT EXISTS(SELECT 1 FROM job_recruitments WHERE job_id=?6)
   UNION SELECT user_id FROM job_invitations WHERE job_id=?6 AND ?5 AND status='accepted'
   UNION SELECT user_id FROM team_duties WHERE job_id=?6
  ) WHERE target<>?7`, text, id, group, j.PublisherID, wholeGroup, j.ID, u.ID)
	return err
}
