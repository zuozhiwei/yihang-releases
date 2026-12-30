package localstore

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
)

//go:embed migrations/001_initial.sql
var initialMigration string

//go:embed migrations/002_draft_backups.sql
var draftMigration string

//go:embed migrations/003_check_evidence.sql
var evidenceMigration string

type Store struct{ DB *sql.DB }

func New(ctx context.Context, db *sql.DB) (*Store, error) {
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return nil, err
	}
	migrations := []string{initialMigration, draftMigration, evidenceMigration}
	if version < 0 || version > len(migrations) {
		return nil, fmt.Errorf("个人数据库版本 %d 不受支持", version)
	}
	if version < len(migrations) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		for _, statement := range migrations[version:] {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return nil, err
			}
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	return &Store{DB: db}, nil
}

func (s *Store) Read(ctx context.Context, profile, key string) (json.RawMessage, error) {
	var value string
	err := s.DB.QueryRowContext(ctx, "SELECT value FROM settings WHERE profile=? AND key=?", profile, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return json.RawMessage("null"), nil
	}
	return json.RawMessage(value), err
}

func (s *Store) Save(ctx context.Context, profile, key string, value json.RawMessage) error {
	_, err := s.DB.ExecContext(ctx, "INSERT INTO settings(profile,key,value) VALUES (?,?,?) ON CONFLICT(profile,key) DO UPDATE SET value=excluded.value", profile, key, string(value))
	return err
}

func (s *Store) RecordCheck(ctx context.Context, profile, taskID string, taskVersion, ruleVersion int64, result json.RawMessage, digest string) error {
	_, err := s.DB.ExecContext(ctx, "INSERT INTO check_history(profile,task_id,task_version,rule_version,result,worktree_digest,created_at) VALUES (?,?,?,?,?,?,strftime('%Y-%m-%dT%H:%M:%fZ','now'))", profile, taskID, taskVersion, ruleVersion, string(result), digest)
	return err
}

type Check struct {
	WorktreeDigest string          `json:"worktreeDigest,omitempty"`
	TaskVersion    int64           `json:"taskVersion"`
	RuleVersion    int64           `json:"ruleVersion"`
	CreatedAt      string          `json:"createdAt"`
	Result         json.RawMessage `json:"result"`
}

func (s *Store) Checks(ctx context.Context, profile, taskID string) ([]Check, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT task_version,rule_version,strftime('%Y-%m-%dT%H:%M:%fZ',created_at),result,worktree_digest FROM check_history WHERE profile=? AND task_id=? ORDER BY id DESC LIMIT 20", profile, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	checks := []Check{}
	for rows.Next() {
		var item Check
		var raw string
		if err := rows.Scan(&item.TaskVersion, &item.RuleVersion, &item.CreatedAt, &raw, &item.WorktreeDigest); err != nil {
			return nil, err
		}
		item.Result = json.RawMessage(raw)
		checks = append(checks, item)
	}
	return checks, rows.Err()
}

func (s *Store) Adopt(ctx context.Context, source, target string) error {
	if source == target {
		return nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := preserveDrafts(ctx, tx, source, target); err != nil {
		return err
	}
	if err := mergeReading(ctx, tx, source, target); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings SELECT ?,key,value FROM settings WHERE profile=?
		ON CONFLICT(profile,key) DO UPDATE SET value=excluded.value
		WHERE excluded.key GLOB 'progress/*' AND (
		  json_extract(excluded.value,'$.completed') > json_extract(settings.value,'$.completed')
		  OR (json_extract(excluded.value,'$.completed') = json_extract(settings.value,'$.completed')
		    AND json_extract(excluded.value,'$.taskVersion') > json_extract(settings.value,'$.taskVersion'))
		)`, target, source); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE check_history SET profile=? WHERE profile=?", target, source); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM settings WHERE profile=?", source); err != nil {
		return err
	}
	return tx.Commit()
}

type Progress struct {
	TaskID      string
	TaskVersion int64 `json:"taskVersion"`
	Completed   bool  `json:"completed"`
}

func (s *Store) RememberProgress(ctx context.Context, profile string, item Progress) error {
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO settings(profile,key,value) VALUES (?,?,?)
		ON CONFLICT(profile,key) DO UPDATE SET value=excluded.value
		WHERE json_extract(settings.value,'$.completed')=0
		   OR json_extract(excluded.value,'$.completed')=1`, profile, "progress/"+item.TaskID, string(raw))
	return err
}

func (s *Store) PendingProgress(ctx context.Context, profile string) ([]Progress, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT value FROM settings WHERE profile=? AND key GLOB 'progress/*' ORDER BY key`, profile)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Progress{}
	for rows.Next() {
		var value string
		var item Progress
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(value), &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) SentProgress(ctx context.Context, profile string, item Progress) error {
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, "DELETE FROM settings WHERE profile=? AND key=? AND value=?", profile, "progress/"+item.TaskID, string(raw))
	return err
}

// ArchiveProgress takes a permanently rejected record out of the retry queue.
// Matching the exact serialized value protects updates made during the request.
func (s *Store) ArchiveProgress(ctx context.Context, profile string, item Progress) error {
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	key := fmt.Sprintf("archived-progress/%s/%d/%t", item.TaskID, item.TaskVersion, item.Completed)
	_, err = s.DB.ExecContext(ctx, "UPDATE OR REPLACE settings SET key=? WHERE profile=? AND key=? AND value=?", key, profile, "progress/"+item.TaskID, string(raw))
	return err
}

// Merge offline reading only within a single published task version. Keep the
// latest unsent bookmark and the union of the two sets of completed courses.
func mergeReading(ctx context.Context, tx *sql.Tx, source, target string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO settings(profile,key,value)
		SELECT ?,key,value FROM settings WHERE profile=? AND key GLOB 'reading/*'
		ON CONFLICT(profile,key) DO UPDATE SET value=CASE
		WHEN json_extract(excluded.value,'$.taskVersion')>json_extract(settings.value,'$.taskVersion') THEN excluded.value
		WHEN json_extract(excluded.value,'$.taskVersion')=json_extract(settings.value,'$.taskVersion') THEN
		json_set(CASE WHEN json_extract(excluded.value,'$.dirty') OR NOT COALESCE(json_extract(settings.value,'$.dirty'),0)
		  THEN excluded.value ELSE settings.value END,
		  '$.read', json((SELECT json_group_array(value) FROM (
		    SELECT value FROM json_each(excluded.value,'$.read')
		    UNION SELECT value FROM json_each(settings.value,'$.read')))))
		ELSE settings.value END`, target, source)
	return err
}
