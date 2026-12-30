package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// A vacancy promotes the first still-eligible backup for that role. It
// creates a pending invitation, never an acceptance. All changes (including
// notices and the original student's reply) commit in the same transaction.
func promoteBackup(ctx context.Context, tx *sql.Tx, j jobSummary, b *jobRecruitment, role string) error {
	var queue []invitePick
	for _, v := range b.Invites {
		if v.Status == "queued" && v.Role == role {
			queue = append(queue, v.invitePick)
		}
	}
	if len(queue) == 0 {
		return nil
	}
	eligible, err := eligibleInvites(ctx, tx, j, b, queue)
	if err != nil {
		// Loss of the publisher's access must not block a student's withdrawal.
		var status failure
		if errors.As(err, &status) && status.status == 403 {
			return nil
		}
		return err
	}
	for _, p := range queue {
		if !eligible[p.UserID] {
			if _, err := tx.ExecContext(ctx, `UPDATE job_invitations SET status='removed' WHERE job_id=? AND user_id=?`, j.ID, p.UserID); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE job_invitations SET status='pending',invited_revision=?,invited_at=?
            WHERE job_id=? AND user_id=? AND status='queued'`, j.Revision+1, j.UpdatedAt, j.ID, p.UserID); err != nil {
			return err
		}
		return inviteStudent(ctx, tx, j, p)
	}
	return nil
}

func endRecruitment(ctx context.Context, tx *sql.Tx, j jobSummary) error {
	if j.Recruiting {
		// Retire old invitation links before a different group can claim.
		if _, err := tx.ExecContext(ctx, "UPDATE notifications SET job_id=NULL WHERE job_id=?", j.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO notifications(user_id,kind,message)
            SELECT user_id,'job',? FROM job_invitations WHERE job_id=? AND status IN ('pending','accepted')`,
			"「"+j.Title+"」本轮组队邀请已结束，无需再回复或认领。", j.ID); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM job_recruitments WHERE job_id=?", j.ID)
	return err
}

func checkAccepted(ctx context.Context, tx *sql.Tx, j jobSummary, b *jobRecruitment) error {
	if b.AcceptedCount != b.TeamSize || b.LeaderVacant || b.MemberVacancies != 0 {
		return conflict("尚未全员接受邀请，请先补齐空位并等待回复。")
	}
	picks := make([]invitePick, 0, b.TeamSize)
	for _, v := range b.accepted() {
		picks = append(picks, v.invitePick)
	}
	return requireEligible(ctx, tx, j, b, picks)
}

func changeRecruitment(ctx context.Context, tx *sql.Tx, j jobSummary, u user, action string, c jobCommand) (string, error) {
	if action == "invite_start" {
		return startInvitations(ctx, tx, j, u, c.start)
	}
	if action == "invite_cancel" {
		return "结束本轮组队邀请", endRecruitment(ctx, tx, j)
	}
	b, err := loadRecruitment(ctx, tx, j.ID)
	if err != nil {
		return "", err
	}
	if b == nil || b.Status != "inviting" {
		return "", conflict("当前组队邀请已结束。")
	}
	switch action {
	case "invite_add":
		p := c.add
		if p.UserID == "" || (p.Role != "leader" && p.Role != "member") {
			return "", bad("请选择补邀人选和角色。")
		}
		if b.participant(p.UserID) != nil {
			return "", conflict("这名学生已在本轮名单中，不能重复邀请。")
		}
		if p.Role == "leader" && !b.LeaderVacant || p.Role == "member" && b.MemberVacancies <= 0 {
			return "", conflict("这个角色暂无空位。")
		}
		if err := requireEligible(ctx, tx, j, b, []invitePick{p}); err != nil {
			return "", err
		}
		return "已向补位人选发送邀请", insertInvitation(ctx, tx, j, p, len(b.Invites))
	case "invite_confirm":
		if err := checkAccepted(ctx, tx, j, b); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE job_recruitments SET status='confirmed' WHERE job_id=?", j.ID); err != nil {
			return "", err
		}
		for _, v := range b.accepted() {
			text := "发布人已确认组队，等待受邀组长认领任务。"
			if v.Role == "leader" {
				text = "发布人已确认组队，请你作为组长认领任务。"
			}
			if err := inviteNotice(ctx, tx, j, v.UserID, text); err != nil {
				return "", err
			}
		}
		return fmt.Sprintf("已确认 %d 人组队名单", b.TeamSize), nil
	case "invite_remove":
		for _, v := range b.Invites {
			if v.ID != c.inviteID {
				continue
			}
			if v.Status == "declined" || v.Status == "removed" {
				return "", conflict("该邀请已失效。")
			}
			if _, err := tx.ExecContext(ctx, "UPDATE job_invitations SET status='removed' WHERE id=?", v.ID); err != nil {
				return "", err
			}
			if v.Status != "queued" {
				if err := inviteNotice(ctx, tx, j, v.UserID, "发布人已撤回你的组队邀请。"); err != nil {
					return "", err
				}
				if err := promoteBackup(ctx, tx, j, b, v.Role); err != nil {
					return "", err
				}
			}
			return "已移出本轮邀请", nil
		}
		return "", conflict("邀请已失效，请刷新。")
	case "invite_accept", "invite_decline":
		p := b.participant(u.ID)
		if p == nil || p.ID != c.inviteID {
			return "", denied()
		}
		// Different students may reply from the same revision. The unique
		// invitation ID and issue revision prevent replay after re-inviting.
		if p.issued < 1 || c.Revision < p.issued {
			return "", conflict("请刷新后查看最新的邀请。")
		}
		state, text := "declined", "拒绝了组队邀请"
		if action == "invite_accept" {
			if p.Status != "pending" {
				return "", conflict("邀请已经处理。")
			}
			if err := requireEligible(ctx, tx, j, b, []invitePick{p.invitePick}); err != nil {
				return "", err
			}
			state, text = "accepted", "接受了组队邀请"
		} else if p.Status == "accepted" {
			text = "退出了本轮组队"
		}
		if _, err := tx.ExecContext(ctx, `UPDATE job_invitations SET status=?,responded_at=? WHERE id=?`, state, j.UpdatedAt, p.ID); err != nil {
			return "", err
		}
		if state == "declined" {
			if err := promoteBackup(ctx, tx, j, b, p.Role); err != nil {
				return "", err
			}
		}
		return text, inviteNotice(ctx, tx, j, j.PublisherID, u.Username+" "+text+"，请查看组队进度。")
	}
	return "", bad("未知邀请操作。")
}

