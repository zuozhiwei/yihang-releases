package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"allstack/internal/content"
	"allstack/internal/replay"
	"allstack/internal/replaydb"
	"allstack/internal/worktree"
)

type selfTest struct {
	WorktreeDigest string `json:"worktreeDigest,omitempty"`
	TaskVersion    int64  `json:"taskVersion"`
	RuleVersion    int64  `json:"ruleVersion"`
	Status         string `json:"status"`
	Results        []struct {
		CaseID string `json:"caseId"`
		Status string `json:"status"`
	} `json:"results"`
}

type submissionInput struct {
	TaskID         string    `json:"taskId"`
	TaskVersion    int64     `json:"taskVersion"`
	Repository     string    `json:"repository"`
	CommitSHA      string    `json:"commitSha"`
	Directory      string    `json:"directory"`
	Notes          string    `json:"notes"`
	AINotes        string    `json:"aiNotes"`
	IdempotencyKey string    `json:"idempotencyKey"`
	SelfTest       *selfTest `json:"selfTest,omitempty"`
}

type submission struct {
	TaskTitle     string          `json:"taskTitle,omitempty"`
	ID            string          `json:"id"`
	UserID        string          `json:"userId"`
	Username      string          `json:"username"`
	TaskID        string          `json:"taskId"`
	TaskVersion   int64           `json:"taskVersion"`
	RuleVersion   int64           `json:"ruleVersion"`
	RubricVersion int64           `json:"rubricVersion"`
	Snapshot      json.RawMessage `json:"snapshot,omitempty"`
	Evaluation    string          `json:"evaluation"`
	verification
	Directory     string           `json:"directory"`
	SourceURL     string           `json:"sourceUrl"`
	Notes         string           `json:"notes"`
	AINotes       string           `json:"aiNotes"`
	SelfTest      *selfTest        `json:"selfTest,omitempty"`
	Status        string           `json:"status"`
	CreatedAt     string           `json:"createdAt"`
	Review        *ordinaryReview  `json:"review,omitempty"`
	Replay        *replay.Outcome  `json:"replay,omitempty"`
	Grade         *assignmentGrade `json:"grade,omitempty"`
	NeedsReviewer bool             `json:"needsReviewer,omitempty"`
	ReviewSource  string           `json:"reviewSource,omitempty"`
	RatingBlocked bool             `json:"ratingBlocked,omitempty"`
	RatingID      string           `json:"ratingId,omitempty"`
	RatingStatus  string           `json:"ratingStatus,omitempty"`
	requestHash   string
}

const selectSubmission = `SELECT s.id,s.user_id,COALESCE(u.username,'游客'),s.task_id,s.task_version,
	s.rule_version,s.rubric_version,s.snapshot,s.evaluation,s.repository,COALESCE(s.repository_id,0),
	s.commit_sha,s.directory,s.pr_url,COALESCE(s.pr_repository_id,0),s.source_url,s.commit_message,
	s.notes,s.ai_notes,s.self_test,s.status,s.created_at,s.request_hash,
	COALESCE(rr.id,''),COALESCE(` + visibleRating + `,''),
	COALESCE((SELECT source FROM manual_review_assignments WHERE submission_id=s.id LIMIT 1),''), s.automatic_points, rv.scores, s.replay
	FROM submissions s JOIN users u ON u.id=s.user_id
	LEFT JOIN reviews rv ON rv.submission_id=s.id
	LEFT JOIN rating_rounds rr ON rr.submission_id=s.id`

type scanner interface{ Scan(...any) error }

func scanSubmission(row scanner) (submission, error) {
	var s submission
	var selfTestJSON, scores, replayJSON []byte
	var points *int
	err := row.Scan(&s.ID, &s.UserID, &s.Username, &s.TaskID, &s.TaskVersion, &s.RuleVersion, &s.RubricVersion,
		&s.Snapshot, &s.Evaluation, &s.Repository, &s.RepositoryID, &s.CommitSHA, &s.Directory, &s.PRURL,
		&s.PRRepositoryID, &s.SourceURL, &s.CommitMessage, &s.Notes, &s.AINotes, &selfTestJSON, &s.Status, &s.CreatedAt, &s.requestHash,
		&s.RatingID, &s.RatingStatus, &s.ReviewSource, &points, &scores, &replayJSON)
	s.NeedsReviewer = s.Status == "pending_review" && s.Evaluation == "manual" && s.ReviewSource == ""
	if err == nil && len(replayJSON) > 0 {
		err = json.Unmarshal(replayJSON, &s.Replay)
	}
	if err == nil {
		s.Grade, err = readGrade(points, scores)
	}
	if err == nil && len(selfTestJSON) > 0 {
		err = json.Unmarshal(selfTestJSON, &s.SelfTest)
	}
	return s, err
}

