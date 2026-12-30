package main

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
)

type mentorCandidate struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	XP       int    `json:"xp"`
}

// A username search is literal (including "_" and "."). Only return the
// fields needed for choosing a peer, never account roles, contact or GitHub data.
func (a *app) mentorCandidates(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	params := r.URL.Query()
	term := strings.TrimSpace(params.Get("q"))
	if len(term) > 80 {
		return bad("用户名最多 80 个字符。")
	}
	student := params.Get("student")
	if student != "" && student != "true" && student != "false" {
		return bad("请选择拜师或收徒。")
	}
	limit, offset := pagination(r)
	limit = min(limit, 10)
	// Role and XP are loaded from the authenticated session on every request.
	// Both directions of an existing link are unavailable, even after XP changes.
	items, err := readRows(r.Context(), a.db, `
        WITH people AS (
           SELECT u.id,u.username,COALESCE((SELECT SUM(amount) FROM xp_ledger WHERE user_id=u.id),0) xp
           FROM users u
           WHERE u.id<>?1 AND u.merged_into IS NULL AND u.role<>'guest' AND u.username IS NOT NULL
           AND instr(lower(u.username),lower(?2))>0
           AND NOT EXISTS (SELECT 1 FROM mentors m WHERE m.status<>'ended' AND (
                (m.student_id=?1 AND m.mentor_id=u.id) OR (m.mentor_id=?1 AND m.student_id=u.id)))
        )
        SELECT id,username,xp FROM people
        WHERE CASE WHEN ?3 THEN xp<?4 ELSE xp>?4 END
        ORDER BY (username=?2 COLLATE NOCASE) DESC, (instr(lower(username),lower(?2))=1) DESC,
                 abs(xp-?4),username COLLATE NOCASE,id LIMIT ?5 OFFSET ?6`,
		func(rows *sql.Rows) (mentorCandidate, error) {
			var person mentorCandidate
			err := rows.Scan(&person.ID, &person.Username, &person.XP)
			return person, err
		}, u.ID, term, student == "true", u.XP, limit+1, offset)
	if err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"items": items[:min(len(items), limit)], "hasMore": len(items) > limit, "myXP": u.XP})
}

