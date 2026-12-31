package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"allstack/internal/content"
	"allstack/internal/replay"
	"allstack/internal/replaydb"
)

type replayRunner interface {
	Run(context.Context, content.Record, map[string][]byte) replay.Outcome
}

func encodeOutcome(out replay.Outcome) string {
	b, _ := json.Marshal(out)
	return string(b)
}
func queueJSON(mode string) string {
	if mode == replaydb.StudentMySQL {
		return encodeOutcome(replay.Outcome{Mode: mode, State: replay.Queued, Message: "已收到学生端只读自测，正在排队核对 GitHub 提交。"})
	}
	return encodeOutcome(replay.Outcome{State: replay.Queued, Message: "已固定提交版本，正在排队复验。"})
}
func replayCapacity(ctx context.Context, tx *sql.Tx, userID string) error {
	var total, mine int
	err := tx.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER (WHERE user_id=?) FROM submissions
 WHERE status='verification_pending' AND replay IS NOT NULL AND json_extract(replay,'$.state') IN ('queued','running')`, userID).Scan(&total, &mine)
	if err != nil {
		return err
	}
	if total >= 32 || mine >= 2 {
		return failure{429, "REPLAY_BUSY", "已有作业正在排队复验，请稍后再提交。"}
	}
	return nil
}

// A single worker bounds memory use. Claims expire after a crash. Network
// requests and student programs never run inside a database transaction.
func (a *app) replayWorker(ctx context.Context) {
	for ctx.Err() == nil {
		ok, err := a.processNextReplay(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Print("隔离复验队列暂时不可用，稍后重新检查。")
		} else if ok {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (a *app) processNextReplay(ctx context.Context) (bool, error) {
	var id, mode string
	now := time.Now().UnixMilli()
	lease := now + (270 * time.Second).Milliseconds()
	running := encodeOutcome(replay.Outcome{State: replay.Running, Message: "正在核对固定提交并在隔离环境重新验收。"})
	studentRunning := encodeOutcome(replay.Outcome{Mode: replaydb.StudentMySQL, State: replay.Running, Message: "正在比对 GitHub 文件与学生端验收记录。"})
	err := a.db.QueryRowContext(ctx, `UPDATE submissions SET replay=CASE WHEN json_extract(replay,'$.mode')=? THEN ? ELSE ? END,replay_lease=? WHERE id=(
 SELECT id FROM submissions WHERE status='verification_pending' AND replay IS NOT NULL
 AND replay_lease<=? AND json_extract(replay,'$.state') IN ('queued','running') ORDER BY created_at,id LIMIT 1) RETURNING id,coalesce(json_extract(replay,'$.mode'),'')`, replaydb.StudentMySQL, studentRunning, running, lease, now).Scan(&id, &mode)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Release the claim on a graceful shutdown, including during the final
	// transaction. A completed claim has lease 0 and is never requeued here.
	defer func() {
		if ctx.Err() == nil {
			return
		}
		release, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		_, _ = a.db.ExecContext(release, `UPDATE submissions SET replay=?,replay_lease=0 WHERE id=? AND replay_lease=?`, queueJSON(mode), id, lease)
	}()
	s, err := loadSubmission(ctx, a.db, id)
	if err != nil {
		return true, err
	}
	workCtx, cancel := context.WithTimeout(ctx, 235*time.Second)
	defer cancel()
	v, out := a.runPinned(workCtx, s)
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	if workCtx.Err() != nil {
		out = replay.Infrastructure()
	}
	if out.Mode == replaydb.StudentMySQL {
		mode = replaydb.StudentMySQL
	}
	return true, mutation(ctx, a.db, func(tx *sql.Tx) error {
		var owner string
		err := tx.QueryRowContext(ctx, `SELECT user_id FROM submissions WHERE id=? AND replay_lease=? AND status='verification_pending'`, id, lease).Scan(&owner)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		} // superseded worker
		if err != nil {
			return err
		}
		s.UserID = owner
		status := "verification_pending"
		var points any
		var verifiedTask content.Record
		if out.State == replay.Passed {
			task, err := checkedReplayTask(ctx, tx, s)
			if err == nil {
				var group string
				group, err = workGroup(ctx, tx, task.ID)
				if err == nil {
					err = linkSubmissionRepo(ctx, tx, owner, task, group, v.Repository, s.Directory)
				}
			}
			if err != nil {
				out = replayProblem(err)
			} else {
				status = statusFor(task.Evaluation)
				points = confirmedPoints(task, status)
				verifiedTask = task
			}
		}
		if mode == replaydb.StudentMySQL {
			out.Mode = mode
			if out.State == replay.Unavailable && out.Message == replay.Infrastructure().Message {
				out.Message = "本次提交暂时无法完成版本核验，请稍后重试。"
			}
		}
		if out.State == replay.Failed {
			status = "changes_requested"
		}
		if v.RepositoryID == 0 {
			v = s.verification
		}
		_, err = tx.ExecContext(ctx, `UPDATE submissions SET status=?,automatic_points=?,replay=?,replay_lease=0,
   repository=?,repository_id=?,commit_message=? WHERE id=? AND replay_lease=?`, status, points, encodeOutcome(out), v.Repository, nullableID(v.RepositoryID), v.CommitMessage, id, lease)
		// Routing reads the committed version and pending state inside this transaction.
		if err == nil && verifiedTask.ID != "" {
			return onVerified(ctx, tx, id, owner, verifiedTask, status)
		}
		return err
	})
}

func checkedReplayTask(ctx context.Context, q arQuery, s submission) (content.Record, error) {
	task, err := snapshot(ctx, q, s.TaskID, 0)
	if err != nil {
		return task, err
	}
	if !replay.Dynamic(task) || task.TaskVersion != s.TaskVersion || task.RuleVersion != s.RuleVersion || task.Evaluation != s.Evaluation || task.RubricVersion != s.RubricVersion {
		return task, staleCheck()
	}
	if err = verifySelfTest(s.SelfTest, task); err != nil {
		return task, err
	}
	if task.Evaluation == "rating" {
		var verified bool
		if err = q.QueryRowContext(ctx, "SELECT github_id IS NOT NULL FROM users WHERE id=? AND merged_into IS NULL", s.UserID).Scan(&verified); err != nil {
			return task, err
		}
		if !verified {
			return task, denied()
		}
	}
	return task, ensureLatestCheck(ctx, q, s.UserID, task, s.SelfTest)
}

func replayProblem(err error) replay.Outcome {
	if isVerificationPending(err) {
		return replay.Outcome{State: replay.Unavailable, Message: verificationPending.Message}
	}
	var f failure
	if errors.As(err, &f) && f.status < 500 {
		return replay.Reject(f.Message)
	}
	return replay.Infrastructure()
}

func (a *app) runPinned(ctx context.Context, s submission) (verification, replay.Outcome) {
	task, err := checkedReplayTask(ctx, a.db, s)
	if err != nil {
		return verification{}, replayProblem(err)
	}
	// PR links have already been resolved to the source repository and commit.
	// Never follow the moving pull request or its branch on retry.
	ref, err := parseGitHub(s.Repository, s.CommitSHA)
	if err != nil {
		return verification{}, replayProblem(err)
	}
	v, err := a.github.verify(ctx, ref, s.Directory)
	if err != nil {
		return verification{}, replayProblem(err)
	}
	if v.CommitSHA != s.CommitSHA || (s.RepositoryID != 0 && v.RepositoryID != s.RepositoryID) {
		return verification{}, replay.Reject("提交或仓库身份已变化，请核对链接后重新提交。")
	}
	job, err := replay.Plan(task)
	if err != nil {
		return v, replay.Outcome{State: replay.Unavailable, Message: err.Error() + "请联系老师检查验收配置。"}
	}
	if job.Kind == "database" && job.Driver == "mysql" {
		if err := a.github.checkStudentMySQL(ctx, v, s.SelfTest.WorktreeDigest, task.Rule); err != nil {
			return v, replayProblem(err)
		}
		msg := "学生端已完成只读验收，GitHub 文件与验收版本一致。"
		if len(replaydb.StudentScripts(task.Rule)) > 0 {
			msg += "已静态核对建表脚本与查询。"
		}
		return v, replay.Outcome{Mode: replaydb.StudentMySQL, State: replay.Passed, Message: msg}
	}
	files, err := a.github.downloadWorktree(ctx, v, s.SelfTest.WorktreeDigest, task)
	if err != nil {
		return v, replayProblem(err)
	}
	if a.replayer == nil {
		return v, replay.Infrastructure()
	}
	return v, replay.Confirm(job, a.replayer.Run(ctx, task, files))
}

// Reuse the same access boundary as the admin growth dashboard. This endpoint
// lists only replays and does not change the scope of the student's own list.
func (a *app) adminReplays(w http.ResponseWriter, r *http.Request, _ user) error {
	limit, offset := pagination(r)
	items, err := readRows(r.Context(), a.db, selectSubmission+` WHERE s.user_id=? AND s.replay IS NOT NULL
 ORDER BY s.created_at DESC,s.id DESC LIMIT ? OFFSET ?`, func(rows *sql.Rows) (submission, error) {
		s, err := scanSubmission(rows)
		if err != nil {
			return s, err
		}
		var meta struct {
			Title string `json:"title"`
		}
		if err := json.Unmarshal(s.Snapshot, &meta); err != nil {
			return s, err
		}
		s.TaskTitle = meta.Title
		s.Snapshot = nil
		return s, nil
	}, r.PathValue("id"), limit, offset)
	if err != nil {
		return err
	}
	return writeList(w, items)
}
