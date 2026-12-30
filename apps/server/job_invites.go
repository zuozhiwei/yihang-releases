package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
)

type jobQuery interface {
	arQuery
	rowsQuery
}

type invitePick struct {
	UserID string `json:"userId"`
	Role   string `json:"role"`
	Backup bool   `json:"backup"`
}
type jobInvite struct {
	invitePick
	ID          string `json:"id"`
	Username    string `json:"username"`
	Status      string `json:"status"`
	InvitedAt   string `json:"invitedAt,omitempty"`
	RespondedAt string `json:"respondedAt,omitempty"`
	issued      int
}
type jobRecruitment struct {
	Status          string      `json:"status"`
	GroupID         string      `json:"groupId,omitempty"`
	GroupTitle      string      `json:"groupTitle"`
	NewGroup        bool        `json:"newGroup"`
	TeamSize        int         `json:"teamSize"`
	AcceptedCount   int         `json:"acceptedCount"`
	PendingCount    int         `json:"pendingCount"`
	LeaderVacant    bool        `json:"leaderVacant"`
	MemberVacancies int         `json:"memberVacancies"`
	Invites         []jobInvite `json:"invites"`
}

type inviteStart struct {
	Revision      int          `json:"revision"`
	GroupID       string       `json:"groupId"`
	NewGroupTitle string       `json:"newGroupTitle"`
	Picks         []invitePick `json:"picks"`
}
type inviteChange struct {
	Revision int    `json:"revision"`
	InviteID string `json:"inviteId"`
}

func readInviteCommand(w http.ResponseWriter, r *http.Request, action string, c *jobCommand) error {
	switch action {
	case "invite_start":
		if err := decode(w, r, &c.start); err != nil {
			return err
		}
		c.Revision = c.start.Revision
	case "invite_add":
		var add struct {
			Revision int    `json:"revision"`
			UserID   string `json:"userId"`
			Role     string `json:"role"`
		}
		if err := decode(w, r, &add); err != nil {
			return err
		}
		c.Revision = add.Revision
		c.add = invitePick{UserID: add.UserID, Role: add.Role}
	case "invite_remove", "invite_accept", "invite_decline":
		var change inviteChange
		if err := decode(w, r, &change); err != nil {
			return err
		}
		if change.InviteID == "" {
			return bad("请选择邀请。")
		}
		c.Revision = change.Revision
		c.inviteID = change.InviteID
	case "invite_confirm", "invite_cancel":
		var simple struct {
			Revision int `json:"revision"`
		}
		if err := decode(w, r, &simple); err != nil {
			return err
		}
		c.Revision = simple.Revision
	default:
		return bad("未知邀请操作。")
	}
	return nil
}

func loadRecruitment(ctx context.Context, q jobQuery, id string) (*jobRecruitment, error) {
	var b jobRecruitment
	err := q.QueryRowContext(ctx, `SELECT status,coalesce(group_id,''),group_title,new_group,team_size
        FROM job_recruitments WHERE job_id=?`, id).Scan(&b.Status, &b.GroupID, &b.GroupTitle, &b.NewGroup, &b.TeamSize)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b.LeaderVacant, b.MemberVacancies = true, b.TeamSize-1
	b.Invites, err = readRows(ctx, q, `SELECT i.id,i.user_id,u.username,i.role,i.status,i.backup,
        coalesce(i.invited_at,''),coalesce(i.responded_at,''),coalesce(i.invited_revision,0)
        FROM job_invitations i JOIN users u ON u.id=i.user_id WHERE i.job_id=? ORDER BY i.position`,
		func(rows *sql.Rows) (jobInvite, error) {
			var v jobInvite
			err := rows.Scan(&v.ID, &v.UserID, &v.Username, &v.Role, &v.Status, &v.Backup, &v.InvitedAt, &v.RespondedAt, &v.issued)
			if v.Status == "pending" || v.Status == "accepted" {
				if v.Status == "pending" {
					b.PendingCount++
				} else {
					b.AcceptedCount++
				}
				if v.Role == "leader" {
					b.LeaderVacant = false
				} else {
					b.MemberVacancies--
				}
			}
			return v, err
		}, id)
	return &b, err
}

