package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"allstack/internal/content"
)

type ratingCandidate struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}
type rating struct {
	Candidates    []ratingCandidate `json:"candidates,omitempty"`
	ID            string            `json:"id"`
	SubmissionID  string            `json:"submissionId"`
	TaskID        string            `json:"taskId"`
	UserID        string            `json:"userId"`
	Status        string            `json:"status"`
	RequiredCount int               `json:"requiredCount"`
	ReceivedCount int               `json:"receivedCount"`
	CreatedAt     string            `json:"createdAt"`
	Resolution    string            `json:"resolution,omitempty"`
	Assigned      bool              `json:"assigned"`
	ReviewerIDs   []string          `json:"reviewerIds,omitempty"`
	Snapshot      *content.Record   `json:"snapshot,omitempty"`
	Reviews       []ratingReview    `json:"reviews,omitempty"`
	Results       []ratingResult    `json:"results,omitempty"`
}

type ratingResult struct {
	Dimension     string  `json:"dimension"`
	Level         *int    `json:"level"`
	Conclusion    string  `json:"conclusion"`
	Evidence      string  `json:"evidence"`
	RevokedAt     *string `json:"revokedAt"`
	RevokedReason *string `json:"revokedReason"`
	EarnedAt      string  `json:"earnedAt"`
}

type dimensionScore struct {
	Dimension   string `json:"dimension"`
	Level       *int   `json:"level"`
	Conclusion  string `json:"conclusion"`
	RequiredMet bool   `json:"requiredMet"`
	Evidence    string `json:"evidence"`
	Issues      string `json:"issues"`
}

type scoreInput struct {
	Scores   []dimensionScore `json:"scores"`
	Evidence string           `json:"evidence"`
	Reason   string           `json:"reason,omitempty"`
}

type ratingReview struct {
	ReviewerID string           `json:"reviewerId"`
	Scores     []dimensionScore `json:"scores"`
	Evidence   string           `json:"evidence"`
	CreatedAt  string           `json:"createdAt"`
}

// Keep the original round and all evidence for auditing. Derive the visible
// status consistently for work lists, group progress and round details.
const visibleRating = `CASE WHEN rr.status='effective' AND NOT EXISTS (
	SELECT 1 FROM abilities WHERE round_id=rr.id AND level IS NOT NULL AND revoked_at IS NULL
) THEN 'revoked' ELSE rr.status END`

const selectRating = `SELECT rr.id,rr.submission_id,s.task_id,s.user_id,` + visibleRating + `,rr.required_count,
	(SELECT count(*) FROM rating_scores rs WHERE rs.round_id=rr.id),rr.created_at,rr.resolution,
	EXISTS(SELECT 1 FROM rating_assignments ra WHERE ra.round_id=rr.id AND ra.reviewer_id=?)
	FROM rating_rounds rr JOIN submissions s ON s.id=rr.submission_id`

func scanRating(row scanner) (rating, error) {
	var v rating
	err := row.Scan(&v.ID, &v.SubmissionID, &v.TaskID, &v.UserID, &v.Status, &v.RequiredCount, &v.ReceivedCount, &v.CreatedAt, &v.Resolution, &v.Assigned)
	return v, err
}

func getRating(ctx context.Context, q arQuery, id string, u user) (rating, error) {
	value, err := scanRating(q.QueryRowContext(ctx, selectRating+" WHERE rr.id=?", u.ID, id))
	return value, databaseError(err)
}

