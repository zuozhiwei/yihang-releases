package main

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
)

type organization struct {
	ID         string `json:"id"`
	OwnerID    string `json:"ownerId"`
	OwnerName  string `json:"ownerName"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	InviteCode string `json:"inviteCode,omitempty"`
	ProjectID  string `json:"projectId,omitempty"`
	Notes      string `json:"notes,omitempty"`
	Role       string `json:"role"`
}

type membership struct {
	UserID       string `json:"userId"`
	Username     string `json:"username"`
	Role         string `json:"role"`
	Duty         string `json:"duty"`
	MentorStatus string `json:"mentorStatus,omitempty"`
	RequestedBy  string `json:"requestedBy,omitempty"`
	WorkStatus   string `json:"workStatus,omitempty"`
	WorkVersion  int64  `json:"workVersion,omitempty"`
	SubmissionID string `json:"submissionId,omitempty"`
}

type taskAssignment struct {
	TaskID      string `json:"taskId"`
	TaskVersion int64  `json:"taskVersion"`
}

const orgSelect = `SELECT o.id,o.owner_id,o.kind,o.title,o.invite_code,o.project_id,o.notes,COALESCE(m.role,''),owner.username
	FROM organizations o JOIN users owner ON owner.id=o.owner_id
	LEFT JOIN members m ON m.organization_id=o.id AND m.user_id=?`

func scanOrganization(row scanner) (organization, error) {
	var o organization
	err := row.Scan(&o.ID, &o.OwnerID, &o.Kind, &o.Title, &o.InviteCode, &o.ProjectID, &o.Notes, &o.Role, &o.OwnerName)
	if o.Role != "owner" {
		o.InviteCode = ""
	}
	return o, err
}

func (a *app) organizations(w http.ResponseWriter, r *http.Request, u user) error {
	limit, offset := pagination(r)
	query := orgSelect + " WHERE (m.user_id IS NOT NULL OR ?) ORDER BY o.title,o.id LIMIT ? OFFSET ?"
	items, err := readRows(r.Context(), a.db, query, func(rows *sql.Rows) (organization, error) { return scanOrganization(rows) }, u.ID, u.Role == "admin", limit, offset)
	if err != nil {
		return err
	}
	return writeList(w, items)
}

func (a *app) createOrganization(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role != "mentor" && u.Role != "admin" {
		return denied()
	}
	var input struct {
		Kind      string `json:"kind"`
		Title     string `json:"title"`
		ProjectID string `json:"projectId"`
		Notes     string `json:"notes"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	input.Title = strings.TrimSpace(input.Title)
	if (input.Kind != "class" && input.Kind != "group") || input.Title == "" || len(input.Title) > 200 || len(input.Notes) > 4000 || (input.Kind != "group" && input.ProjectID != "") {
		return bad("组织配置不正确。")
	}
	id, err := identifier()
	if err != nil {
		return err
	}
	invite, err := identifier()
	if err != nil {
		return err
	}
	o := organization{ID: id, OwnerID: u.ID, OwnerName: u.Username, Kind: input.Kind, Title: input.Title, InviteCode: invite[:16], ProjectID: input.ProjectID, Notes: input.Notes, Role: "owner"}
	ctx := r.Context()
	err = mutation(ctx, a.db, func(tx *sql.Tx) error {
		if o.ProjectID != "" {
			project, err := snapshot(ctx, tx, o.ProjectID, 0)
			if err != nil {
				return err
			}
			if project.Kind != "practice" && project.Kind != "rating" {
				return bad("小组只能关联已发布项目。")
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO organizations VALUES(?,?,?,?,?,?,?)", o.ID, o.OwnerID, o.Kind, o.Title, o.InviteCode, o.ProjectID, o.Notes); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO members VALUES(?,?,'owner','')", o.ID, u.ID)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 201, o)
}

func (a *app) joinOrganization(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	var input struct {
		InviteCode string `json:"inviteCode"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if len(input.InviteCode) != 16 {
		return bad("邀请码格式不正确。")
	}
	ctx := r.Context()
	var o organization
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		var id string
		if err := tx.QueryRowContext(ctx, "SELECT id FROM organizations WHERE invite_code=?", strings.ToLower(input.InviteCode)).Scan(&id); err != nil {
			return databaseError(err)
		}
		joined, err := tx.ExecContext(ctx, "INSERT INTO members VALUES(?,?,'member','') ON CONFLICT DO NOTHING", id, u.ID)
		if err != nil {
			return err
		}
		if n, err := joined.RowsAffected(); err != nil {
			return err
		} else if n > 0 {
			if err := notifyAssignments(ctx, tx, id, "", u.ID); err != nil {
				return err
			}
		}
		o, err = scanOrganization(tx.QueryRowContext(ctx, orgSelect+" WHERE o.id=?", u.ID, id))
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, o)
}

func organizationAccess(ctx context.Context, q arQuery, id string, u user, write bool) (organization, error) {
	o, err := scanOrganization(q.QueryRowContext(ctx, orgSelect+" WHERE o.id=?", u.ID, id))
	if err != nil {
		return o, databaseError(err)
	}
	if o.canManage(u) || (!write && o.Role != "") {
		return o, nil
	}
	return o, denied()
}

func (o organization) canManage(u user) bool {
	return u.Role == "admin" || (o.Role == "owner" && u.Role == "mentor")
}

func pageOffset(r *http.Request, key string, fallback int) int {
	value, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil || value < 0 {
		return fallback
	}
	return value
}

func (a *app) organizationDetail(w http.ResponseWriter, r *http.Request, u user) error {
	ctx := r.Context()
	limit, offset := pagination(r)
	response := struct {
		organization
		Members         []membership     `json:"members"`
		Assignments     []taskAssignment `json:"assignments"`
		MemberCount     int              `json:"memberCount"`
		AssignmentCount int              `json:"assignmentCount"`
		CanManage       bool             `json:"canManage"`
	}{}
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		o, err := organizationAccess(ctx, tx, r.PathValue("id"), u, false)
		if err != nil {
			return err
		}
		response.organization = o
		response.CanManage = o.canManage(u)
		taskID := r.URL.Query().Get("taskId")
		if taskID != "" && !response.CanManage {
			return denied()
		}
		if err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM members WHERE organization_id=?),
			(SELECT count(*) FROM assignments WHERE organization_id=?)`, o.ID, o.ID).Scan(&response.MemberCount, &response.AssignmentCount); err != nil {
			return err
		}
		// A class can see its roster. Only the organizer sees work status for a
		// selected assignment. The roster does not grant access to the work itself.
		response.Members, err = readRows(ctx, tx, `SELECT m.user_id,u.username,m.role,m.duty,
			COALESCE(rel.status,''), COALESCE(rel.requested_by,''),
			CASE WHEN a.task_id IS NULL THEN '' WHEN mc.task_version IS NOT NULL THEN 'completed' ELSE COALESCE(`+visibleRating+`, s.status,
				CASE WHEN p.task_id IS NULL THEN 'not_started' ELSE 'in_progress' END) END,
			COALESCE(mc.task_version,s.task_version,0),
			CASE WHEN mc.task_version IS NULL AND (? OR (rel.status='confirmed' AND s.evaluation<>'manual')
                OR `+reviewEligibility+` OR EXISTS(SELECT 1 FROM reviews r WHERE r.submission_id=s.id AND r.reviewer_id=?)) THEN COALESCE(s.id,'') ELSE '' END
			FROM members m JOIN users u ON u.id=m.user_id
			LEFT JOIN mentors rel ON ? AND rel.mentor_id=? AND rel.student_id=m.user_id
			LEFT JOIN assignments a ON a.organization_id=m.organization_id AND a.task_id=? AND m.role<>'owner'
			LEFT JOIN submissions s ON s.id=(SELECT id FROM submissions
				WHERE user_id=m.user_id AND task_id=a.task_id AND task_version>=a.task_version
				ORDER BY task_version DESC,created_at DESC,id DESC LIMIT 1)
			LEFT JOIN rating_rounds rr ON rr.submission_id=s.id
			LEFT JOIN completions mc ON mc.user_id=m.user_id AND mc.task_id=a.task_id AND mc.task_version=(
                SELECT max(c.task_version) FROM completions c JOIN content_work_history h ON h.id=c.task_id AND h.task_version=c.task_version
                WHERE c.user_id=m.user_id AND c.task_id=a.task_id AND c.task_version>=a.task_version
                  AND json_extract(h.payload,'$.evaluation') IN ('micro','local'))
            LEFT JOIN progress p ON p.task_id=a.task_id AND p.user_id=m.user_id AND p.task_version>=a.task_version
			WHERE m.organization_id=? ORDER BY u.username,u.id LIMIT ? OFFSET ?`, func(rows *sql.Rows) (membership, error) {
			var v membership
			err := rows.Scan(&v.UserID, &v.Username, &v.Role, &v.Duty, &v.MentorStatus, &v.RequestedBy, &v.WorkStatus, &v.WorkVersion, &v.SubmissionID)
			return v, err
		}, u.Role == "admin", u.ID, u.ID, response.CanManage, u.ID, taskID, o.ID, limit, pageOffset(r, "memberOffset", offset))
		if err != nil {
			return err
		}
		response.Assignments, err = readRows(ctx, tx, `SELECT task_id,task_version FROM assignments WHERE organization_id=? ORDER BY task_id LIMIT ? OFFSET ?`,
			func(rows *sql.Rows) (taskAssignment, error) {
				var v taskAssignment
				err := rows.Scan(&v.TaskID, &v.TaskVersion)
				return v, err
			}, o.ID, limit, pageOffset(r, "assignmentOffset", offset))
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, response)
}

func (a *app) assignTask(w http.ResponseWriter, r *http.Request, u user) error {
	ctx := r.Context()
	var result taskAssignment
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		o, err := organizationAccess(ctx, tx, r.PathValue("id"), u, true)
		if err != nil {
			return err
		}
		task, err := snapshot(ctx, tx, r.PathValue("taskId"), 0)
		if err != nil {
			return err
		}
		result = taskAssignment{task.ID, task.TaskVersion}
		change, err := tx.ExecContext(ctx, `INSERT INTO assignments VALUES(?,?,?) ON CONFLICT(organization_id,task_id)
			DO UPDATE SET task_version=excluded.task_version WHERE assignments.task_version<>excluded.task_version`, o.ID, task.ID, task.TaskVersion)
		if err != nil {
			return err
		}
		if n, err := change.RowsAffected(); err != nil || n == 0 {
			return err
		}
		return notifyAssignments(ctx, tx, o.ID, task.ID, "")
	})
	if err != nil {
		return err
	}
	return respond(w, 200, result)
}