func (b *jobRecruitment) participant(userID string) *jobInvite {
	for i := range b.Invites {
		if b.Invites[i].UserID == userID {
			return &b.Invites[i]
		}
	}
	return nil
}
func (b *jobRecruitment) accepted() []jobInvite {
	out := []jobInvite{}
	for _, p := range b.Invites {
		if p.Status == "accepted" {
			out = append(out, p)
		}
	}
	return out
}

// No candidate names in the public job feed. A queued student isn't invited
// yet. Declines, withdrawals and the wait list are private to the publisher.
func visibleRecruitment(ctx context.Context, tx *sql.Tx, j jobSummary, u user) (*jobRecruitment, error) {
	if j.Status == "open" && !j.Recruiting {
		return nil, nil
	}
	b, err := loadRecruitment(ctx, tx, j.ID)
	if err != nil || b == nil {
		return nil, err
	}
	if u.ID == j.PublisherID {
		if b.Status == "claimed" {
			b.Invites = b.accepted()
		}
		return b, nil
	}
	mine := b.participant(u.ID)
	if mine == nil || mine.Status == "queued" || mine.Status == "removed" {
		return nil, nil
	}
	if b.Status == "inviting" {
		b.Invites = []jobInvite{*mine}
	} else {
		if mine.Status != "accepted" {
			return nil, nil
		}
		b.Invites = b.accepted()
	}
	return b, nil
}

func openRecruitmentActions(ctx context.Context, q jobQuery, j jobSummary, u user, beforeDue bool) ([]string, error) {
	actions := []string{}
	b, err := loadRecruitment(ctx, q, j.ID)
	if err != nil {
		return nil, err
	}
	if b == nil {
		return actions, nil
	}
	if j.PublisherID == u.ID {
		actions = append(actions, "cancel", "invite_cancel")
		if beforeDue && b.Status == "inviting" && (u.Role == "admin" || u.Role == "mentor") {
			actions = append(actions, "invite_remove")
			if b.LeaderVacant || b.MemberVacancies > 0 {
				actions = append(actions, "invite_add")
			}
			if b.AcceptedCount == b.TeamSize {
				actions = append(actions, "invite_confirm")
			}
		}
		return actions, nil
	}
	p := b.participant(u.ID)
	if !beforeDue || p == nil {
		return actions, nil
	}
	if b.Status == "inviting" {
		if p.Status == "pending" && u.Role == "student" {
			actions = append(actions, "invite_accept")
		}
		if p.Status == "pending" || p.Status == "accepted" {
			actions = append(actions, "invite_decline")
		}
	} else if b.Status == "confirmed" && p.Status == "accepted" && p.Role == "leader" && u.Role == "student" {
		if !b.NewGroup {
			var leader bool
			if err := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM members WHERE organization_id=? AND user_id=? AND role='leader')", b.GroupID, u.ID).Scan(&leader); err != nil {
				return nil, err
			}
			if !leader {
				return actions, nil
			}
		}
		actions = append(actions, "claim")
	}
	return actions, nil
}

