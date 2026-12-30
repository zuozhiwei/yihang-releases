package main

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"allstack/internal/content"
)

type practiceStats struct {
	Today        int      `json:"today"`
	Streak       int      `json:"streak"`
	RetryTaskIDs []string `json:"retryTaskIds"`
}

// Only first passes on learning tasks count. Projects, tutorial reads,
// typing scores and re-published versions cannot inflate a daily goal.
func practice(ctx context.Context, q rowsQuery, owner string, now time.Time) (practiceStats, error) {
	var stats practiceStats
	type day struct {
		date  string
		count int
	}
	days, err := readRows(ctx, q, `SELECT d,count(*) FROM (
 SELECT date(min(c.completed_at),'+8 hours') d FROM completions c
 JOIN content_records t ON t.id=c.task_id AND t.kind='tasks' AND t.deleted=0
 WHERE c.user_id=? GROUP BY c.task_id) GROUP BY d ORDER BY d DESC`,
		func(r *sql.Rows) (day, error) { var v day; err := r.Scan(&v.date, &v.count); return v, err }, owner)
	if err != nil {
		return stats, err
	}
	today := now.UTC().Add(8 * time.Hour)
	expected := today
	for i, v := range days {
		if i == 0 {
			if v.date == today.Format(time.DateOnly) {
				stats.Today = v.count
			} else {
				expected = today.AddDate(0, 0, -1)
			}
		}
		if v.date != expected.Format(time.DateOnly) {
			break
		}
		stats.Streak++
		expected = expected.AddDate(0, 0, -1)
	}
	stats.RetryTaskIDs, err = readRows(ctx, q, `SELECT DISTINCT a.task_id FROM micro_answers a
 JOIN content_records t ON t.kind='tasks' AND t.id=a.task_id AND t.deleted=0
 AND json_extract(t.payload,'$.taskVersion')=a.task_version
 WHERE a.user_id=? AND a.needs_retry=1 ORDER BY a.task_id`, func(r *sql.Rows) (string, error) { var id string; err := r.Scan(&id); return id, err }, owner)
	return stats, err
}

type microState struct {
	TaskVersion int64 `json:"taskVersion"`
	NextIndex   int   `json:"nextIndex"`
	Completed   bool  `json:"completed"`
	RetryIndex  *int  `json:"retryIndex,omitempty"`
}
type microResult struct {
	microState
	Correct         bool          `json:"correct"`
	Feedback        string        `json:"feedback"`
	AwardedXP       int           `json:"awardedXp"`
	FirstCompletion bool          `json:"firstCompletion"`
	Practice        practiceStats `json:"practice"`
}

func microProgress(ctx context.Context, tx *sql.Tx, owner, id string) (content.Record, microState, error) {
	task, err := snapshot(ctx, tx, id, 0)
	state := microState{TaskVersion: task.TaskVersion}
	if err != nil {
		return task, state, err
	}
	if task.Kind != "micro" || len(task.Quiz) == 0 {
		return task, state, bad("该关卡不支持即时答题。")
	}
	// Answers must form a solved prefix, even after merging guest progress.
	err = tx.QueryRowContext(ctx, `SELECT count(*) FROM micro_answers WHERE user_id=? AND task_id=? AND task_version=? AND solved=1`, owner, id, task.TaskVersion).Scan(&state.NextIndex)
	state.Completed = state.NextIndex == len(task.Quiz)
	return task, state, err
}

func (a *app) microState(w http.ResponseWriter, r *http.Request, u user) error {
	var state microState
	err := mutation(r.Context(), a.db, func(tx *sql.Tx) error {
		var err error
		id := r.PathValue("id")
		_, state, err = microProgress(r.Context(), tx, u.ID, id)
		if err != nil || !state.Completed {
			return err
		}
		return tx.QueryRowContext(r.Context(), `SELECT min(question_index) FROM micro_answers
           WHERE user_id=? AND task_id=? AND task_version=? AND needs_retry=1`, u.ID, id, state.TaskVersion).Scan(&state.RetryIndex)
	})
	if err != nil {
		return err
	}
	return respond(w, 200, state)
}
func (a *app) microAnswer(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct {
		TaskVersion   int64  `json:"taskVersion"`
		QuestionIndex *int   `json:"questionIndex"`
		Answer        string `json:"answer"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	in.Answer = strings.TrimSpace(in.Answer)
	if in.QuestionIndex == nil || in.TaskVersion < 1 || in.Answer == "" || utf8.RuneCountInString(in.Answer) > 200 {
		return bad("需要有效的关卡版本、题号和不超过 200 字的答案。")
	}
	ctx, id, i := r.Context(), r.PathValue("id"), *in.QuestionIndex
	var out microResult
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		task, state, err := microProgress(ctx, tx, u.ID, id)
		if err != nil {
			return err
		}
		if in.TaskVersion != task.TaskVersion {
			return conflict("本关已更新，请同步后重新进入。")
		}
		if i < 0 || i >= len(task.Quiz) {
			return bad("题号无效。")
		}
		if i > state.NextIndex {
			return conflict("请先答对前面的题目。")
		}
		q := task.Quiz[i]
		if q.Type == "choice" && !q.HasOption(in.Answer) {
			return bad("请选择题目中的一个选项。")
		}
		out.microState = state
		out.Correct = q.Correct(in.Answer)
		out.Feedback = q.Hint
		if out.Correct {
			out.Feedback = q.Explanation
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO micro_answers(user_id,task_id,task_version,question_index,solved,needs_retry)
   VALUES(?,?,?,?,?,?) ON CONFLICT(user_id,task_id,task_version,question_index) DO UPDATE SET
   solved=max(solved,excluded.solved),needs_retry=excluded.needs_retry,updated_at=excluded.updated_at`, u.ID, id, task.TaskVersion, i, out.Correct, !out.Correct)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO progress(user_id,task_id,task_version) VALUES(?,?,?)
   ON CONFLICT(user_id,task_id) DO UPDATE SET task_version=excluded.task_version,updated_at=excluded.updated_at`, u.ID, id, task.TaskVersion)
		if err != nil {
			return err
		}
		if out.Correct && i == state.NextIndex {
			out.NextIndex++
			out.Completed = out.NextIndex == len(task.Quiz)
			if out.Completed {
				out.FirstCompletion, err = creditCompletion(ctx, tx, u.ID, task)
				if err != nil {
					return err
				}
				if out.FirstCompletion {
					out.AwardedXP = task.XP
				}
			}
		}
		out.Practice, err = practice(ctx, tx, u.ID, time.Now())
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, out)
}