// Recheck inside the write transaction. Candidate lists and pending invitations
// can become stale. After confirmation, graduation is checked separately.
func (a *app) checkMentorXP(ctx context.Context, tx *sql.Tx, mentorID, studentID string) error {
	mentor, err := a.loadUser(ctx, tx, mentorID)
	if err != nil {
		return databaseError(err)
	}
	student, err := a.loadUser(ctx, tx, studentID)
	if err != nil {
		return databaseError(err)
	}
	if mentor.Role == "guest" || student.Role == "guest" || mentor.ID == student.ID {
		return denied()
	}
	if mentor.XP <= student.XP {
		return failure{409, "MENTOR_XP_REQUIRED", "师父的云端 XP 须高于徒弟。请刷新后重新选择。"}
	}
	var reverse bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mentors WHERE student_id=? AND mentor_id=? AND status<>'ended')`, mentorID, studentID).Scan(&reverse); err != nil {
		return err
	}
	if reverse {
		return conflict("双方已有师徒关系或待处理的申请，请先处理原关系。")
	}
	return nil
}

type mentorRelation struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	XP          int    `json:"xp"`
	StudentID   string `json:"studentId"`
	MentorID    string `json:"mentorId"`
	RequestedBy string `json:"requestedBy"`
	Status      string `json:"status"`
}

func (a *app) mentors(w http.ResponseWriter, r *http.Request, u user) error {
	limit, offset := pagination(r)
	items, err := readRows(r.Context(), a.db, `SELECT other.id,other.username,COALESCE((SELECT sum(amount) FROM xp_ledger WHERE user_id=other.id),0),m.student_id,m.mentor_id,m.requested_by,m.status
		FROM mentors m JOIN users other ON other.id=CASE WHEN m.student_id=? THEN m.mentor_id ELSE m.student_id END
		WHERE (m.student_id=? OR m.mentor_id=?) AND (NOT ? OR m.status<>'ended') ORDER BY (m.status='pending') DESC,m.status,other.username,m.mentor_id LIMIT ? OFFSET ?`,
		func(rows *sql.Rows) (mentorRelation, error) {
			var item mentorRelation
			err := rows.Scan(&item.ID, &item.Username, &item.XP, &item.StudentID, &item.MentorID, &item.RequestedBy, &item.Status)
			return item, err
		}, u.ID, u.ID, u.ID, r.URL.Query().Get("active") == "1", limit, offset)
	if err != nil {
		return err
	}
	return writeList(w, items)
}

func (a *app) requestMentor(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	var input struct {
		Username string `json:"username"`
		UserID   string `json:"userId,omitempty"`
		Student  bool   `json:"student,omitempty"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	ctx := r.Context()
	var item mentorRelation
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		name := strings.TrimSpace(input.Username)
		if name == "" && input.UserID == "" {
			return bad("请先选择一位同学。")
		}
		// New clients send the selected ID. Keep exact-name requests from
		// installed clients, subject to the same checks as a picked candidate.
		err := tx.QueryRowContext(ctx, `SELECT id,username,COALESCE((SELECT sum(amount) FROM xp_ledger WHERE user_id=users.id),0)
            FROM users WHERE role<>'guest' AND merged_into IS NULL AND (?1='' OR id=?1) AND (?2='' OR username=?2)`, input.UserID, name).
			Scan(&item.ID, &item.Username, &item.XP)
		if err != nil {
			return databaseError(err)
		}
		if item.ID == u.ID {
			return bad("不能建立自我师徒关系。")
		}
		item.StudentID, item.MentorID = u.ID, item.ID
		if input.Student {
			item.StudentID, item.MentorID = item.ID, u.ID
		}
		if err := a.checkMentorXP(ctx, tx, item.MentorID, item.StudentID); err != nil {
			return err
		}
		change, err := tx.ExecContext(ctx, `INSERT INTO mentors VALUES(?,?,?,'pending')
			ON CONFLICT(student_id,mentor_id) DO UPDATE SET requested_by=excluded.requested_by,status='pending'
			WHERE mentors.status='ended'`, item.StudentID, item.MentorID, u.ID)
		if err != nil {
			return err
		}
		count, err := change.RowsAffected()
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, "SELECT status,requested_by FROM mentors WHERE student_id=? AND mentor_id=?",
			item.StudentID, item.MentorID).Scan(&item.Status, &item.RequestedBy); err != nil {
			return err
		}
		if count > 0 {
			text := u.Username + " 想拜你为师。"
			if input.Student {
				text = u.Username + " 邀请你成为徒弟。"
			}
			return notify(ctx, tx, item.ID, "mentor_request", text, "")
		}
		return nil
	})
	if err != nil {
		return err
	}
	return respond(w, 201, item)
}

func (a *app) updateMentor(w http.ResponseWriter, r *http.Request, u user) error {
	var input struct {
		Status string `json:"status"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if input.Status != "confirmed" && input.Status != "ended" {
		return bad("请选择确认或解除师徒关系。")
	}
	ctx := r.Context()
	other := r.PathValue("id")
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		var student, mentor, requestedBy, status string
		err := tx.QueryRowContext(ctx, `SELECT student_id,mentor_id,requested_by,status FROM mentors
			WHERE (student_id=? AND mentor_id=?) OR (student_id=? AND mentor_id=?)
			ORDER BY (status='ended'), CASE WHEN status='pending' AND requested_by<>? THEN 0 ELSE 1 END LIMIT 1`,
			u.ID, other, other, u.ID, u.ID).Scan(&student, &mentor, &requestedBy, &status)
		if err != nil {
			return databaseError(err)
		}
		if input.Status == "confirmed" {
			if status == "confirmed" {
				return nil
			}
			if status != "pending" || requestedBy == u.ID {
				return denied()
			}
			if err := a.checkMentorXP(ctx, tx, mentor, student); err != nil {
				return err
			}
		}
		if status == input.Status {
			return nil
		}
		_, err = tx.ExecContext(ctx, "UPDATE mentors SET status=? WHERE student_id=? AND mentor_id=?", input.Status, student, mentor)
		if err != nil {
			return err
		}
		if err := reroutePending(ctx, tx, student); err != nil {
			return err
		}
		text := u.Username + " 已确认师徒关系。"
		if input.Status == "ended" {
			text = u.Username + " 已解除师徒关系。"
			if status == "pending" {
				text = u.Username + " 已结束这次师徒申请。"
			}
		}
		return notify(ctx, tx, other, "mentor_updated", text, "")
	})
	if err != nil {
		return err
	}
	return respond(w, 200, map[string]string{"status": input.Status})
}
