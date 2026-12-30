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
	var reviewer *fallbackReviewer
	var value fallbackReviewer
	err = a.db.QueryRowContext(r.Context(), `SELECT u.id,u.username FROM manual_review_fallback f JOIN users u ON u.id=f.reviewer_id`).Scan(&value.ID, &value.Username)
	if err == nil {
		reviewer = &value
	} else if err != sql.ErrNoRows {
		return err
	}
	return respond(w, 200, map[string]any{"items": items, "fallbackReviewer": reviewer})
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

type fallbackReviewer struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

func (a *app) editReviewFallback(w http.ResponseWriter, r *http.Request, actor user) error {
	var input struct {
		ReviewerID *string `json:"reviewerId"`
		PreviousID string  `json:"previousId"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if input.ReviewerID == nil {
		return bad("请选择全站默认评审人，传入空字符串可取消设置。")
	}
	ctx, next := r.Context(), *input.ReviewerID
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		var previous string
		if err := tx.QueryRowContext(ctx, "SELECT COALESCE((SELECT reviewer_id FROM manual_review_fallback),'')").Scan(&previous); err != nil {
			return err
		}
		if previous == next {
			return nil
		}
		if previous != input.PreviousID {
			return conflict("全站默认评审人已变更，请刷新后再操作。")
		}
		if next == "" {
			if _, err := tx.ExecContext(ctx, "DELETE FROM manual_review_fallback WHERE singleton=1"); err != nil {
				return err
			}
		} else {
			current, err := a.loadUser(ctx, tx, next)
			if err != nil {
				return databaseError(err)
			}
			if current.Role == "guest" {
				return denied()
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO manual_review_fallback(singleton,reviewer_id) VALUES(1,?)
                ON CONFLICT(singleton) DO UPDATE SET reviewer_id=excluded.reviewer_id`, next); err != nil {
				return err
			}
		}
		if err := reroutePending(ctx, tx, ""); err != nil {
			return err
		}
		return audited(ctx, tx, actor, "review.fallback", next, "previous="+previous)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
