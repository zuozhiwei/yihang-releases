package main

import (
	"context"
	"database/sql"
	"slices"
)

type reviewTarget struct {
	ID     string
	Source string
}

// The same selection runs when a job is routed and inside the final scoring
// transaction. Peers need higher XP as well as a pass on the exact version.
// Keep a still-qualified peer in place. Reserve the global reviewer for
// unassigned work, unless they are a qualified mentor or already the peer.
// Both explicit and default course reviewers use the existing client label.
func reviewTargets(ctx context.Context, tx *sql.Tx, submissionID string) ([]reviewTarget, error) {
	return readRows(ctx, tx, `WITH work AS (
         SELECT id,user_id,task_id,task_version,
                COALESCE((SELECT SUM(amount) FROM xp_ledger WHERE user_id=s.user_id),0) xp
         FROM submissions s WHERE id=?1 AND status='pending_review' AND evaluation='manual'
    ), fallback AS (
         SELECT u.id user_id FROM manual_review_fallback f JOIN users u ON u.id=f.reviewer_id
         JOIN work w ON w.user_id<>u.id WHERE u.role<>'guest' AND u.merged_into IS NULL
    ), masters AS (
         SELECT c.user_id FROM work w JOIN mentors m ON m.student_id=w.user_id AND m.status='confirmed'
         JOIN completions c ON c.user_id=m.mentor_id AND c.task_id=w.task_id AND c.task_version=w.task_version
         JOIN users u ON u.id=c.user_id AND u.role<>'guest' AND u.merged_into IS NULL
         WHERE u.id<>w.user_id
    ), assigned_peer AS (
         SELECT reviewer_id FROM manual_review_assignments WHERE submission_id=?1 AND source='peer'
    ), peer AS (
         SELECT c.user_id FROM work w JOIN completions c ON c.task_id=w.task_id AND c.task_version=w.task_version
         JOIN users u ON u.id=c.user_id AND u.role<>'guest' AND u.merged_into IS NULL
         WHERE u.id<>w.user_id AND NOT EXISTS(SELECT 1 FROM masters)
         AND COALESCE((SELECT SUM(amount) FROM xp_ledger WHERE user_id=c.user_id),0)>w.xp
         AND (c.user_id NOT IN (SELECT user_id FROM fallback) OR c.user_id IN (SELECT reviewer_id FROM assigned_peer))
         ORDER BY (c.user_id IN (SELECT reviewer_id FROM assigned_peer)) DESC,
                  (SELECT count(*) FROM manual_review_assignments WHERE reviewer_id=c.user_id),
                  (SELECT SUM(amount) FROM xp_ledger WHERE user_id=c.user_id),c.completed_at,c.user_id
         LIMIT 1
    ), instructors AS (
         SELECT r.reviewer_id user_id FROM work w JOIN course_reviewers r ON r.task_id=w.task_id
         JOIN users u ON u.id=r.reviewer_id AND u.role<>'guest' AND u.merged_into IS NULL
         WHERE r.reviewer_id<>w.user_id AND NOT EXISTS(SELECT 1 FROM masters) AND NOT EXISTS(SELECT 1 FROM peer)
    )
    SELECT user_id,'mentor' FROM masters
    UNION ALL SELECT user_id,'peer' FROM peer
    UNION ALL SELECT user_id,'course' FROM instructors
    UNION ALL SELECT user_id,'course' FROM fallback
        WHERE NOT EXISTS(SELECT 1 FROM masters) AND NOT EXISTS(SELECT 1 FROM peer) AND NOT EXISTS(SELECT 1 FROM instructors)`, func(rows *sql.Rows) (reviewTarget, error) {
		var target reviewTarget
		err := rows.Scan(&target.ID, &target.Source)
		return target, err
	}, submissionID)
}