// Claim and (if needed) creation of the project group are atomic. Never add
// a student to a pre-existing group, or silently promote its members.
func claimRecruitment(ctx context.Context, tx *sql.Tx, j *jobSummary, u user, groupID string) (string, error) {
	b, err := loadRecruitment(ctx, tx, j.ID)
	if err != nil {
		return "", err
	}
	if b == nil || b.Status != "confirmed" || b.GroupID != groupID {
		return "", conflict("请使用已确认的组队名单和小组认领。")
	}
	p := b.participant(u.ID)
	if p == nil || p.Role != "leader" || p.Status != "accepted" {
		return "", denied()
	}
	if err := checkAccepted(ctx, tx, *j, b); err != nil {
		return "", err
	}
	if b.NewGroup {
		id, err := identifier()
		if err != nil {
			return "", err
		}
		code, err := identifier()
		if err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO organizations(id,owner_id,kind,title,invite_code,project_id)
           VALUES(?,?,'group',?,?,?)`, id, j.PublisherID, b.GroupTitle, code[:16], j.ProjectID); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO members(organization_id,user_id,role)
          SELECT ?,user_id,role FROM job_invitations WHERE job_id=? AND status='accepted'
          UNION ALL SELECT ?,?,'owner'`, id, j.ID, id, j.PublisherID); err != nil {
			return "", err
		}
		b.GroupID = id
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job_recruitments SET status='claimed',group_id=? WHERE job_id=?`, b.GroupID, j.ID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE notifications SET job_id=NULL WHERE job_id=? AND user_id<>?
        AND user_id NOT IN (SELECT user_id FROM job_invitations WHERE job_id=? AND status='accepted')`, j.ID, j.PublisherID, j.ID); err != nil {
		return "", err
	}
	j.GroupID, j.LeaderID, j.Status = b.GroupID, u.ID, "planning"
	return "代表「" + b.GroupTitle + "」认领任务", nil
}

func checkInvitedPlan(ctx context.Context, tx *sql.Tx, j jobSummary, plan []jobDuty) error {
	b, err := loadRecruitment(ctx, tx, j.ID)
	if err != nil || b == nil {
		return err
	}
	if b.Status != "claimed" || b.GroupID != j.GroupID || len(plan) != b.TeamSize {
		return conflict("请为已确认组队的全部成员安排分工。")
	}
	for _, duty := range plan {
		p := b.participant(duty.UserID)
		if p == nil || p.Status != "accepted" {
			return conflict("分工名单必须与已确认的组队名单一致。")
		}
	}
	return nil
}
