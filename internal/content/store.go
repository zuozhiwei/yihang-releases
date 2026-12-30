package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"allstack/content/seed"
)

type Store struct {
	db *sql.DB
}

func NewStore(ctx context.Context, db *sql.DB) (*Store, error) {
	if err := migrate(ctx, db, "content_server_migrations", []migration{
		{version: 1, script: serverMigration},
		{version: 2, apply: migrateHierarchy},
		{version: 3, apply: migrateBaseline},
		{version: 4, apply: migrateQuests},
		{version: 5, apply: migrateWording},
		{version: 6, apply: migrateSteps},
		{version: 7, apply: migrateArchive},
		{version: 8, apply: migrateAutomated},
		{version: 9, apply: migrateLearningPath},
	}); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Seed(ctx context.Context) error {
	tx, version, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if version != 0 {
		return tx.Commit()
	}
	baseline, err := readSeed()
	if err != nil {
		return err
	}
	if _, err := publish(ctx, tx, version, baseline); err != nil {
		return err
	}
	return tx.Commit()
}

func readSeed() (Batch, error) {
	return parseRecords([]byte(seed.Data))
}

func parseRecords(data []byte) (Batch, error) {
	batch := emptyBatch(0, 0)
	if err := json.Unmarshal(data, &batch.Upserts); err != nil {
		return Batch{}, fmt.Errorf("%w：导入文件必须按实体类型分组：%v", ErrBadRecord, err)
	}
	if len(batch.Upserts) == 0 {
		return Batch{}, fmt.Errorf("%w：导入文件没有课程数据", ErrBadRecord)
	}
	if err := batch.validate(); err != nil {
		return Batch{}, err
	}
	return batch, nil
}

// Import stages records atomically. Existing live content remains available until Publish.
func (s *Store) Import(ctx context.Context, data []byte) error {
	batch, err := parseRecords(data)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for group, records := range batch.Upserts {
		for _, record := range records {
			if err := saveDraft(ctx, tx, group, record); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Store) SaveDraft(ctx context.Context, group string, record Record) error {
	if err := record.validate(group); err != nil {
		return err
	}
	return saveDraft(ctx, s.db, group, record)
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func saveDraft(ctx context.Context, db executor, group string, record Record) error {
	payload, err := json.Marshal(record.draft())
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO content_drafts(kind, id, payload, deleted)
		VALUES(?, ?, ?, 0)
		ON CONFLICT(kind, id) DO UPDATE SET payload=excluded.payload, deleted=0`,
		group, record.ID, string(payload))
	return err
}

func (s *Store) RemoveDraft(ctx context.Context, group, id string) error {
	if !validGroup(group) || !stableID.MatchString(id) {
		return ErrBadRecord
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO content_drafts(kind, id, payload, deleted)
		VALUES(?, ?, NULL, 1)
		ON CONFLICT(kind, id) DO UPDATE SET payload=NULL, deleted=1`, group, id)
	return err
}

func (s *Store) DiscardDraft(ctx context.Context, group, id string) error {
	if !validGroup(group) || !stableID.MatchString(id) {
		return ErrBadRecord
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM content_drafts WHERE kind=? AND id=?`, group, id)
	return err
}

func (s *Store) Drafts(ctx context.Context) (Batch, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Batch{}, err
	}
	defer tx.Rollback()
	version, err := serverVersion(ctx, tx)
	if err != nil {
		return Batch{}, err
	}
	changes, err := readDrafts(ctx, tx, version)
	if err != nil {
		return Batch{}, err
	}
	return changes, tx.Commit()
}

func readDrafts(ctx context.Context, tx *sql.Tx, version int64) (Batch, error) {
	batch := emptyBatch(version, version)
	rows, err := tx.QueryContext(ctx, `SELECT kind, id, COALESCE(payload, 'null'), deleted
		FROM content_drafts ORDER BY kind, json_extract(payload, '$.order'), id`)
	if err != nil {
		return Batch{}, err
	}
	return scanBatch(batch, rows)
}

func (s *Store) Sync(ctx context.Context, since int64) (Batch, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Batch{}, err
	}
	defer tx.Rollback()
	version, err := serverVersion(ctx, tx)
	if err != nil {
		return Batch{}, err
	}
	if since < 0 || since > version {
		return Batch{}, fmt.Errorf("%w：服务端版本为 %d", ErrVersion, version)
	}
	batch, err := readPublished(ctx, tx, since, version)
	if err != nil {
		return Batch{}, err
	}
	return batch, tx.Commit()
}

func readPublished(ctx context.Context, tx *sql.Tx, since, version int64) (Batch, error) {
	batch := emptyBatch(since, version)
	rows, err := tx.QueryContext(ctx, `SELECT kind, id, payload, deleted FROM content_records
		WHERE published_version > ? AND (? > 0 OR deleted=0)
		ORDER BY kind, json_extract(payload, '$.order'), id`, since, since)
	if err != nil {
		return Batch{}, err
	}
	return scanBatch(batch, rows)
}

func scanBatch(batch Batch, rows *sql.Rows) (Batch, error) {
	defer rows.Close()
	for rows.Next() {
		var group, id, payload string
		var deleted bool
		if err := rows.Scan(&group, &id, &payload, &deleted); err != nil {
			return Batch{}, err
		}
		if deleted {
			batch.DeletedIDs[group] = append(batch.DeletedIDs[group], id)
			continue
		}
		var record Record
		if err := json.Unmarshal([]byte(payload), &record); err != nil {
			return Batch{}, fmt.Errorf("无法读取课程记录 %s/%s：%w", group, id, err)
		}
		batch.Upserts[group] = append(batch.Upserts[group], record)
	}
	return batch, rows.Err()
}

func serverVersion(ctx context.Context, q Queryer) (int64, error) {
	var version int64
	err := q.QueryRowContext(ctx, `SELECT version FROM content_server_state WHERE singleton=1`).Scan(&version)
	return version, err
}

func (s *Store) beginWrite(ctx context.Context) (*sql.Tx, int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	// Acquire the SQLite write lock before establishing a read snapshot.
	if _, err := tx.ExecContext(ctx, `UPDATE content_server_state SET version=version WHERE singleton=1`); err != nil {
		tx.Rollback()
		return nil, 0, err
	}
	version, err := serverVersion(ctx, tx)
	if err != nil {
		tx.Rollback()
		return nil, 0, err
	}
	return tx, version, nil
}

func (s *Store) Publish(ctx context.Context) (Batch, error) {
	return s.PublishWith(ctx, nil)
}

// PublishWith can add release metadata before the publication transaction commits.
func (s *Store) PublishWith(ctx context.Context, after func(*sql.Tx, Batch) error) (Batch, error) {
	tx, version, err := s.beginWrite(ctx)
	if err != nil {
		return Batch{}, err
	}
	defer tx.Rollback()
	drafts, err := readDrafts(ctx, tx, version)
	if err != nil {
		return Batch{}, err
	}
	// An older server may have accepted a draft before stricter rule checks
	// were introduced. Keep it editable, but never publish an invalid rule.
	if err := drafts.validate(); err != nil {
		return Batch{}, err
	}
	changes, err := publish(ctx, tx, version, drafts)
	if err != nil {
		return Batch{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM content_drafts`); err != nil {
		return Batch{}, err
	}
	if after != nil && changes.ToVersion != changes.FromVersion {
		if err := after(tx, changes); err != nil {
			return Batch{}, err
		}
	}
	return changes, tx.Commit()
}

func publish(ctx context.Context, tx *sql.Tx, version int64, drafts Batch) (Batch, error) {
	current, err := readPublished(ctx, tx, 0, version)
	if err != nil {
		return Batch{}, err
	}
	previous := overlay(current, Batch{})
	next := overlay(current, drafts)
	if err := next.validate(); err != nil {
		return Batch{}, err
	}
	oldTutorials, tutorials := previous.tutorials(), next.tutorials()
	taskChanges := append([]Record(nil), drafts.Upserts["tasks"]...)
	explicit := make(map[string]bool)
	for _, task := range taskChanges {
		explicit[task.ID] = true
	}
	revised := make(map[string]bool)
	for _, task := range sortedRecords(next["tasks"]) {
		if sameJSON(oldTutorials[task.ID], tutorials[task.ID]) {
			continue
		}
		revised[task.ID] = true
		if !explicit[task.ID] {
			taskChanges = append(taskChanges, task)
		}
	}
	changes := emptyBatch(version, version)
	nextVersion := version + 1
	count := 0
	for _, group := range groups {
		records := drafts.Upserts[group]
		if group == "tasks" {
			records = taskChanges
		}
		for _, record := range records {
			published, changed, err := publishRecord(ctx, tx, group, record, nextVersion,
				group == "tasks" && revised[record.ID], tutorials[record.ID])
			if err != nil {
				return Batch{}, err
			}
			if changed {
				changes.Upserts[group] = append(changes.Upserts[group], published)
				count++
			}
		}
		for _, id := range drafts.DeletedIDs[group] {
			result, err := tx.ExecContext(ctx, `UPDATE content_records SET deleted=1, published_version=?
				WHERE kind=? AND id=? AND deleted=0`, nextVersion, group, id)
			if err != nil {
				return Batch{}, err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return Batch{}, err
			}
			if n != 0 {
				count++
				changes.DeletedIDs[group] = append(changes.DeletedIDs[group], id)
			}
		}
	}
	if count == 0 {
		return changes, nil
	}
	if err := recordRelease(ctx, tx, nextVersion, count); err != nil {
		return Batch{}, err
	}
	changes.ToVersion = nextVersion
	return changes, nil
}

func recordRelease(ctx context.Context, tx *sql.Tx, version int64, count int) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO content_releases(version, changed_records) VALUES(?, ?)`, version, count); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE content_server_state SET version=? WHERE singleton=1`, version)
	return err
}

func publishRecord(ctx context.Context, tx *sql.Tx, group string, record Record, version int64, revised bool, tutorials []TutorialSnapshot) (Record, bool, error) {
	var previous Record
	var payload string
	var deleted bool
	err := tx.QueryRowContext(ctx, `SELECT payload, deleted FROM content_records WHERE kind=? AND id=?`, group, record.ID).Scan(&payload, &deleted)
	switch {
	case err == nil:
		if err := json.Unmarshal([]byte(payload), &previous); err != nil {
			return Record{}, false, err
		}
		if !deleted && !revised && sameJSON(record.draft(), previous.draft()) {
			return previous, false, nil
		}
	case errors.Is(err, sql.ErrNoRows):
	default:
		return Record{}, false, err
	}
	record = record.draft()
	// A map reorder is part of the catalog release, not a revision of the work.
	prior := previous.draft()
	prior.Order = record.Order
	orderOnly := !deleted && previous.TaskVersion > 0 && !revised && sameJSON(record, prior)
	if historyGroup(group) {
		if orderOnly {
			previous.Order = record.Order
			record = previous
		} else {
			record = record.versioned(previous)
		}
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		return Record{}, false, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO content_records(kind, id, payload, published_version, deleted)
		VALUES(?, ?, ?, ?, 0) ON CONFLICT(kind, id) DO UPDATE SET payload=excluded.payload,
		published_version=excluded.published_version, deleted=0`, group, record.ID, string(encoded), version); err != nil {
		return Record{}, false, fmt.Errorf("发布 %s/%s：%w", group, record.ID, err)
	}
	if historyGroup(group) && !orderOnly {
		snapshot := record
		if group == "tasks" {
			snapshot.Tutorials = tutorials
		}
		frozen, err := json.Marshal(snapshot)
		if err != nil {
			return Record{}, false, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO content_work_history
			(id, task_version, rule_version, rubric_version, published_version, payload) VALUES(?, ?, ?, ?, ?, ?)`,
			record.ID, record.TaskVersion, record.RuleVersion, record.RubricVersion, version, string(frozen))
		if err != nil {
			return Record{}, false, err
		}
	}
	return record, true, nil
}

