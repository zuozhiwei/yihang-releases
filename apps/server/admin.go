package main

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
)

type adminUser struct {
	user
	Qualifications []string `json:"qualifications"`
	ReviewTasks    []string `json:"reviewTasks"`
}

func (a *app) users(w http.ResponseWriter, r *http.Request, _ user) error {
	limit, offset := pagination(r)
	ctx := r.Context()
	var items []adminUser
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		ids, err := readRows(ctx, tx, `SELECT id FROM users WHERE role<>'guest' AND merged_into IS NULL
			AND instr(lower(username),lower(?))>0 ORDER BY username,id LIMIT ? OFFSET ?`, func(rows *sql.Rows) (string, error) {
			var id string
			err := rows.Scan(&id)
			return id, err
		}, strings.TrimSpace(r.URL.Query().Get("q")), limit, offset)
		if err != nil {
			return err
		}
		items = make([]adminUser, 0, len(ids))
		for _, id := range ids {
			current, err := a.loadUser(ctx, tx, id)
			if err != nil {
				return err
			}
			qualifications, err := readRows(ctx, tx, `SELECT dimension FROM rating_qualifications WHERE user_id=? ORDER BY dimension`,
				func(rows *sql.Rows) (string, error) {
					var value string
					err := rows.Scan(&value)
					return value, err
				}, id)
			if err != nil {
				return err
			}
			tasks, err := readRows(ctx, tx, "SELECT task_id FROM course_reviewers WHERE reviewer_id=? ORDER BY task_id", func(rows *sql.Rows) (string, error) {
				var taskID string
				err := rows.Scan(&taskID)
				return taskID, err
			}, id)
			if err != nil {
				return err
			}
			items = append(items, adminUser{user: current, Qualifications: qualifications, ReviewTasks: tasks})
		}
		return nil
	})
	if err != nil {
		return err
	}
	return writeList(w, items)
}

func (a *app) editRole(w http.ResponseWriter, r *http.Request, u user) error {
	var input struct {
		Role string `json:"role"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if input.Role != "student" && input.Role != "mentor" && input.Role != "admin" {
		return bad("请选择有效的平台注册角色。")
	}
	id := r.PathValue("id")
	if u.ID == id && input.Role != "admin" {
		return conflict("不能解除当前管理员自身权限。")
	}
	ctx := r.Context()
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		target, err := a.loadUser(ctx, tx, id)
		if err != nil {
			return databaseError(err)
		}
		if target.Role == "guest" {
			return denied()
		}
		if target.Role == input.Role {
			return nil
		}
		if _, err := tx.ExecContext(ctx, "UPDATE users SET role=? WHERE id=?", input.Role, id); err != nil {
			return err
		}
		// Teaching permissions do not grant or revoke personal mentorships.
		return audited(ctx, tx, u, "user.role", id, target.Role+" → "+input.Role)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (a *app) editQualifications(w http.ResponseWriter, r *http.Request, u user) error {
	var input struct {
		Dimensions []string `json:"dimensions"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	seen := make(map[string]bool)
	for _, dimension := range input.Dimensions {
		if !slices.Contains(dimensions, dimension) || seen[dimension] {
			return bad("正式评审资格维度无效或重复。")
		}
		seen[dimension] = true
	}
	id := r.PathValue("id")
	ctx := r.Context()
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		target, err := a.loadUser(ctx, tx, id)
		if err != nil {
			return databaseError(err)
		}
		if target.Role == "guest" {
			return denied()
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM rating_qualifications WHERE user_id=?", id); err != nil {
			return err
		}
		for _, dimension := range input.Dimensions {
			if _, err := tx.ExecContext(ctx, "INSERT INTO rating_qualifications VALUES(?,?)", id, dimension); err != nil {
				return err
			}
		}
		return audited(ctx, tx, u, "rating.qualifications", id, strings.Join(input.Dimensions, ","))
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (a *app) adjustXP(w http.ResponseWriter, r *http.Request, u user) error {
	var input struct {
		TaskID         string `json:"taskId"`
		Amount         int    `json:"amount"`
		Reason         string `json:"reason"`
		IdempotencyKey string `json:"idempotencyKey"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if input.Amount == 0 || input.Amount > 1000 || input.Amount < -1000 || strings.TrimSpace(input.Reason) == "" ||
		len(input.Reason) > 2000 || len(input.IdempotencyKey) < 12 || len(input.IdempotencyKey) > 128 {
		return bad("经验调整需要理由、有效额度和幂等键。")
	}
	ctx := r.Context()
	id := r.PathValue("id")
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		target, err := a.loadUser(ctx, tx, id)
		if err != nil {
			return databaseError(err)
		}
		var reason, taskID string
		var prior int
		err = tx.QueryRowContext(ctx, "SELECT reason,task_id,amount FROM xp_ledger WHERE idempotency_key=?", input.IdempotencyKey).
			Scan(&reason, &taskID, &prior)
		if err == nil {
			var priorUser string
			if err := tx.QueryRowContext(ctx, "SELECT user_id FROM xp_ledger WHERE idempotency_key=?", input.IdempotencyKey).Scan(&priorUser); err != nil {
				return err
			}
			if priorUser == id && reason == input.Reason && taskID == input.TaskID && prior == input.Amount {
				return nil
			}
			return conflict("此经验调整幂等键已使用。")
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if target.XP+input.Amount < 0 {
			return bad("调整后的经验不能小于 0。")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO xp_ledger(user_id,task_id,reward_type,amount,reason,idempotency_key)
			VALUES(?,?,'adjustment',?,?,?)`, id, input.TaskID, input.Amount, input.Reason, input.IdempotencyKey); err != nil {
			return err
		}
		if err := refreshMentoring(ctx, tx, id); err != nil {
			return err
		}
		return audited(ctx, tx, u, "xp.adjust", id, input.Reason)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

type auditEntry struct {
	ActorName string `json:"actorName,omitempty"`
	ID        int64  `json:"id"`
	ActorID   string `json:"actorId"`
	Action    string `json:"action"`
	Target    string `json:"target"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"createdAt"`
}

func (a *app) audit(w http.ResponseWriter, r *http.Request, _ user) error {
	limit, offset := pagination(r)
	items, err := readRows(r.Context(), a.db, `SELECT a.id,COALESCE(a.actor_id,''),COALESCE(u.username,''),a.action,a.target,a.detail,a.created_at
        FROM audit a LEFT JOIN users u ON u.id=a.actor_id ORDER BY a.id DESC LIMIT ? OFFSET ?`,
		func(rows *sql.Rows) (auditEntry, error) {
			var v auditEntry
			err := rows.Scan(&v.ID, &v.ActorID, &v.ActorName, &v.Action, &v.Target, &v.Detail, &v.CreatedAt)
			return v, err
		}, limit, offset)
	if err != nil {
		return err
	}
	return writeList(w, items)
}

func (a *app) importContent(w http.ResponseWriter, r *http.Request, _ user) error {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return failure{413, "PAYLOAD_TOO_LARGE", "课程导入上限为 4 MiB。"}
	}
	if err := a.courses.Import(r.Context(), data); err != nil {
		return bad(err.Error())
	}
	result, err := a.courses.Drafts(r.Context())
	if err != nil {
		return err
	}
	return respond(w, 200, result)
}

func (a *app) discardDraft(w http.ResponseWriter, r *http.Request, _ user) error {
	if err := a.courses.DiscardDraft(r.Context(), r.PathValue("group"), r.PathValue("id")); err != nil {
		return bad(err.Error())
	}
	w.WriteHeader(204)
	return nil
}
