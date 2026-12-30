package main

import (
	"allstack/internal/feedback"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strings"
	"time"
)

type feedbackEntry struct {
	feedback.Report
	CreatedAt string `json:"createdAt"`
	Status    string `json:"status"`
	Similar   int    `json:"similar"`
}

func (a *app) feedbackRoutes(m *http.ServeMux) {
	route(m, "POST /api/feedback", a.limited("feedback", 30, a.receiveFeedback))
	route(m, "GET /api/admin/feedback", a.admin(a.feedbackList))
	route(m, "PATCH /api/admin/feedback/{id}", a.admin(a.updateFeedback))
}

func (a *app) receiveFeedback(w http.ResponseWriter, r *http.Request) error {
	if typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); typ != "application/json" {
		return bad("请提交 JSON 格式的反馈。")
	}
	if err := a.consume(w, "feedback-total", 240); err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, 12<<10)
	var report feedback.Report
	if err := decode(w, r, &report); err != nil {
		return err
	}
	report.Description = strings.TrimSpace(report.Description)
	if err := report.Validate(); err != nil {
		return bad(err.Error())
	}
	hint := report.Category + "|" + strings.Join(report.Frames, "|")
	if report.Kind == "manual" {
		hint = report.Description
	}
	digest := sha256.Sum256([]byte(strings.Join([]string{report.Kind, report.Platform, report.Version, report.Area, hint}, "\n")))
	frames, _ := json.Marshal(report.Frames)
	ctx := r.Context()
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		// A timed-out client can retry the exact same submission without double counting.
		_, err := tx.ExecContext(ctx, `INSERT INTO feedback_reports
      (id,kind,version,platform,area,category,occurred_at,frames,description,fingerprint)
      VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, report.ID, report.Kind, report.Version,
			report.Platform, report.Area, report.Category, report.OccurredAt, string(frames), report.Description, fmt.Sprintf("%x", digest))
		if err != nil {
			return err
		}
		var n int
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM feedback_reports").Scan(&n); err != nil {
			return err
		}
		if n > 10000 {
			return failure{503, "FULL", "反馈箱暂时已满，请稍后重试。"}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return respond(w, 201, map[string]string{"id": report.ID})
}

// Reports are independent of learning records. Keep a bounded history.
func (a *app) pruneFeedback(ctx context.Context) error {
	_, err := a.db.ExecContext(ctx, `DELETE FROM feedback_reports WHERE created_at < strftime('%Y-%m-%dT%H:%M:%fZ','now','-90 days')`)
	return err
}

func (a *app) feedbackList(w http.ResponseWriter, r *http.Request, _ user) error {
	ctx := r.Context()
	if err := a.pruneFeedback(ctx); err != nil {
		return err
	}
	limit, offset := pagination(r)
	where := " WHERE 1=1"
	var args []any
	for _, field := range []string{"kind", "status", "version", "platform"} {
		if v := r.URL.Query().Get(field); v != "" {
			where += " AND f." + field + "=?"
			args = append(args, v)
		}
	}
	var total int
	if err := a.db.QueryRowContext(ctx, "SELECT count(*) FROM feedback_reports f"+where, args...).Scan(&total); err != nil {
		return err
	}
	items, err := readRows(ctx, a.db, `SELECT f.id,f.kind,f.version,f.platform,f.area,f.category,f.occurred_at,
    f.frames,f.description,f.created_at,f.status,(SELECT count(*) FROM feedback_reports b WHERE b.fingerprint=f.fingerprint)
    FROM feedback_reports f`+where+" ORDER BY f.created_at DESC,f.rowid DESC LIMIT ? OFFSET ?", func(rows *sql.Rows) (feedbackEntry, error) {
		var e feedbackEntry
		var frames string
		if err := rows.Scan(&e.ID, &e.Kind, &e.Version, &e.Platform, &e.Area, &e.Category, &e.OccurredAt, &frames, &e.Description, &e.CreatedAt, &e.Status, &e.Similar); err != nil {
			return e, err
		}
		err := json.Unmarshal([]byte(frames), &e.Frames)
		return e, err
	}, append(args, limit, offset)...)
	if err != nil {
		return err
	}
	versions, err := readRows(ctx, a.db, "SELECT version FROM feedback_reports GROUP BY version ORDER BY max(created_at) DESC LIMIT 100", func(rows *sql.Rows) (string, error) { var s string; err := rows.Scan(&s); return s, err })
	if err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"items": items, "total": total, "versions": versions})
}

func (a *app) updateFeedback(w http.ResponseWriter, r *http.Request, actor user) error {
	var input struct {
		Status string `json:"status"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	switch input.Status {
	case "new", "investigating", "resolved":
	default:
		return bad("未知处理状态。")
	}
	ctx := r.Context()
	id := r.PathValue("id")
	if err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		var stored string
		if err := tx.QueryRowContext(ctx, "UPDATE feedback_reports SET status=? WHERE id=? RETURNING id", input.Status, id).Scan(&stored); err != nil {
			return databaseError(err)
		}
		return audited(ctx, tx, actor, "feedback.status", stored, input.Status)
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *app) expireFeedback(ctx context.Context) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		_ = a.pruneFeedback(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