func loadSubmission(ctx context.Context, q arQuery, id string) (submission, error) {
	s, err := scanSubmission(q.QueryRowContext(ctx, selectSubmission+" WHERE s.id=?", id))
	return s, databaseError(err)
}

// A dynamic project must pass replay even when its grade is decided by a panel.
func requiresCheck(task content.Record) bool {
	if task.Evaluation == "local" || task.Evaluation == "auto" || replay.Dynamic(task) {
		return true
	}
	if task.Evaluation != "manual" || len(task.Rule) == 0 {
		return false
	}
	var rules struct {
		Cases []json.RawMessage `json:"cases"`
	}
	return json.Unmarshal(task.Rule, &rules) != nil || len(rules.Cases) > 0
}

func verifySelfTest(report *selfTest, task content.Record) error {
	if report == nil {
		if requiresCheck(task) {
			return bad("请先完成该版本的本地自测。")
		}
		return nil
	}
	passed, err := evaluateCases(report, task)
	if err != nil {
		return err
	}
	if requiresCheck(task) && (report.Status != "passed" || !passed) {
		return bad("请先通过全部本地自测。")
	}
	if requiresCheck(task) && !worktree.ValidDigest(report.WorktreeDigest) {
		return missingEvidence()
	}
	if report.Status == "passed" && !passed {
		return bad("未通过全部自测，不能标记为通过。")
	}
	return nil
}

// Accept a legitimate failing run for synchronization, while a submission
// marked passed requires a nonempty exact set of successful case results.
func evaluateCases(report *selfTest, task content.Record) (bool, error) {
	if report.WorktreeDigest != "" && !worktree.ValidDigest(report.WorktreeDigest) {
		return false, bad("作品文件摘要格式不正确，请更新客户端并重新验收。")
	}
	if err := validateLength(report.Status, 32, "本地自测状态"); err != nil {
		return false, err
	}
	if report.TaskVersion != task.TaskVersion || report.RuleVersion != task.RuleVersion || len(report.Results) > 40 {
		return false, bad("本地自测版本或用例不匹配。")
	}
	var rules struct {
		Cases []struct {
			CaseID string `json:"caseId"`
		} `json:"cases"`
	}
	if len(task.Rule) > 0 {
		if err := json.Unmarshal(task.Rule, &rules); err != nil {
			return false, err
		}
	}
	expected := make(map[string]bool, len(rules.Cases))
	for _, rule := range rules.Cases {
		expected[rule.CaseID] = true
	}
	allPassed := len(rules.Cases) > 0 && len(rules.Cases) == len(report.Results)
	for _, result := range report.Results {
		if !expected[result.CaseID] {
			return false, bad("本地自测用例不匹配。")
		}
		delete(expected, result.CaseID)
		switch result.Status {
		case "passed":
		case "assertion_failed", "environment_not_ready", "timeout", "runner_error", "cancelled":
			allPassed = false
		default:
			return false, bad("本地自测状态不正确。")
		}
	}
	return allPassed && len(expected) == 0, nil
}

func missingEvidence() error {
	return failure{409, "SELF_TEST_UNBOUND", "没有这份作品的验收记录，请在桌面端用自己的作品目录重新验收并同步。"}
}

// Require the same shared run before the network request and again within
// the transaction. A stale tab or a delayed verification cannot replace it.
func ensureLatestCheck(ctx context.Context, q arQuery, owner string, task content.Record, report *selfTest) error {
	if !requiresCheck(task) {
		return nil
	}
	var raw []byte
	err := q.QueryRowContext(ctx, `SELECT report FROM learning_checks WHERE user_id=? AND task_id=?`, owner, task.ID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return missingEvidence()
	}
	if err != nil {
		return err
	}
	var current selfTest
	if err := json.Unmarshal(raw, &current); err != nil {
		return err
	}
	if current.TaskVersion != task.TaskVersion || current.RuleVersion != task.RuleVersion {
		return staleCheck()
	}
	if current.Status != "passed" {
		return failure{409, "SELF_TEST_FAILED", "云端最近一次验收未通过，请在桌面端重新验收并同步后再提交。"}
	}
	if report == nil || current.WorktreeDigest != report.WorktreeDigest || !worktree.ValidDigest(current.WorktreeDigest) {
		return missingEvidence()
	}
	return verifySelfTest(&current, task)
}