func (a *app) newRating(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" || u.GitHubStatus != "verified" {
		return failure{403, "VERIFIED_GITHUB_REQUIRED", "请先绑定已核验的 GitHub 身份。"}
	}
	var input struct {
		SubmissionID string `json:"submissionId"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	id, err := identifier()
	if err != nil {
		return err
	}
	ctx := r.Context()
	var result rating
	err = mutation(ctx, a.db, func(tx *sql.Tx) error {
		s, err := loadSubmission(ctx, tx, input.SubmissionID)
		if err != nil {
			return err
		}
		if s.UserID != u.ID {
			return denied()
		}
		if s.Status != "rating_pending" || s.Evaluation != "rating" || s.RepositoryID == 0 {
			return conflict("请先提交并核验专项作品。")
		}
		if s.RatingID == "" {
			n, err := eligibleCount(ctx, tx, string(s.Snapshot), s.UserID)
			if err != nil {
				return err
			}
			if n < a.ratingReviewers {
				return failure{409, "RATING_NOT_READY", "合格评审人数还不足，作品已保留。请稍后再申请，无需重新提交。"}
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO rating_rounds(id,submission_id,status,required_count) VALUES(?,?,'awaiting_assignment',?) ON CONFLICT DO NOTHING", id, s.ID, a.ratingReviewers); err != nil {
			return err
		}
		result, err = scanRating(tx.QueryRowContext(ctx, selectRating+" WHERE rr.submission_id=?", u.ID, s.ID))
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 201, result)
}

func (a *app) listRatings(w http.ResponseWriter, r *http.Request, u user) error {
	limit, offset := pagination(r)
	items, err := readRows(r.Context(), a.db, selectRating+`
		WHERE ? OR s.user_id=? OR EXISTS(SELECT 1 FROM rating_assignments ra WHERE ra.round_id=rr.id AND ra.reviewer_id=?)
		ORDER BY rr.created_at DESC,rr.id DESC LIMIT ? OFFSET ?`, func(rows *sql.Rows) (rating, error) { return scanRating(rows) },
		u.ID, u.Role == "admin", u.ID, u.ID, limit, offset)
	if err != nil {
		return err
	}
	return writeList(w, items)
}

func (a *app) ratingDetail(w http.ResponseWriter, r *http.Request, u user) error {
	ctx := r.Context()
	var result rating
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		var err error
		result, err = getRating(ctx, tx, r.PathValue("id"), u)
		if err != nil {
			return err
		}
		if u.ID != result.UserID && u.Role != "admin" && !result.Assigned {
			return denied()
		}
		s, err := loadSubmission(ctx, tx, result.SubmissionID)
		if err != nil {
			return err
		}
		var task content.Record
		if err := json.Unmarshal(s.Snapshot, &task); err != nil {
			return err
		}
		result.Snapshot = &task
		if u.Role == "admin" {
			if result.Status == "awaiting_assignment" || result.Status == "collecting" {
				result.Candidates, err = readRows(ctx, tx, "SELECT u.id,u.username"+eligibleReviewers+" ORDER BY u.username", func(rows *sql.Rows) (ratingCandidate, error) {
					var c ratingCandidate
					err := rows.Scan(&c.ID, &c.Username)
					return c, err
				}, string(s.Snapshot), s.UserID)
				if err != nil {
					return err
				}
			}
			result.ReviewerIDs, err = readRows(ctx, tx, "SELECT reviewer_id FROM rating_assignments WHERE round_id=? ORDER BY reviewer_id",
				func(rows *sql.Rows) (string, error) { var id string; err := rows.Scan(&id); return id, err }, result.ID)
			if err != nil {
				return err
			}
		}
		released := result.Status == "effective" || result.Status == "not_passed" || result.Status == "needs_review" || result.Status == "revoked"
		result.Reviews, err = readRatingReviews(ctx, tx, result.ID, released, u.ID)
		if err != nil {
			return err
		}
		result.Results, err = readRows(ctx, tx, `SELECT dimension,level,conclusion,evidence,revoked_at,revoked_reason,earned_at FROM abilities WHERE round_id=? ORDER BY dimension`,
			func(rows *sql.Rows) (ratingResult, error) {
				var v ratingResult
				err := rows.Scan(&v.Dimension, &v.Level, &v.Conclusion, &v.Evidence, &v.RevokedAt, &v.RevokedReason, &v.EarnedAt)
				return v, err
			}, result.ID)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, result)
}

func readRatingReviews(ctx context.Context, q rowsQuery, id string, all bool, owner string) ([]ratingReview, error) {
	return readRows(ctx, q, `SELECT reviewer_id,scores,evidence,created_at FROM rating_scores
		WHERE round_id=? AND (? OR reviewer_id=?) ORDER BY reviewer_id`, func(rows *sql.Rows) (ratingReview, error) {
		var v ratingReview
		var scores []byte
		err := rows.Scan(&v.ReviewerID, &scores, &v.Evidence, &v.CreatedAt)
		if err == nil {
			err = json.Unmarshal(scores, &v.Scores)
		}
		return v, err
	}, id, all, owner)
}

func ratingTask(ctx context.Context, q arQuery, rating rating) (content.Record, error) {
	var task content.Record
	s, err := loadSubmission(ctx, q, rating.SubmissionID)
	if err != nil {
		return task, err
	}
	err = json.Unmarshal(s.Snapshot, &task)
	return task, err
}

func qualified(ctx context.Context, q arQuery, reviewer string, rubric []content.Dimension) (bool, error) {
	for _, dimension := range rubric {
		var allowed bool
		err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM rating_qualifications rq JOIN users u ON u.id=rq.user_id
			WHERE u.role<>'guest' AND u.merged_into IS NULL AND rq.user_id=? AND rq.dimension=?)`, reviewer, dimension.ID).Scan(&allowed)
		if err != nil || !allowed {
			return allowed, err
		}
	}
	return true, nil
}

