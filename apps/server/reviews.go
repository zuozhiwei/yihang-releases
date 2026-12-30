package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"

	"allstack/internal/content"
)

type ordinaryReview struct {
	ReviewerID string           `json:"reviewerId"`
	Reviewer   string           `json:"reviewer"`
	Decision   string           `json:"decision"`
	Feedback   string           `json:"feedback"`
	CreatedAt  string           `json:"createdAt"`
	Grade      *assignmentGrade `json:"grade,omitempty"`
}

func loadReview(ctx context.Context, q arQuery, id string) (*ordinaryReview, error) {
	var v ordinaryReview
	var points *int
	var scores []byte
	err := q.QueryRowContext(ctx, `SELECT r.reviewer_id,u.username,r.decision,r.feedback,r.created_at,s.automatic_points,r.scores
		FROM reviews r JOIN users u ON u.id=r.reviewer_id JOIN submissions s ON s.id=r.submission_id WHERE r.submission_id=?`, id).
		Scan(&v.ReviewerID, &v.Reviewer, &v.Decision, &v.Feedback, &v.CreatedAt, &points, &scores)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err == nil {
		v.Grade, err = readGrade(points, scores)
	}
	return &v, err
}

// Manual work is visible to its current assignees or the reviewer who
// already graded it. A mentor relationship alone cannot unlock the work.
const reviewEligibility = `EXISTS(SELECT 1 FROM manual_review_assignments a
   WHERE a.submission_id=s.id AND a.reviewer_id=?)`

func mayReview(ctx context.Context, tx *sql.Tx, s submission, actor user) (bool, error) {
	if s.UserID == actor.ID || actor.Role == "guest" || s.Status != "pending_review" || s.Evaluation != "manual" {
		return false, nil
	}
	targets, err := reviewTargets(ctx, tx, s.ID)
	if err != nil {
		return false, err
	}
	for _, target := range targets {
		if target.ID == actor.ID {
			var assigned bool
			err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM manual_review_assignments WHERE submission_id=? AND reviewer_id=? AND source=?)`, s.ID, actor.ID, target.Source).Scan(&assigned)
			return assigned, err
		}
	}
	return false, nil
}

func submissionAccess(ctx context.Context, q arQuery, s submission, u user) (bool, error) {
	if u.ID == s.UserID || u.Role == "admin" {
		return true, nil
	}
	var related bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM reviews WHERE submission_id=?1 AND reviewer_id=?2
        UNION ALL SELECT 1 FROM manual_review_assignments WHERE submission_id=?1 AND reviewer_id=?2
		UNION ALL SELECT 1 FROM mentors WHERE ?3<>'manual' AND student_id=?4 AND mentor_id=?2 AND status='confirmed'
		UNION ALL SELECT 1 FROM rating_assignments ra JOIN rating_rounds rr ON rr.id=ra.round_id
		WHERE rr.submission_id=?1 AND ra.reviewer_id=?2)`, s.ID, u.ID, s.Evaluation, s.UserID).Scan(&related)
	return related, err
}

func (a *app) listReviews(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return writeList(w, []submission{})
	}
	limit, offset := pagination(r)
	items, err := readRows(r.Context(), a.db, selectSubmission+` WHERE s.status='pending_review' AND s.evaluation='manual'
		AND s.user_id<>? AND `+reviewEligibility+` ORDER BY (s.id=?) DESC,s.created_at,s.id LIMIT ? OFFSET ?`,
		listSummary, u.ID, u.ID, r.URL.Query().Get("focus"), limit, offset)
	if err != nil {
		return err
	}
	return writeList(w, items)
}

