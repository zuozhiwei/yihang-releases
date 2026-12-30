package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
)

func (a *app) studentRoutes(m *http.ServeMux) {
	route(m, "GET /api/me/reading/{taskId}", a.secured(a.readCourses))
	route(m, "PUT /api/me/reading/{taskId}", a.actorLimited("reading", 120, a.readCourses))
	route(m, "GET /api/me/checks", a.secured(a.recentChecks))
	route(m, "PUT /api/me/checks/{taskId}", a.actorLimited("checks", 60, a.saveCheck))
}

type readingState struct {
	TaskVersion int64    `json:"taskVersion"`
	CourseID    string   `json:"courseId"`
	Read        []string `json:"read"`
}

// Each course is marked independently. Finishing the last one still uses the
// regular first-read reward endpoint, with its unique XP ledger key.
func (a *app) readCourses(w http.ResponseWriter, r *http.Request, u user) error {
	var in, out readingState
	if r.Method == http.MethodPut {
		if err := decode(w, r, &in); err != nil {
			return err
		}
	}
	ctx := r.Context()
	id := r.PathValue("taskId")
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		task, err := snapshot(ctx, tx, id, 0)
		if err != nil {
			return err
		}
		out.TaskVersion = task.TaskVersion
		out.Read = []string{}
		if r.Method == http.MethodPut {
			if in.TaskVersion != task.TaskVersion {
				return conflict("课程已更新，请同步后再保存阅读进度。")
			}
			valid := map[string]bool{}
			for _, course := range task.Tutorials {
				valid[course.ID] = true
			}
			if !valid[in.CourseID] || len(in.Read) > len(valid) {
				return bad("课程不属于本关。")
			}
			done := map[string]bool{}
			for _, courseID := range in.Read {
				if !valid[courseID] || done[courseID] {
					return bad("阅读记录有误。")
				}
				done[courseID] = true
			}
			// Save the selected course last so its row is the bookmark, including same-ms writes.
			for _, key := range append(in.Read, in.CourseID) {
				if _, err = tx.ExecContext(ctx, `INSERT INTO lesson_reading(user_id,task_id,task_version,course_id,completed)
        VALUES(?,?,?,?,?) ON CONFLICT(user_id,task_id,task_version,course_id) DO UPDATE SET
        completed=max(lesson_reading.completed,excluded.completed),updated_at=excluded.updated_at,rowid=excluded.rowid`, u.ID, id, task.TaskVersion, key, done[key]); err != nil {
					return err
				}
			}
		}
		rows, err := tx.QueryContext(ctx, `SELECT course_id,completed FROM lesson_reading WHERE user_id=? AND task_id=? AND task_version=? ORDER BY updated_at DESC,rowid DESC`, u.ID, id, task.TaskVersion)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var key string
			var complete bool
			if err := rows.Scan(&key, &complete); err != nil {
				return err
			}
			if out.CourseID == "" {
				out.CourseID = key
			}
			if complete {
				out.Read = append(out.Read, key)
			}
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}
	return respond(w, 200, out)
}

type sharedCheck struct {
	TaskID    string   `json:"taskId"`
	Report    selfTest `json:"report"`
	CreatedAt string   `json:"createdAt"`
}

func (a *app) recentChecks(w http.ResponseWriter, r *http.Request, u user) error {
	items, err := readRows(r.Context(), a.db, `SELECT c.task_id,c.report,c.updated_at FROM learning_checks c JOIN content_records t
  ON t.id=c.task_id AND t.kind IN ('tasks','projects') AND t.deleted=0 AND json_extract(t.payload,'$.taskVersion')=json_extract(c.report,'$.taskVersion')
  WHERE c.user_id=? ORDER BY c.updated_at DESC`, func(rows *sql.Rows) (sharedCheck, error) {
		var v sharedCheck
		var raw []byte
		if err := rows.Scan(&v.TaskID, &raw, &v.CreatedAt); err != nil {
			return v, err
		}
		err := json.Unmarshal(raw, &v.Report)
		return v, err
	}, u.ID)
	if err != nil {
		return err
	}
	return writeList(w, items)
}

// A learner's latest educational self-check may be used to continue on the web.
// Never sync local paths, actual results, credentials, or execution logs.
func (a *app) saveCheck(w http.ResponseWriter, r *http.Request, u user) error {
	var check selfTest
	if err := decode(w, r, &check); err != nil {
		return err
	}
	id := r.PathValue("taskId")
	ctx := r.Context()
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		task, err := snapshot(ctx, tx, id, 0)
		if err != nil {
			return err
		}
		if task.TaskVersion != check.TaskVersion || task.RuleVersion != check.RuleVersion {
			return conflict("验收版本已更新，请同步后重新运行。")
		}
		if len(check.Results) == 0 {
			return bad("没有可同步的自测结果。")
		}
		passed, err := evaluateCases(&check, task)
		if err != nil {
			return err
		}
		check.Status = "assertion_failed"
		if passed {
			if requiresCheck(task) && check.WorktreeDigest == "" {
				return missingEvidence()
			}
			check.Status = "passed"
		}
		raw, err := json.Marshal(check)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO learning_checks(user_id,task_id,report) VALUES(?,?,?)
    ON CONFLICT(user_id,task_id) DO UPDATE SET report=excluded.report,updated_at=excluded.updated_at`, u.ID, id, string(raw))
		if err != nil || task.Evaluation != "local" {
			return err
		}
		// A local exercise records learning progress only. Reuse the first-pass
		// ledger so rechecks, guest merges and later versions cannot double-pay.
		_, err = tx.ExecContext(ctx, `INSERT INTO progress(user_id,task_id,task_version) VALUES(?,?,?)
			ON CONFLICT(user_id,task_id) DO UPDATE SET task_version=excluded.task_version,
			updated_at=excluded.updated_at`, u.ID, id, task.TaskVersion)
		if err == nil && passed {
			return complete(ctx, tx, u.ID, task)
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