// Send one notice per new assignment or new member. Ignore unpublished work
// for late joiners and use the title the organizer originally assigned.
func notifyAssignments(ctx context.Context, tx *sql.Tx, orgID, taskID, studentID string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO notifications(user_id,kind,message,task_id,organization_id)
		SELECT m.user_id,'assignment',o.title||' 布置了《'||json_extract(h.payload,'$.title')||'》',a.task_id,o.id
		FROM organizations o JOIN members m ON m.organization_id=o.id AND m.role<>'owner'
		JOIN assignments a ON a.organization_id=o.id
		JOIN content_work_history h ON h.id=a.task_id AND h.task_version=a.task_version
		JOIN content_records c ON c.id=a.task_id AND c.kind IN ('tasks','projects') AND c.deleted=0
		WHERE o.id=? AND (?='' OR a.task_id=?) AND (?='' OR m.user_id=?)`,
		orgID, taskID, taskID, studentID, studentID)
	return err
}

func (a *app) editMember(w http.ResponseWriter, r *http.Request, u user) error {
	var input struct {
		Role string `json:"role"`
		Duty string `json:"duty"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if (input.Role != "member" && input.Role != "leader") || len(input.Duty) > 4000 {
		return bad("成员角色或分工说明不正确。")
	}
	ctx := r.Context()
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		o, err := organizationAccess(ctx, tx, r.PathValue("id"), u, true)
		if err != nil {
			return err
		}
		v, err := tx.ExecContext(ctx, "UPDATE members SET role=?,duty=? WHERE organization_id=? AND user_id=? AND role<>'owner'", input.Role, input.Duty, o.ID, r.PathValue("userId"))
		if err != nil {
			return err
		}
		count, err := v.RowsAffected()
		if err != nil {
			return err
		}
		if count == 0 {
			return missing()
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

type notification struct {
	QuestionID     int64   `json:"questionId,omitempty"`
	JobID          string  `json:"jobId,omitempty"`
	ID             int64   `json:"id"`
	Kind           string  `json:"kind"`
	Message        string  `json:"message"`
	SubmissionID   string  `json:"submissionId,omitempty"`
	TaskID         string  `json:"taskId,omitempty"`
	OrganizationID string  `json:"organizationId,omitempty"`
	ReadAt         *string `json:"readAt"`
	CreatedAt      string  `json:"createdAt"`
}

// The learning map needs two previews, not the full inbox or reply bodies.
func (a *app) notificationSummary(w http.ResponseWriter, r *http.Request, u user, unread int) error {
	type preview struct {
		ID      int64  `json:"id"`
		Message string `json:"message"`
		JobID   string `json:"jobId,omitempty"`
		TaskID  string `json:"taskId,omitempty"`
	}
	items, err := readRows(r.Context(), a.db, `
        SELECT id,message,COALESCE(job_id,''),task_id FROM notifications
        WHERE user_id=?1 AND read_at IS NULL AND id IN (
            SELECT max(id) FROM notifications WHERE user_id=?1 AND job_id IS NOT NULL
            UNION ALL
            SELECT max(id) FROM notifications WHERE user_id=?1 AND kind='assignment' AND read_at IS NULL
        )`, func(rows *sql.Rows) (preview, error) {
		var v preview
		err := rows.Scan(&v.ID, &v.Message, &v.JobID, &v.TaskID)
		return v, err
	}, u.ID)
	if err != nil {
		return err
	}
	var assigned int
	if err := a.db.QueryRowContext(r.Context(), "SELECT count(*) FROM notifications WHERE user_id=? AND kind='assignment' AND read_at IS NULL", u.ID).Scan(&assigned); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"items": items, "unreadQuestions": unread, "assignmentCount": assigned})
}