// Assignments are the access list for pending work. Superseded requests must
// disappear together with access. A rerun with no changes sends no new alerts.
func routeReview(ctx context.Context, tx *sql.Tx, id string) error {
	targets, err := reviewTargets(ctx, tx, id)
	if err != nil {
		return err
	}
	previous, err := readRows(ctx, tx, `SELECT reviewer_id,source FROM manual_review_assignments WHERE submission_id=?`, func(rows *sql.Rows) (reviewTarget, error) {
		var t reviewTarget
		err := rows.Scan(&t.ID, &t.Source)
		return t, err
	}, id)
	if err != nil {
		return err
	}
	for _, old := range previous {
		if !slices.Contains(targets, old) {
			// A peer may become a mentor while the submission is pending.
			if _, err := tx.ExecContext(ctx, `DELETE FROM notifications WHERE submission_id=? AND user_id=? AND kind='review_requested'`, id, old.ID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM manual_review_assignments WHERE submission_id=? AND reviewer_id=?`, id, old.ID); err != nil {
				return err
			}
		}
	}
	for _, target := range targets {
		if slices.Contains(previous, target) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO manual_review_assignments(submission_id,reviewer_id,source) VALUES(?,?,?)`, id, target.ID, target.Source); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM notifications WHERE submission_id=?1 AND
        ((kind='review_requested' AND NOT EXISTS (SELECT 1 FROM manual_review_assignments a WHERE a.submission_id=?1 AND a.reviewer_id=notifications.user_id))
        OR (kind='review_unassigned' AND EXISTS (SELECT 1 FROM manual_review_assignments WHERE submission_id=?1)))`, id); err != nil {
		return err
	}
	if len(targets) == 0 {
		_, err = tx.ExecContext(ctx, `INSERT INTO notifications(user_id,kind,message,submission_id)
          SELECT u.id,'review_unassigned','《'||COALESCE(json_extract(s.snapshot,'$.title'),s.task_id)||'》暂无合格评审人，请在管理后台「账号与资格」指定课程评审人。',s.id
          FROM submissions s JOIN users u ON u.role='admin' AND u.merged_into IS NULL
          WHERE s.id=? AND s.status='pending_review' AND NOT EXISTS(
              SELECT 1 FROM notifications n WHERE n.submission_id=s.id AND n.kind='review_unassigned' AND n.user_id=u.id)`, id)
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO notifications(user_id,kind,message,submission_id)
        SELECT a.reviewer_id,'review_requested',
          CASE a.source WHEN 'mentor' THEN '徒弟的作业' WHEN 'peer' THEN '同学的作业' ELSE '你负责的课程作业' END
          ||'《'||COALESCE(json_extract(s.snapshot,'$.title'),s.task_id)||'》等待评审。',s.id
        FROM manual_review_assignments a JOIN submissions s ON s.id=a.submission_id
        WHERE s.id=? AND NOT EXISTS (SELECT 1 FROM notifications n
          WHERE n.submission_id=a.submission_id AND n.kind='review_requested' AND n.user_id=a.reviewer_id)`, id)
	return err
}

// Refresh within the mutation that changed the ledger or completions. An
// empty user ID is a full reconciliation for startup, publication and grants.
func refreshMentoring(ctx context.Context, tx *sql.Tx, changedUser string) error {
	if err := graduateMentors(ctx, tx, changedUser); err != nil {
		return err
	}
	return reroutePending(ctx, tx, changedUser)
}

func reroutePending(ctx context.Context, tx *sql.Tx, changedUser string) error {
	ids, err := readRows(ctx, tx, `SELECT s.id FROM submissions s
        WHERE s.status='pending_review' AND s.evaluation='manual' AND
        (?1='' OR s.user_id=?1 OR EXISTS(SELECT 1 FROM completions c WHERE c.user_id=?1
           AND c.task_id=s.task_id AND c.task_version=s.task_version)
         OR EXISTS(SELECT 1 FROM manual_review_assignments a WHERE a.submission_id=s.id AND a.reviewer_id=?1))
        ORDER BY s.created_at,s.id`, func(rows *sql.Rows) (string, error) {
		var id string
		err := rows.Scan(&id)
		return id, err
	}, changedUser)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := routeReview(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

func closeReview(ctx context.Context, tx *sql.Tx, id string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM manual_review_assignments WHERE submission_id=?`, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM notifications WHERE submission_id=? AND kind IN ('review_requested','review_unassigned')`, id)
	return err
}