func (a *app) verifySubmission(ctx context.Context, ref githubRef, directory string, task content.Record, report *selfTest) (verification, error) {
	ctx, cancel := context.WithTimeout(ctx, 19*time.Second)
	defer cancel()
	verified, err := a.github.verify(ctx, ref, directory)
	if err == nil && requiresCheck(task) && !replay.Dynamic(task) {
		if report == nil || !worktree.ValidDigest(report.WorktreeDigest) {
			return verification{}, missingEvidence()
		}
		err = a.github.verifyWorktree(ctx, verified, task, report.WorktreeDigest)
	}
	return verified, err
}

func confirmedPoints(task content.Record, status string) any {
	if task.Evaluation == "rating" || status == "verification_pending" {
		return nil
	}
	return automaticPoints(task)
}

func snapshot(ctx context.Context, q arQuery, id string, version int64) (content.Record, error) {
	task, err := content.Snapshot(ctx, q, id, version)
	if errors.Is(err, content.ErrNotFound) {
		return task, missing()
	}
	return task, err
}

func workGroup(ctx context.Context, q arQuery, id string) (string, error) {
	group, err := content.GroupOf(ctx, q, id)
	if errors.Is(err, content.ErrNotFound) {
		return "", missing()
	}
	return group, err
}

func existingSubmission(ctx context.Context, q arQuery, u user, key, hash string) (submission, error) {
	s, err := scanSubmission(q.QueryRowContext(ctx, selectSubmission+`
		WHERE s.user_id=? AND s.idempotency_key=? ORDER BY (s.request_hash=?) DESC,(s.origin_user_id=?) DESC,s.id LIMIT 1`, u.ID, key, hash, u.ID))
	if err == nil && s.requestHash != hash {
		return submission{}, conflict("同一个幂等键已经用于其他作业。")
	}
	return s, err
}

