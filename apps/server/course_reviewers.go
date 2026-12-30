package main

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
)

type reviewTask struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Waiting   int    `json:"waiting"`
	Reviewers string `json:"reviewers"`
}

// Include outstanding work on retired versions. A course edit must never
// strand previously submitted work or prevent an old grant being revoked.
func reviewTaskList(ctx context.Context, q rowsQuery) ([]reviewTask, error) {
	return readRows(ctx, q, `WITH tasks AS (
        SELECT id FROM content_records WHERE kind IN ('tasks','projects') AND deleted=0
                AND json_extract(payload,'$.evaluation')='manual'
        UNION SELECT task_id FROM submissions WHERE status='pending_review' AND evaluation='manual'
        UNION SELECT task_id FROM course_reviewers
    )
    SELECT t.id,COALESCE((SELECT json_extract(payload,'$.title') FROM content_records
                WHERE kind IN ('tasks','projects') AND id=t.id AND deleted=0 LIMIT 1),
                (SELECT json_extract(s.snapshot,'$.title') FROM submissions s WHERE s.task_id=t.id ORDER BY s.created_at DESC LIMIT 1),t.id),
        (SELECT COUNT(*) FROM submissions s WHERE s.task_id=t.id AND s.status='pending_review'
           AND s.evaluation='manual' AND NOT EXISTS(SELECT 1 FROM manual_review_assignments a WHERE a.submission_id=s.id)) waiting,
        COALESCE((SELECT group_concat(u.username,'、') FROM course_reviewers r JOIN users u ON u.id=r.reviewer_id WHERE r.task_id=t.id),'')
        FROM tasks t ORDER BY waiting DESC,t.id`, func(rows *sql.Rows) (reviewTask, error) {
		var item reviewTask
		err := rows.Scan(&item.ID, &item.Title, &item.Waiting, &item.Reviewers)
		return item, err
	})
}

func (a *app) reviewTasks(w http.ResponseWriter, r *http.Request, _ user) error {
	items, err := reviewTaskList(r.Context(), a.db)
	if err != nil {
		return err
	}
	return writeList(w, items)
}

func (a *app) editReviewTasks(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct {
		TaskIDs []string `json:"taskIds"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if in.TaskIDs == nil {
		return bad("请选择课程或提交空列表取消授权。")
	}
	id, ctx := r.PathValue("id"), r.Context()
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		target, err := a.loadUser(ctx, tx, id)
		if err != nil {
			return databaseError(err)
		}
		if target.Role == "guest" {
			return denied()
		}
		tasks, err := reviewTaskList(ctx, tx)
		if err != nil {
			return err
		}
		valid := make(map[string]bool, len(tasks))
		for _, item := range tasks {
			valid[item.ID] = true
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM course_reviewers WHERE reviewer_id=?", id); err != nil {
			return err
		}
		for _, task := range in.TaskIDs {
			if !valid[task] {
				return bad("关卡不属于人工评审任务，或列表中有重复项。")
			}
			delete(valid, task)
			if _, err := tx.ExecContext(ctx, "INSERT INTO course_reviewers(task_id,reviewer_id) VALUES(?,?)", task, id); err != nil {
				return err
			}
		}
		if err := reroutePending(ctx, tx, ""); err != nil {
			return err
		}
		return audited(ctx, tx, u, "course.reviewers", id, strings.Join(in.TaskIDs, ","))
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