func (s *Store) Snapshot(ctx context.Context, id string, taskVersion int64) (Record, error) {
	return Snapshot(ctx, s.db, id, taskVersion)
}

func GroupOf(ctx context.Context, q Queryer, id string) (string, error) {
	var group string
	err := q.QueryRowContext(ctx, `SELECT kind FROM content_records
		WHERE kind IN ('tasks', 'projects') AND id=?`, id).Scan(&group)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return group, err
}

func Snapshot(ctx context.Context, q Queryer, id string, taskVersion int64) (Record, error) {
	var payload string
	var tutorials []byte
	var err error
	if taskVersion == 0 {
		// A wording-only release keeps the work version. Read the current work
		// and its ordered tutorials in one snapshot, without rewriting history.
		err = q.QueryRowContext(ctx, `SELECT w.payload, (
			SELECT json_group_array(json(c.payload) ORDER BY json_extract(c.payload,'$.order'),c.id)
			FROM content_records c WHERE w.kind='tasks' AND c.kind='courses' AND c.deleted=0
			AND json_extract(c.payload,'$.taskId')=w.id
		) FROM content_records w WHERE w.kind IN ('tasks','projects') AND w.id=? AND w.deleted=0`, id).Scan(&payload, &tutorials)
	} else {
		err = q.QueryRowContext(ctx, `SELECT payload FROM content_work_history WHERE id=? AND task_version=?`,
			id, taskVersion).Scan(&payload)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return Record{}, ErrNotFound
	}
	if err != nil {
		return Record{}, err
	}
	var record Record
	err = json.Unmarshal([]byte(payload), &record)
	if err == nil && len(tutorials) > 0 {
		err = json.Unmarshal(tutorials, &record.Tutorials)
	}
	return record, err
}

func (b Batch) validate() error { return b.validateFor(false) }

func (b Batch) validateFor(public bool) error {
	seen := make(map[string]bool)
	for group, records := range b.Upserts {
		if !validGroup(group) {
			return ErrBadRecord
		}
		for _, record := range records {
			if err := record.validateFor(group, public); err != nil {
				return err
			}
			key := group + "/" + record.ID
			if seen[key] {
				return fmt.Errorf("%w：同一批次内记录重复 %s", ErrBadRecord, key)
			}
			seen[key] = true
		}
	}
	for group, ids := range b.DeletedIDs {
		if !validGroup(group) {
			return ErrBadRecord
		}
		for _, id := range ids {
			key := group + "/" + id
			if !stableID.MatchString(id) || seen[key] {
				return fmt.Errorf("%w：下架记录无效或重复 %s", ErrBadRecord, key)
			}
			seen[key] = true
		}
	}
	return nil
}
