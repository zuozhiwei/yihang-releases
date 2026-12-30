package localstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// A queued request carries its original idempotency key. Keep it intact even
// when the learner already has another draft for the same task.
func draftPriority(raw string) int {
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &fields) != nil {
		return 1
	}
	if string(fields["pending"]) == "true" || (fields["outgoing"] != nil && string(fields["outgoing"]) != "null") {
		return 2
	}
	for key, value := range fields {
		if key != "seen" && string(value) != `""` && string(value) != "null" && string(value) != "false" {
			return 1
		}
	}
	return 0
}

func preserveDrafts(ctx context.Context, tx *sql.Tx, source, target string) error {
	if _, err := tx.ExecContext(ctx, "UPDATE draft_backups SET profile=? WHERE profile=?", target, source); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT a.key,a.value,b.value FROM settings a
		JOIN settings b ON b.profile=? AND b.key=a.key
		WHERE a.profile=? AND a.key GLOB 'task/*' AND a.value<>b.value`, target, source)
	if err != nil {
		return err
	}
	defer rows.Close()
	type conflict struct{ key, incoming, current string }
	var items []conflict
	for rows.Next() {
		var item conflict
		if err := rows.Scan(&item.key, &item.incoming, &item.current); err != nil {
			return err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range items {
		backup := item.incoming
		if draftPriority(item.incoming) > draftPriority(item.current) {
			if _, err := tx.ExecContext(ctx, "UPDATE settings SET value=? WHERE profile=? AND key=?", item.incoming, target, item.key); err != nil {
				return err
			}
			backup = item.current
		}
		if draftPriority(backup) > 0 {
			if _, err := tx.ExecContext(ctx, "INSERT INTO draft_backups(profile,key,value) VALUES(?,?,?)", target, item.key, backup); err != nil {
				return err
			}
		}
	}
	return nil
}

type DraftBackup struct {
	ID        int64  `json:"id"`
	TaskID    string `json:"taskId"`
	CreatedAt string `json:"createdAt"`
	Pending   bool   `json:"pending"`
}

func (s *Store) DraftBackups(ctx context.Context, profile string) ([]DraftBackup, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,substr(key,6),created_at,
		COALESCE(json_extract(value,'$.pending'),0) OR json_extract(value,'$.outgoing') IS NOT NULL
		FROM draft_backups WHERE profile=? ORDER BY id DESC`, profile)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	backups := []DraftBackup{}
	for rows.Next() {
		var item DraftBackup
		if err := rows.Scan(&item.ID, &item.TaskID, &item.CreatedAt, &item.Pending); err != nil {
			return nil, err
		}
		backups = append(backups, item)
	}
	return backups, rows.Err()
}

// Restore swaps the current draft into the backups without re-submitting it.
func (s *Store) RestoreDraft(ctx context.Context, profile string, id int64) (string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var key, value string
	err = tx.QueryRowContext(ctx, "SELECT key,value FROM draft_backups WHERE profile=? AND id=?", profile, id).Scan(&key, &value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errors.New("此账号没有对应的备份，请刷新重试")
	}
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO draft_backups(profile,key,value)
		SELECT profile,key,value FROM settings WHERE profile=? AND key=? AND value<>?`, profile, key, value); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings(profile,key,value) VALUES(?,?,?)
		ON CONFLICT(profile,key) DO UPDATE SET value=excluded.value`, profile, key, value); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM draft_backups WHERE profile=? AND id=?", profile, id); err != nil {
		return "", err
	}
	return strings.TrimPrefix(key, "task/"), tx.Commit()
}