func (a *app) assignRating(w http.ResponseWriter, r *http.Request, u user) error {
	var input struct {
		ReviewerIDs []string `json:"reviewerIds"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	ctx := r.Context()
	var result rating
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		rr, err := getRating(ctx, tx, r.PathValue("id"), u)
		if err != nil {
			return err
		}
		if rr.Status != "awaiting_assignment" && rr.Status != "collecting" {
			return conflict("本轮已进入汇总或复核，不能替换独立评审。")
		}
		if len(input.ReviewerIDs) != rr.RequiredCount {
			return bad(fmt.Sprintf("本轮需要 %d 名不同的正式评审者。", rr.RequiredCount))
		}
		task, err := ratingTask(ctx, tx, rr)
		if err != nil {
			return err
		}
		type assignment struct {
			id    string
			inUse bool
		}
		prior, err := readRows(ctx, tx, `SELECT ra.reviewer_id, EXISTS(SELECT 1 FROM rating_scores rs WHERE rs.round_id=ra.round_id AND rs.reviewer_id=ra.reviewer_id)
			FROM rating_assignments ra WHERE ra.round_id=?`, func(rows *sql.Rows) (assignment, error) {
			var item assignment
			err := rows.Scan(&item.id, &item.inUse)
			return item, err
		}, rr.ID)
		if err != nil {
			return err
		}
		existing := make(map[string]assignment, len(prior))
		for _, item := range prior {
			existing[item.id] = item
		}
		seen := make(map[string]bool)
		for _, id := range input.ReviewerIDs {
			if id == rr.UserID || seen[id] {
				return bad("不能自评或重复分配。")
			}
			seen[id] = true
			if existing[id].inUse {
				continue
			}
			allowed, err := qualified(ctx, tx, id, task.Rubric)
			if err != nil {
				return err
			}
			if !allowed {
				return failure{422, "RATING_QUALIFICATION_REQUIRED", "评审者须具备本项目各维度的正式资格。"}
			}
		}
		for _, item := range prior {
			if seen[item.id] {
				continue
			}
			if item.inUse {
				return conflict("已经提交的评价保持锁定，不能替换此评审者。")
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM rating_assignments WHERE round_id=? AND reviewer_id=?", rr.ID, item.id); err != nil {
				return err
			}
		}
		for _, id := range input.ReviewerIDs {
			if _, ok := existing[id]; ok {
				continue
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO rating_assignments VALUES(?,?)", rr.ID, id); err != nil {
				return err
			}
			if err := notify(ctx, tx, id, "rating_assigned", "有一项专项评级待你独立评审。", rr.SubmissionID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE rating_rounds SET status='collecting' WHERE id=?", rr.ID); err != nil {
			return err
		}
		if err := audited(ctx, tx, u, "rating.assign", rr.ID, strings.Join(input.ReviewerIDs, ",")); err != nil {
			return err
		}
		result, err = getRating(ctx, tx, rr.ID, u)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, result)
}

func normalizeScores(input scoreInput, task content.Record) ([]dimensionScore, error) {
	if strings.TrimSpace(input.Evidence) == "" || len(input.Evidence) > 6000 {
		return nil, bad("请说明对应固定提交的检出复跑或答辩证据。")
	}
	if len(task.Rubric) != len(input.Scores) {
		return nil, bad("请逐项评价项目声明的维度，未覆盖维度明确选择待评估。")
	}
	scores := make(map[string]dimensionScore)
	for _, score := range input.Scores {
		if _, exists := scores[score.Dimension]; exists {
			return nil, bad("评价维度重复。")
		}
		scores[score.Dimension] = score
	}
	ordered := make([]dimensionScore, 0, len(task.Rubric))
	for _, criterion := range task.Rubric {
		score, exists := scores[criterion.ID]
		if !exists {
			return nil, bad("评价维度与固定评分标准不一致。")
		}
		if len(score.Evidence) > 4000 || len(score.Issues) > 4000 {
			return nil, bad("维度证据或问题描述超过长度限制。")
		}
		switch score.Conclusion {
		case "passed":
			if score.Level == nil || *score.Level < 1 || *score.Level > 5 || !score.RequiredMet || strings.TrimSpace(score.Evidence) == "" {
				return nil, bad("通过须记录 1 至 5 级建议、满足必达项及维度证据。")
			}
		case "not_passed":
			if score.Level != nil || strings.TrimSpace(score.Issues) == "" {
				return nil, bad("未通过须保留问题和改进建议，等级留空。")
			}
		case "not_evaluated":
			if score.Level != nil || score.RequiredMet || strings.TrimSpace(score.Issues) == "" {
				return nil, bad("待评估维度应说明没有覆盖的原因。")
			}
		default:
			return nil, bad("评价结论不正确。")
		}
		ordered = append(ordered, score)
	}
	return ordered, nil
}

func (a *app) scoreRating(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	var input scoreInput
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if input.Reason != "" {
		return bad("已提交评分的修正通过复核办理。")
	}
	ctx := r.Context()
	var result rating
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		rr, err := getRating(ctx, tx, r.PathValue("id"), u)
		if err != nil {
			return err
		}
		if !rr.Assigned || rr.UserID == u.ID {
			return denied()
		}
		task, err := ratingTask(ctx, tx, rr)
		if err != nil {
			return err
		}
		allowed, err := qualified(ctx, tx, u.ID, task.Rubric)
		if err != nil {
			return err
		}
		if !allowed {
			return denied()
		}
		scores, err := normalizeScores(input, task)
		if err != nil {
			return err
		}
		encoded, err := json.Marshal(scores)
		if err != nil {
			return err
		}
		var prior []byte
		var priorEvidence string
		err = tx.QueryRowContext(ctx, "SELECT scores,evidence FROM rating_scores WHERE round_id=? AND reviewer_id=?", rr.ID, u.ID).
			Scan(&prior, &priorEvidence)
		if err == nil {
			if string(prior) == string(encoded) && priorEvidence == input.Evidence {
				result = rr
				return nil
			}
			return conflict("本轮评价已锁定。")
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if rr.Status != "collecting" {
			return conflict("本轮当前不接受独立评价。")
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO rating_scores(round_id,reviewer_id,scores,evidence) VALUES(?,?,?,?)", rr.ID, u.ID, encoded, input.Evidence); err != nil {
			return err
		}
		if rr.ReceivedCount+1 == rr.RequiredCount {
			reviews, err := readRatingReviews(ctx, tx, rr.ID, true, "")
			if err != nil {
				return err
			}
			outcome, disputed := aggregateRatings(task, reviews)
			if len(disputed) > 0 {
				if err := setRatingStatus(ctx, tx, rr, "needs_review", ""); err != nil {
					return err
				}
			} else if err := finalizeRating(ctx, tx, rr, outcome, ""); err != nil {
				return err
			}
		}
		result, err = getRating(ctx, tx, rr.ID, u)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, result)
}

func aggregateRatings(task content.Record, reviews []ratingReview) ([]ratingResult, map[string]bool) {
	outcome := make([]ratingResult, len(task.Rubric))
	disputed := make(map[string]bool)
	for i, criterion := range task.Rubric {
		result := ratingResult{Dimension: criterion.ID}
		levels := make([]int, 0, len(reviews))
		evidence := make([]string, 0, len(reviews))
		for j, review := range reviews {
			score := review.Scores[i]
			if j > 0 && (result.Conclusion != score.Conclusion || reviews[0].Scores[i].RequiredMet != score.RequiredMet) {
				disputed[criterion.ID] = true
			}
			result.Conclusion = score.Conclusion
			if score.Level != nil {
				levels = append(levels, *score.Level)
			}
			if score.Evidence != "" {
				evidence = append(evidence, score.Evidence)
			}
		}
		if len(levels) == len(reviews) && len(levels) > 0 {
			slices.Sort(levels)
			if levels[len(levels)-1]-levels[0] >= 2 {
				disputed[criterion.ID] = true
			}
			level := min(levels[len(levels)/2], criterion.MaxLevel)
			result.Level = &level
		}
		result.Evidence = strings.Join(evidence, "\n")
		outcome[i] = result
	}
	return outcome, disputed
}

func setRatingStatus(ctx context.Context, tx *sql.Tx, rr rating, status, resolution string) error {
	if _, err := tx.ExecContext(ctx, "UPDATE rating_rounds SET status=?,resolution=? WHERE id=?", status, resolution, rr.ID); err != nil {
		return err
	}
	message := "专项评级结果已更新。"
	if status == "needs_review" {
		message = "专项评级存在分歧，已进入待复核。"
	}
	return notify(ctx, tx, rr.UserID, "rating_result", message, rr.SubmissionID)
}

func finalizeRating(ctx context.Context, tx *sql.Tx, rr rating, results []ratingResult, resolution string) error {
	status := "not_passed"
	for _, result := range results {
		if result.Level != nil {
			status = "effective"
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO abilities(round_id,dimension,level,conclusion,evidence) VALUES(?,?,?,?,?)",
			rr.ID, result.Dimension, result.Level, result.Conclusion, result.Evidence); err != nil {
			return err
		}
	}
	return setRatingStatus(ctx, tx, rr, status, resolution)
}

func (a *app) resolveRating(w http.ResponseWriter, r *http.Request, u user) error {
	var input scoreInput
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if strings.TrimSpace(input.Reason) == "" || len(input.Reason) > 2000 {
		return bad("请记录复核理由。")
	}
	ctx := r.Context()
	var result rating
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		rr, err := getRating(ctx, tx, r.PathValue("id"), u)
		if err != nil {
			return err
		}
		if rr.Status != "needs_review" || rr.ReceivedCount != rr.RequiredCount {
			return conflict("本轮未进入待复核状态。")
		}
		if u.ID == rr.UserID {
			return denied()
		}
		task, err := ratingTask(ctx, tx, rr)
		if err != nil {
			return err
		}
		scores, err := normalizeScores(input, task)
		if err != nil {
			return err
		}
		reviews, err := readRatingReviews(ctx, tx, rr.ID, true, "")
		if err != nil {
			return err
		}
		outcome, disputed := aggregateRatings(task, reviews)
		for i, score := range scores {
			if !disputed[score.Dimension] {
				continue
			}
			if score.Level != nil && *score.Level > task.Rubric[i].MaxLevel {
				return bad("复核结果超过项目可证明的最高等级。")
			}
			outcome[i] = ratingResult{Dimension: score.Dimension, Level: score.Level, Conclusion: score.Conclusion, Evidence: score.Evidence + "\n" + input.Evidence}
		}
		if err := finalizeRating(ctx, tx, rr, outcome, input.Reason+"\n"+input.Evidence); err != nil {
			return err
		}
		if err := audited(ctx, tx, u, "rating.resolve", rr.ID, input.Reason+"\n"+input.Evidence); err != nil {
			return err
		}
		result, err = getRating(ctx, tx, rr.ID, u)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, result)
}

func (a *app) revokeRating(w http.ResponseWriter, r *http.Request, u user) error {
	var input struct {
		Dimension string `json:"dimension"`
		Reason    string `json:"reason"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if strings.TrimSpace(input.Reason) == "" || len(input.Reason) > 2000 {
		return bad("请记录撤销理由。")
	}
	ctx := r.Context()
	id := r.PathValue("id")
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE abilities SET revoked_at=strftime('%Y-%m-%dT%H:%M:%fZ','now'),revoked_reason=?
			WHERE round_id=? AND dimension=? AND level IS NOT NULL AND revoked_at IS NULL`, input.Reason, id, input.Dimension)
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
		rr, err := getRating(ctx, tx, id, u)
		if err != nil {
			return err
		}
		if err := notify(ctx, tx, rr.UserID, "rating_revoked", "专项评级已撤销一项能力等级，请查看评级详情。", rr.SubmissionID); err != nil {
			return err
		}
		return audited(ctx, tx, u, "rating.revoke", id, input.Dimension+" "+input.Reason)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}