func (a *app) submit(w http.ResponseWriter, r *http.Request, u user) error {
	var input submissionInput
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if len(input.IdempotencyKey) < 12 || len(input.IdempotencyKey) > 128 || input.TaskVersion < 1 {
		return bad("需要有效的任务版本与幂等键。")
	}
	if err := validateLength(input.Notes, 4000, "完成说明"); err != nil {
		return err
	}
	if err := validateLength(input.AINotes, 4000, "AI 使用说明"); err != nil {
		return err
	}
	body, err := json.Marshal(input)
	if err != nil {
		return err
	}
	if len(body) > 24<<10 {
		return bad("提交摘要超过长度限制。")
	}
	hash := tokenHash(string(body))
	ctx := r.Context()
	existing, err := existingSubmission(ctx, a.db, u, input.IdempotencyKey, hash)
	if err == nil {
		return respond(w, 200, existing)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	currentTask, err := snapshot(ctx, a.db, input.TaskID, 0)
	if err != nil {
		return err
	}
	task := currentTask
	if task.TaskVersion != input.TaskVersion {
		task, err = snapshot(ctx, a.db, input.TaskID, input.TaskVersion)
		if err != nil {
			return err
		}
		if requiresCheck(task) || requiresCheck(currentTask) {
			return staleCheck()
		}
	}
	if task.Kind == "micro" || currentTask.Kind == "micro" {
		return bad("即时练习请直接答题，无需提交作品。")
	}
	if task.Evaluation == "local" || currentTask.Evaluation == "local" {
		return bad("这关在桌面学习器验收通过后就能完成，无需提交作品。")
	}
	if requiresCheck(task) && input.SelfTest != nil && (input.SelfTest.RuleVersion != task.RuleVersion || input.SelfTest.TaskVersion != task.TaskVersion) {
		return staleCheck()
	}
	if task.Evaluation == "rating" && u.GitHubStatus != "verified" {
		return failure{403, "VERIFIED_GITHUB_REQUIRED", "申请正式评级前，请先绑定已核验的 GitHub 身份。"}
	}
	if task.AIPolicy == "encouraged" && strings.TrimSpace(input.AINotes) == "" {
		return bad("请填写 AI 使用说明，或说明未使用 AI。")
	}
	if err := verifySelfTest(input.SelfTest, task); err != nil {
		return err
	}
	if err := ensureLatestCheck(ctx, a.db, u.ID, task, input.SelfTest); err != nil {
		return err
	}
	if err := validateLength(input.Repository, 512, "仓库链接"); err != nil {
		return err
	}
	ref, err := parseGitHub(input.Repository, input.CommitSHA)
	if err != nil {
		return err
	}
	if ref.sha == "" && ref.pull == "" {
		return bad("请填写完整 SHA、公开提交链接或拉取请求链接。")
	}
	directory, err := normalizeDirectory(input.Directory)
	if err != nil {
		return err
	}
	group, err := workGroup(ctx, a.db, task.ID)
	if err != nil {
		return err
	}
	if group == "tasks" && task.Directory != "" && task.Directory != "." && directory == "" {
		return bad("此关需要填写阶段仓库中的作品子目录。")
	}
	taskJSON, err := json.Marshal(task)
	if err != nil {
		return err
	}
	var reportJSON []byte
	if input.SelfTest != nil {
		reportJSON, err = json.Marshal(input.SelfTest)
		if err != nil {
			return err
		}
	}
	verified, err := a.verifySubmission(ctx, ref, directory, task, input.SelfTest)
	status := ""
	if err != nil {
		if !isVerificationPending(err) || ref.pull != "" {
			return err
		}
		status = "verification_pending"
		verified = verification{Repository: githubRoot + ref.name(), CommitSHA: ref.sha}
	} else {
		status = statusFor(task.Evaluation)
	}
	var queued any
	if replay.Dynamic(task) {
		status = "verification_pending"
		queued = queueJSON(replaydb.StudentMode(task.Rule))
	}
	id, err := identifier()
	if err != nil {
		return err
	}
	s := submission{}
	created := false
	err = mutation(ctx, a.db, func(tx *sql.Tx) error {
		// An authenticated guest may have been claimed while GitHub was responding.
		current, err := a.loadUser(ctx, tx, u.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return unauthenticated()
		}
		if err != nil {
			return err
		}
		if task.Evaluation == "rating" && current.GitHubStatus != "verified" {
			return denied()
		}
		s, err = existingSubmission(ctx, tx, u, input.IdempotencyKey, hash)
		if err == nil {
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		// The catalogue can change while GitHub metadata is being fetched.
		latest, err := snapshot(ctx, tx, task.ID, 0)
		if err != nil {
			return err
		}
		if (requiresCheck(task) || requiresCheck(latest)) && (task.TaskVersion != latest.TaskVersion || task.RuleVersion != latest.RuleVersion) {
			return staleCheck()
		}
		if err := ensureLatestCheck(ctx, tx, u.ID, task, input.SelfTest); err != nil {
			return err
		}
		if queued != nil {
			if err := replayCapacity(ctx, tx, u.ID); err != nil {
				return err
			}
		}
		if status != "verification_pending" {
			if err := linkSubmissionRepo(ctx, tx, u.ID, task, group, verified.Repository, directory); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO submissions(
			id,user_id,origin_user_id,idempotency_key,request_hash,task_id,task_version,rule_version,rubric_version,
			snapshot,evaluation,repository,repository_id,commit_sha,directory,pr_url,pr_repository_id,source_url,
			commit_message,notes,ai_notes,self_test,status,automatic_points,replay) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			id, u.ID, u.ID, input.IdempotencyKey, hash, task.ID, task.TaskVersion, task.RuleVersion, task.RubricVersion,
			taskJSON, task.Evaluation, verified.Repository, nullableID(verified.RepositoryID), verified.CommitSHA, directory, verified.PRURL,
			nullableID(verified.PRRepositoryID), input.Repository, verified.CommitMessage, input.Notes, input.AINotes, reportJSON, status, confirmedPoints(task, status), queued)
		if err != nil {
			return err
		}
		if err := onVerified(ctx, tx, id, u.ID, task, status); err != nil {
			return err
		}
		s, err = loadSubmission(ctx, tx, id)
		created = true
		return err
	})
	if err != nil {
		return err
	}
	if !created {
		return respond(w, 200, s)
	}
	if s.Status == "verification_pending" {
		return respond(w, 202, s)
	}
	return respond(w, 201, s)
}

func staleCheck() error {
	return failure{409, "SELF_TEST_OUTDATED", "关卡或验收规则已更新。请同步课程，重新进入关卡完成本地验收，再新建提交请求。"}
}

func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func statusFor(evaluation string) string {
	switch evaluation {
	case "auto":
		return "passed"
	case "rating":
		return "rating_pending"
	default:
		return "pending_review"
	}
}

func onVerified(ctx context.Context, tx *sql.Tx, id, owner string, task content.Record, status string) error {
	switch status {
	case "passed":
		return complete(ctx, tx, owner, task)
	case "pending_review":
		return routeReview(ctx, tx, id)
	}
	return nil
}

func complete(ctx context.Context, tx *sql.Tx, owner string, task content.Record) error {
	_, err := creditCompletion(ctx, tx, owner, task)
	return err
}

func creditCompletion(ctx context.Context, tx *sql.Tx, owner string, task content.Record) (bool, error) {
	completed, err := tx.ExecContext(ctx, `INSERT INTO completions(user_id,task_id,task_version)
		VALUES(?,?,?) ON CONFLICT DO NOTHING`, owner, task.ID, task.TaskVersion)
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO xp_ledger(user_id,task_id,reward_type,amount,reason)
		VALUES(?,?,'first_completion',?,'首次学习任务通过') ON CONFLICT DO NOTHING`, owner, task.ID, task.XP)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	count, err := completed.RowsAffected()
	if err != nil {
		return false, err
	}
	if count > 0 || n > 0 {
		err = refreshMentoring(ctx, tx, owner)
	}
	return n > 0, err
}

func (a *app) retryVerification(w http.ResponseWriter, r *http.Request, u user) error {
	ctx := r.Context()
	s, err := loadSubmission(ctx, a.db, r.PathValue("id"))
	if err != nil {
		return err
	}
	if s.UserID != u.ID {
		return denied()
	}
	if s.Status != "verification_pending" {
		return respond(w, 200, s)
	}
	ref, err := parseGitHub(s.Repository, s.CommitSHA)
	if err != nil {
		return err
	}
	var task content.Record
	if err := json.Unmarshal(s.Snapshot, &task); err != nil {
		return err
	}
	checkRetry := func(q arQuery) error {
		latest, err := snapshot(ctx, q, task.ID, 0)
		if err != nil {
			return err
		}
		if (requiresCheck(task) || requiresCheck(latest)) && (task.TaskVersion != latest.TaskVersion || task.RuleVersion != latest.RuleVersion) {
			return staleCheck()
		}
		if err := verifySelfTest(s.SelfTest, task); err != nil {
			return err
		}
		return ensureLatestCheck(ctx, q, u.ID, task, s.SelfTest)
	}
	if err := checkRetry(a.db); err != nil {
		return err
	}
	if replay.Dynamic(task) {
		err = mutation(ctx, a.db, func(tx *sql.Tx) error {
			var err error
			s, err = loadSubmission(ctx, tx, s.ID)
			if err != nil {
				return err
			}
			if s.UserID != u.ID {
				return denied()
			}
			if s.Status != "verification_pending" || (s.Replay != nil && s.Replay.State != replay.Unavailable) {
				return nil
			}
			if err = checkRetry(tx); err != nil {
				return err
			}
			if err = replayCapacity(ctx, tx, u.ID); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE submissions SET replay=?,replay_lease=0 WHERE id=?", queueJSON(replaydb.StudentMode(task.Rule)), s.ID); err != nil {
				return err
			}
			s, err = loadSubmission(ctx, tx, s.ID)
			return err
		})
		if err != nil {
			return err
		}
		return respond(w, 200, s)
	}
	verified, err := a.verifySubmission(ctx, ref, s.Directory, task, s.SelfTest)
	if err != nil {
		return err
	}
	err = mutation(ctx, a.db, func(tx *sql.Tx) error {
		if err := checkRetry(tx); err != nil {
			return err
		}
		status := statusFor(task.Evaluation)
		change, err := tx.ExecContext(ctx, `UPDATE submissions SET status=?,repository=?,repository_id=?,
			commit_message=?,automatic_points=? WHERE id=? AND user_id=? AND status='verification_pending'`,
			status, verified.Repository, verified.RepositoryID, verified.CommitMessage, confirmedPoints(task, status), s.ID, u.ID)
		if err != nil {
			return err
		}
		count, err := change.RowsAffected()
		if err != nil {
			return err
		}
		if count > 0 {
			group, err := workGroup(ctx, tx, task.ID)
			if err != nil {
				return err
			}
			if err := linkSubmissionRepo(ctx, tx, u.ID, task, group, verified.Repository, s.Directory); err != nil {
				return err
			}
			if err := onVerified(ctx, tx, s.ID, u.ID, task, status); err != nil {
				return err
			}
		}
		s, err = loadSubmission(ctx, tx, s.ID)
		if err == nil && s.UserID != u.ID {
			return denied()
		}
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, s)
}

func (a *app) markProgress(w http.ResponseWriter, r *http.Request, u user) error {
	var input struct {
		TaskVersion int64 `json:"taskVersion"`
		Completed   bool  `json:"completed,omitempty"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	ctx := r.Context()
	var progress taskProgress
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		if _, err := a.loadUser(ctx, tx, u.ID); errors.Is(err, sql.ErrNoRows) {
			return unauthenticated()
		} else if err != nil {
			return err
		}
		task, err := snapshot(ctx, tx, r.PathValue("id"), input.TaskVersion)
		if err != nil {
			return err
		}
		if input.Completed && task.Kind == "micro" {
			return bad("即时练习答对全部题目后自动完成。")
		}
		if input.Completed {
			group, err := workGroup(ctx, tx, task.ID)
			if err != nil {
				return err
			}
			if group != "tasks" {
				return bad("教程阅读完成只适用于学习关卡。")
			}
			if len(task.Tutorials) > 0 {
				var n int
				if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM lesson_reading
					WHERE user_id=? AND task_id=? AND task_version=? AND completed=1`, u.ID, task.ID, task.TaskVersion).Scan(&n); err != nil {
					return err
				}
				if n != len(task.Tutorials) {
					return conflict("请先读完并标记本关的全部课程，再同步阅读完成进度。")
				}
			}
		}
		err = tx.QueryRowContext(ctx, `INSERT INTO progress(user_id,task_id,task_version,tutorial_completed_at)
			VALUES(?,?,?,CASE WHEN ? THEN strftime('%Y-%m-%dT%H:%M:%fZ','now') END)
			ON CONFLICT(user_id,task_id) DO UPDATE SET task_version=max(excluded.task_version,progress.task_version),
			updated_at=excluded.updated_at, tutorial_completed_at=COALESCE(progress.tutorial_completed_at,excluded.tutorial_completed_at)
			RETURNING task_id,task_version,updated_at,tutorial_completed_at`,
			u.ID, task.ID, task.TaskVersion, input.Completed).
			Scan(&progress.TaskID, &progress.TaskVersion, &progress.UpdatedAt, &progress.TutorialCompletedAt)
		if err != nil {
			return err
		}
		if input.Completed && task.TutorialXP > 0 {
			result, err := tx.ExecContext(ctx, `INSERT INTO xp_ledger(user_id,task_id,reward_type,amount,reason)
				VALUES(?,?,'tutorial_completed',?,'首次完成教程阅读') ON CONFLICT DO NOTHING`, u.ID, task.ID, task.TutorialXP)
			if err != nil {
				return err
			}
			added, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if added > 0 {
				return refreshMentoring(ctx, tx, u.ID)
			}
		}
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, progress)
}

type repositoryBinding struct {
	Scope      string `json:"scope"`
	ID         string `json:"id"`
	Repository string `json:"repository"`
	Directory  string `json:"directory"`
}

func (a *app) getRepository(w http.ResponseWriter, r *http.Request, u user) error {
	b := repositoryBinding{Scope: r.PathValue("scope"), ID: r.PathValue("id")}
	if b.Scope != "stage" && b.Scope != "project" {
		return bad("仓库关联类型不正确。")
	}
	err := a.db.QueryRowContext(r.Context(), "SELECT repository,directory FROM repositories WHERE user_id=? AND scope=? AND scope_id=?", u.ID, b.Scope, b.ID).
		Scan(&b.Repository, &b.Directory)
	if err != nil {
		return databaseError(err)
	}
	return respond(w, 200, b)
}

func (a *app) putRepository(w http.ResponseWriter, r *http.Request, u user) error {
	var input struct {
		PreviousRepository *string `json:"previousRepository"`
		Repository         string  `json:"repository"`
		Directory          string  `json:"directory"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	b := repositoryBinding{Scope: r.PathValue("scope"), ID: r.PathValue("id")}
	if (b.Scope != "stage" && b.Scope != "project") || b.ID == "" || len(b.ID) > 96 {
		return bad("仓库关联类型不正确。")
	}
	ref, err := parseGitHub(input.Repository, "")
	if err != nil {
		return err
	}
	if ref.pull != "" || ref.sha != "" {
		return bad("请使用 GitHub 仓库首页链接建立关联。")
	}
	b.Repository = githubRoot + ref.name()
	b.Directory, err = normalizeDirectory(input.Directory)
	if err != nil {
		return err
	}
	err = mutation(r.Context(), a.db, func(tx *sql.Tx) error {
		if input.PreviousRepository != nil {
			var previous string
			if err := tx.QueryRowContext(r.Context(), "SELECT repository FROM repositories WHERE user_id=? AND scope=? AND scope_id=?", u.ID, b.Scope, b.ID).Scan(&previous); err != nil {
				return databaseError(err)
			}
			if previous != *input.PreviousRepository {
				return conflict("关联仓库已有变化，请刷新后再操作。")
			}
		}
		if err := checkSeparateRepositories(r.Context(), tx, u.ID, b); err != nil {
			return err
		}
		_, err := tx.ExecContext(r.Context(), `INSERT INTO repositories VALUES(?,?,?,?,?)
			ON CONFLICT(user_id,scope,scope_id) DO UPDATE SET repository=excluded.repository,directory=excluded.directory`,
			u.ID, b.Scope, b.ID, b.Repository, b.Directory)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, b)
}

func checkSeparateRepositories(ctx context.Context, tx *sql.Tx, userID string, b repositoryBinding) error {
	var exists bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM repositories WHERE user_id=? AND repository=? COLLATE NOCASE
		AND (scope<>? OR scope_id<>?))`, userID, b.Repository, b.Scope, b.ID).Scan(&exists)
	if err != nil {
		return err
	}
	if exists {
		return conflict("每个学习阶段及完整/评级项目应使用独立的仓库。")
	}
	return nil
}

func linkSubmissionRepo(ctx context.Context, tx *sql.Tx, userID string, task content.Record, group, repo, dir string) error {
	b := repositoryBinding{Scope: "stage", ID: task.StageID, Repository: repo, Directory: dir}
	if group == "projects" {
		b.Scope = "project"
		b.ID = task.ID
	}
	var prior string
	err := tx.QueryRowContext(ctx, "SELECT repository FROM repositories WHERE user_id=? AND scope=? AND scope_id=?", userID, b.Scope, b.ID).Scan(&prior)
	if err == nil {
		if !strings.EqualFold(prior, b.Repository) {
			return conflict("当前作品与已关联仓库不同，请核对实际源码仓库。")
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err := checkSeparateRepositories(ctx, tx, userID, b); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO repositories VALUES(?,?,?,?,?)", userID, b.Scope, b.ID, b.Repository, b.Directory)
	return err
}

func listSummary(rows *sql.Rows) (submission, error) {
	s, err := scanSubmission(rows)
	s.Snapshot = nil
	return s, err
}

func (a *app) listSubmissions(w http.ResponseWriter, r *http.Request, u user) error {
	limit, offset := pagination(r)
	task := r.URL.Query().Get("taskId")
	items, err := readRows(r.Context(), a.db, selectSubmission+` WHERE s.user_id=? AND (?='' OR s.task_id=?)
		ORDER BY s.created_at DESC,s.id DESC LIMIT ? OFFSET ?`, listSummary, u.ID, task, task, limit, offset)
	if err != nil {
		return err
	}
	return writeList(w, items)
}

func (a *app) submissionDetail(w http.ResponseWriter, r *http.Request, u user) error {
	var s submission
	ctx := r.Context()
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		var err error
		s, err = loadSubmission(ctx, tx, r.PathValue("id"))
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
		if s.Status == "rating_pending" && s.RatingID == "" && s.UserID == u.ID {
			count, err := eligibleCount(ctx, tx, string(s.Snapshot), s.UserID)
			if err != nil {
				return err
			}
			s.RatingBlocked = count < a.ratingReviewers
		}
		s.Review, err = loadReview(ctx, tx, s.ID)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, s)
}
