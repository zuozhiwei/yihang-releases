package main

import (
	"context"
	"database/sql"
	"net/http"
)

// Evaluate each pair independently, never a single "level" for an entire
// account. A retired version still matters while that student has work
// awaiting review on it. A newer completion covers an older one for graduation.
func graduateMentors(ctx context.Context, tx *sql.Tx, changedUser string) error {
	pairs, err := readRows(ctx, tx, `WITH pairs AS (
        SELECT m.student_id,m.mentor_id,s.username student_name,t.username mentor_name,
               COALESCE((SELECT SUM(amount) FROM xp_ledger WHERE user_id=m.student_id),0) sx,
               COALESCE((SELECT SUM(amount) FROM xp_ledger WHERE user_id=m.mentor_id),0) mx
          FROM mentors m JOIN users s ON s.id=m.student_id JOIN users t ON t.id=m.mentor_id
         WHERE m.status='confirmed' AND (?1='' OR m.student_id=?1 OR m.mentor_id=?1)
    )
    SELECT student_id,mentor_id,student_name,mentor_name,sx,mx FROM pairs p
    WHERE sx>=mx AND NOT EXISTS (
        SELECT 1 FROM completions c WHERE c.user_id=p.mentor_id
        AND (EXISTS(SELECT 1 FROM content_records r WHERE r.kind IN ('tasks','projects')
              AND r.id=c.task_id AND r.deleted=0 AND json_extract(r.payload,'$.taskVersion')=c.task_version)
          OR EXISTS(SELECT 1 FROM submissions s WHERE s.user_id=p.student_id AND s.task_id=c.task_id
              AND s.task_version=c.task_version AND s.evaluation='manual' AND s.status='pending_review'))
        AND NOT EXISTS(SELECT 1 FROM completions own WHERE own.user_id=p.student_id
               AND own.task_id=c.task_id AND own.task_version>=c.task_version)
    )`, func(rows *sql.Rows) (graduation, error) {
		var g graduation
		err := rows.Scan(&g.StudentID, &g.MentorID, &g.StudentName, &g.MentorName, &g.StudentXP, &g.MentorXP)
		return g, err
	}, changedUser)
	if err != nil {
		return err
	}
	for _, g := range pairs {
		if _, err := tx.ExecContext(ctx, `UPDATE mentors SET status='ended' WHERE student_id=? AND mentor_id=? AND status='confirmed'`, g.StudentID, g.MentorID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO mentor_graduations(student_id,mentor_id,student_xp,mentor_xp) VALUES(?,?,?,?)`, g.StudentID, g.MentorID, g.StudentXP, g.MentorXP); err != nil {
			return err
		}
		if err := notify(ctx, tx, g.StudentID, "mentor_graduated", "你已从 "+g.MentorName+" 出师。学习记录和评审反馈已保留。", ""); err != nil {
			return err
		}
		if err := notify(ctx, tx, g.MentorID, "mentor_graduated", "你的徒弟 "+g.StudentName+" 已出师。感谢你的指导！", ""); err != nil {
			return err
		}
	}
	return nil
}

type graduation struct {
	ID          int64  `json:"id"`
	StudentID   string `json:"studentId"`
	MentorID    string `json:"mentorId"`
	StudentName string `json:"studentName"`
	MentorName  string `json:"mentorName"`
	StudentXP   int    `json:"studentXP"`
	MentorXP    int    `json:"mentorXP"`
	GraduatedAt string `json:"graduatedAt"`
}

func (a *app) graduations(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	limit, offset := pagination(r)
	items, err := readRows(r.Context(), a.db, `SELECT g.id,g.student_id,g.mentor_id,s.username,t.username,g.student_xp,g.mentor_xp,g.graduated_at
        FROM mentor_graduations g JOIN users s ON s.id=g.student_id JOIN users t ON t.id=g.mentor_id
        WHERE g.student_id=? OR g.mentor_id=? ORDER BY g.id DESC LIMIT ? OFFSET ?`, func(rows *sql.Rows) (graduation, error) {
		var g graduation
		err := rows.Scan(&g.ID, &g.StudentID, &g.MentorID, &g.StudentName, &g.MentorName, &g.StudentXP, &g.MentorXP, &g.GraduatedAt)
		return g, err
	}, u.ID, u.ID, limit+1, offset)
	if err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"items": items[:min(len(items), limit)], "hasMore": len(items) > limit})
}