func inviteNotice(ctx context.Context, tx *sql.Tx, j jobSummary, id, text string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO notifications(user_id,kind,message,job_id) VALUES(?,'job',?,?)`, id, "「"+j.Title+"」"+text, j.ID)
	return err
}

func inviteStudent(ctx context.Context, tx *sql.Tx, j jobSummary, p invitePick) error {
	role := "组员"
	if p.Role == "leader" {
		role = "组长"
	}
	prefix := "邀请你担任"
	if p.Backup {
		prefix = "有空位，邀请你候补担任"
	}
	return inviteNotice(ctx, tx, j, p.UserID, prefix+role+"，请查看任务并回复邀请。")
}

// Validate current publisher access, membership, role and at least one
// relevant skill. Only the requested students are read, never client scores.
func eligibleInvites(ctx context.Context, tx *sql.Tx, j jobSummary, b *jobRecruitment, picks []invitePick) (map[string]bool, error) {
	publisher := user{ID: j.PublisherID}
	if err := tx.QueryRowContext(ctx, "SELECT role FROM users WHERE id=? AND merged_into IS NULL", j.PublisherID).Scan(&publisher.Role); err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	if publisher.Role != "admin" && publisher.Role != "mentor" {
		return allowed, nil
	}
	in := jobMatchInput{Title: j.Title, Description: j.Description, ProjectID: j.ProjectID, Milestones: j.Milestones, OrganizationID: b.GroupID}
	roles := map[string]string{}
	for _, p := range picks {
		roles[p.UserID] = p.Role
		in.candidateIDs = append(in.candidateIDs, p.UserID)
	}
	if len(in.candidateIDs) == 0 {
		return allowed, nil
	}
	pool, err := loadMatchPool(ctx, tx, publisher, in, in.requirements())
	if err != nil {
		return nil, err
	}
	for _, s := range pool {
		if len(s.proven) == 0 || s.UserID == j.PublisherID {
			continue
		}
		if !b.NewGroup {
			leader, ok := s.groups[b.GroupID]
			if !ok || roles[s.UserID] == "leader" && !leader {
				continue
			}
		}
		allowed[s.UserID] = true
	}
	return allowed, nil
}

func requireEligible(ctx context.Context, tx *sql.Tx, j jobSummary, b *jobRecruitment, picks []invitePick) error {
	allowed, err := eligibleInvites(ctx, tx, j, b, picks)
	if err != nil {
		return err
	}
	for _, p := range picks {
		if !allowed[p.UserID] {
			return conflict("候选学生的权限、匹配证据或小组身份不符合要求。请刷新推荐，核对组长和组员归属。")
		}
	}
	return nil
}

func insertInvitation(ctx context.Context, tx *sql.Tx, j jobSummary, p invitePick, position int) error {
	id, err := identifier()
	if err != nil {
		return err
	}
	state := "queued"
	var revision, when any
	if !p.Backup {
		state, revision, when = "pending", j.Revision+1, j.UpdatedAt
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO job_invitations(id,job_id,user_id,role,status,backup,position,invited_revision,invited_at)
         VALUES(?,?,?,?,?,?,?,?,?)`, id, j.ID, p.UserID, p.Role, state, p.Backup, position, revision, when)
	if err != nil || p.Backup {
		return err
	}
	return inviteStudent(ctx, tx, j, p)
}

func startInvitations(ctx context.Context, tx *sql.Tx, j jobSummary, u user, in inviteStart) (string, error) {
	b := jobRecruitment{GroupID: in.GroupID, GroupTitle: in.NewGroupTitle, NewGroup: in.GroupID == ""}
	if b.NewGroup {
		if !jobText(&b.GroupTitle, 60) {
			return "", bad("新项目小组名称须为 1 至 60 字。")
		}
	} else {
		if in.NewGroupTitle != "" {
			return "", bad("请仅选择一个已有小组或新建项目小组。")
		}
		err := tx.QueryRowContext(ctx, `SELECT title FROM organizations WHERE id=? AND kind='group' AND (owner_id=? OR ?='admin')`, in.GroupID, u.ID, u.Role).Scan(&b.GroupTitle)
		if err == sql.ErrNoRows {
			return "", denied()
		}
		if err != nil {
			return "", err
		}
	}
	seen := map[string]bool{}
	leaders, queued := 0, 0
	for _, p := range in.Picks {
		if p.UserID == "" || seen[p.UserID] || (p.Role != "leader" && p.Role != "member") {
			return "", bad("请核对邀请角色，每位学生只能选择一次。")
		}
		seen[p.UserID] = true
		if p.Backup {
			queued++
			continue
		}
		b.TeamSize++
		if p.Role == "leader" {
			leaders++
		}
	}
	if leaders != 1 || b.TeamSize < 2 || b.TeamSize > 30 || queued > 8 {
		return "", bad("请选择一名组长、1 至 29 名组员，另可选择最多 8 名候补。")
	}
	if err := requireEligible(ctx, tx, j, &b, in.Picks); err != nil {
		return "", err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO job_recruitments(job_id,status,group_id,group_title,new_group,team_size,created_at)
        VALUES(?,'inviting',NULLIF(?,''),?,?,?,?)`, j.ID, b.GroupID, b.GroupTitle, b.NewGroup, b.TeamSize, j.UpdatedAt)
	if err != nil {
		return "", err
	}
	for i, p := range in.Picks {
		if err := insertInvitation(ctx, tx, j, p, i); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("向 %d 位学生发出组队邀请，候补 %d 人", b.TeamSize, queued), nil
}