func (a *app) notifications(w http.ResponseWriter, r *http.Request, u user) error {
	var unread int
	if err := a.db.QueryRowContext(r.Context(), "SELECT count(*) FROM notifications WHERE user_id=? AND question_id IS NOT NULL AND read_at IS NULL", u.ID).Scan(&unread); err != nil {
		return err
	}
	if r.URL.Query().Get("summary") == "1" {
		return a.notificationSummary(w, r, u, unread)
	}
	limit, offset := pagination(r)
	items, err := readRows(r.Context(), a.db, `SELECT id,kind,message,COALESCE(submission_id,''),read_at,created_at,task_id,COALESCE(organization_id,''),COALESCE(job_id,''),COALESCE(question_id,0)
		FROM notifications n WHERE user_id=?
        AND (kind<>'review_requested' OR EXISTS(SELECT 1 FROM manual_review_assignments a
            WHERE a.submission_id=n.submission_id AND a.reviewer_id=n.user_id))
        AND (kind<>'review_unassigned' OR ?)
        AND (kind<>'task_comment' OR ? OR NOT EXISTS (
             SELECT 1 FROM submissions s WHERE s.id=n.submission_id AND s.evaluation='manual' AND s.user_id<>n.user_id
               AND NOT EXISTS (SELECT 1 FROM reviews r WHERE r.submission_id=s.id AND r.reviewer_id=n.user_id)
               AND NOT EXISTS (SELECT 1 FROM manual_review_assignments a WHERE a.submission_id=s.id AND a.reviewer_id=n.user_id)
        ))
        ORDER BY id DESC LIMIT ? OFFSET ?`, func(rows *sql.Rows) (notification, error) {
		var v notification
		err := rows.Scan(&v.ID, &v.Kind, &v.Message, &v.SubmissionID, &v.ReadAt, &v.CreatedAt, &v.TaskID, &v.OrganizationID, &v.JobID, &v.QuestionID)
		return v, err
	}, u.ID, u.Role == "admin", u.Role == "admin", limit, offset)
	if err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"items": items, "unreadQuestions": unread})
}

func (a *app) notificationRead(w http.ResponseWriter, r *http.Request, u user) error {
	result, err := a.db.ExecContext(r.Context(), `UPDATE notifications SET read_at=COALESCE(read_at,strftime('%Y-%m-%dT%H:%M:%fZ','now'))
		WHERE id=? AND user_id=? AND (?3='' OR question_id=?3)`, r.PathValue("id"), u.ID, r.URL.Query().Get("questionId"))
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return missing()
	}
	w.WriteHeader(204)
	return nil
}