func (a *app) review(w http.ResponseWriter, r *http.Request, u user) error {
	var input struct {
		Decision string       `json:"decision"`
		Feedback string       `json:"feedback"`
		Scores   reviewScores `json:"scores"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if input.Decision != "passed" && input.Decision != "changes_requested" {
		return bad("请选择通过或需要修改。")
	}
	if strings.TrimSpace(input.Feedback) == "" || len(input.Feedback) > 6000 {
		return bad("请填写评审反馈，最多 6000 字节。")
	}
	ctx := r.Context()
	id := r.PathValue("id")
	var result *ordinaryReview
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		sub, err := loadSubmission(ctx, tx, id)
		if err != nil {
			return err
		}
		if sub.UserID == u.ID || u.Role == "guest" {
			return denied()
		}
		if sub.Status != "pending_review" {
			result, err = loadReview(ctx, tx, id)
			if err != nil {
				return err
			}
			if result != nil && result.ReviewerID == u.ID {
				var saved reviewScores
				if result.Grade != nil {
					saved = result.Grade.reviewScores
				}
				if result.Decision == input.Decision && result.Feedback == input.Feedback && reflect.DeepEqual(saved, input.Scores) {
					return nil
				}
				return conflict("该评审结论已保存。")
			}
			return denied()
		}
		eligible, err := mayReview(ctx, tx, sub, u)
		if err != nil {
			return err
		}
		if !eligible {
			return denied()
		}
		if sub.Grade == nil {
			sub.Grade = &assignmentGrade{}
		}
		if err := sub.Grade.addScores(input.Scores); err != nil {
			return err
		}
		scores, err := json.Marshal(input.Scores)
		if err != nil {
			return err
		}
		change, err := tx.ExecContext(ctx, "UPDATE submissions SET status=? WHERE id=? AND status='pending_review'", input.Decision, id)
		if err != nil {
			return err
		}
		changed, err := change.RowsAffected()
		if err != nil {
			return err
		}
		if changed != 1 {
			return conflict("此作品已经评审。")
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO reviews(submission_id,reviewer_id,decision,feedback,scores) VALUES(?,?,?,?,?)", id, u.ID, input.Decision, input.Feedback, scores); err != nil {
			return err
		}
		if err := closeReview(ctx, tx, id); err != nil {
			return err
		}
		if input.Decision == "passed" {
			var task content.Record
			if err := json.Unmarshal(sub.Snapshot, &task); err != nil {
				return err
			}
			if err := complete(ctx, tx, sub.UserID, task); err != nil {
				return err
			}
		} else if err := refreshMentoring(ctx, tx, sub.UserID); err != nil {
			// Returning retired work can remove the last outstanding skill.
			return err
		}
		if err := notify(ctx, tx, sub.UserID, "review_completed", "作品收到一份评审反馈。", id); err != nil {
			return err
		}
		result, err = loadReview(ctx, tx, id)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, result)
}

func notify(ctx context.Context, tx *sql.Tx, userID, kind, message, submissionID string) error {
	var reference any
	if submissionID != "" {
		reference = submissionID
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO notifications(user_id,kind,message,submission_id) VALUES(?,?,?,?)", userID, kind, message, reference)
	return err
}

type taskComment struct {
	ID        int64  `json:"id"`
	UserID    string `json:"userId"`
	Username  string `json:"username"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
}

const selectComment = `SELECT c.id,c.user_id,COALESCE(u.username,'游客'),c.body,c.created_at
	FROM comments c JOIN users u ON c.user_id=u.id`

func scanComment(row scanner) (taskComment, error) {
	var v taskComment
	err := row.Scan(&v.ID, &v.UserID, &v.Username, &v.Body, &v.CreatedAt)
	return v, err
}

func (a *app) comments(w http.ResponseWriter, r *http.Request, u user) error {
	limit, offset := pagination(r)
	ctx := r.Context()
	var items []taskComment
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		s, err := loadSubmission(ctx, tx, r.PathValue("id"))
		if err != nil {
			return err
		}
		allowed, err := submissionAccess(ctx, tx, s, u)
		if err != nil {
			return err
		}
		if !allowed {
			return denied()
		}
		items, err = readRows(ctx, tx, selectComment+` WHERE c.submission_id=? ORDER BY c.id DESC LIMIT ? OFFSET ?`,
			func(rows *sql.Rows) (taskComment, error) { return scanComment(rows) }, s.ID, limit, offset)
		return err
	})
	if err != nil {
		return err
	}
	return writeList(w, items)
}

func (a *app) comment(w http.ResponseWriter, r *http.Request, u user) error {
	var input struct {
		Body           string `json:"body"`
		IdempotencyKey string `json:"idempotencyKey"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if input.Body == "" || len(input.Body) > 4000 || len(input.IdempotencyKey) < 12 || len(input.IdempotencyKey) > 128 {
		return bad("请填写留言及幂等键。")
	}
	ctx := r.Context()
	var item taskComment
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		s, err := loadSubmission(ctx, tx, r.PathValue("id"))
		if err != nil {
			return err
		}
		allowed, err := submissionAccess(ctx, tx, s, u)
		if err != nil {
			return err
		}
		if !allowed {
			return denied()
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO comments(submission_id,user_id,body,idempotency_key)
			VALUES(?,?,?,?) ON CONFLICT DO NOTHING`, s.ID, u.ID, input.Body, input.IdempotencyKey)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		item, err = scanComment(tx.QueryRowContext(ctx, selectComment+" WHERE c.submission_id=? AND c.user_id=? AND c.idempotency_key=?", s.ID, u.ID, input.IdempotencyKey))
		if err != nil {
			return err
		}
		if item.Body != input.Body {
			return conflict("留言幂等键已用于其他内容。")
		}
		if changed > 0 {
			if s.UserID != u.ID {
				return notify(ctx, tx, s.UserID, "task_comment", "作品收到一条新留言。", s.ID)
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO notifications(user_id,kind,message,submission_id)
				SELECT recipient,'task_comment','作品有一条新留言。',? FROM (
				SELECT reviewer_id AS recipient FROM manual_review_assignments WHERE submission_id=?
                UNION SELECT mentor_id FROM mentors WHERE student_id=? AND status='confirmed' AND ?<>'manual'
				UNION SELECT reviewer_id FROM reviews WHERE submission_id=?
				UNION SELECT reviewer_id FROM rating_assignments ra JOIN rating_rounds rr ON rr.id=ra.round_id WHERE rr.submission_id=?
				UNION SELECT user_id FROM comments WHERE submission_id=? AND ?<>'manual') WHERE recipient<>?`, s.ID, s.ID, u.ID, s.Evaluation, s.ID, s.ID, s.ID, s.Evaluation, u.ID)
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	return respond(w, 201, item)
}
