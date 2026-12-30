package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

type Cache struct {
	db *sql.DB
}

const resetPreview = `DELETE FROM content_cache_records WHERE EXISTS(SELECT 1 FROM content_cache_state WHERE version=0 AND has_preview=1);
    UPDATE content_cache_state SET has_preview=0 WHERE version=0;`

func NewCache(ctx context.Context, db *sql.DB) (*Cache, error) {
	if err := migrate(ctx, db, "content_cache_migrations", []migration{
		{version: 1, script: cacheMigration},
		// Replace only the packaged preview, never a learner's synchronized data.
		{version: 2, script: resetPreview},
		{version: 3, script: resetPreview},
		{version: 4, script: resetPreview},
		{version: 5, script: resetPreview},
		{version: 6, script: resetPreview},
		{version: 7, script: resetPreview},
		{version: 8, script: resetPreview},
	}); err != nil {
		return nil, err
	}
	return &Cache{db: db}, nil
}

func (c *Cache) Version(ctx context.Context) (int64, error) {
	version, _, err := cacheState(ctx, c.db)
	return version, err
}

func cacheState(ctx context.Context, q Queryer) (int64, bool, error) {
	var version int64
	var hasPreview bool
	err := q.QueryRowContext(ctx, `SELECT version, has_preview FROM content_cache_state WHERE singleton=1`).Scan(&version, &hasPreview)
	return version, hasPreview, err
}

func (c *Cache) List(ctx context.Context) (Batch, error) {
	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Batch{}, err
	}
	defer tx.Rollback()
	version, _, err := cacheState(ctx, tx)
	if err != nil {
		return Batch{}, err
	}
	batch, err := listCached(ctx, tx, version)
	if err != nil {
		return Batch{}, err
	}
	if needsHierarchyUpgrade(batch) {
		batch = upgradeHierarchy(batch, newHierarchyIDs(batch))
	}
	return batch, tx.Commit()
}

func listCached(ctx context.Context, tx *sql.Tx, version int64) (Batch, error) {
	rows, err := tx.QueryContext(ctx, `SELECT kind, id, payload, 0 FROM content_cache_records
		ORDER BY kind, json_extract(payload, '$.order'), id`)
	if err != nil {
		return Batch{}, err
	}
	return scanBatch(emptyBatch(0, version), rows)
}

// Seed supplies an offline preview. It leaves the sync version at zero until
// the server's first full snapshot replaces it.
func (c *Cache) Seed(ctx context.Context) error {
	return c.seedWith(ctx, readSeed)
}

// SeedPreview accepts the public, build-time snapshot. Keeping it separate
// from readSeed allows the linker to exclude the teacher catalog on desktop.
func (c *Cache) SeedPreview(ctx context.Context, data []byte) error {
	return c.seedWith(ctx, func() (Batch, error) {
		b := emptyBatch(0, 0)
		if err := json.Unmarshal(data, &b.Upserts); err != nil {
			return Batch{}, err
		}
		if len(b.Upserts) == 0 {
			return Batch{}, ErrBadRecord
		}
		if err := b.validateFor(true); err != nil {
			return Batch{}, err
		}
		return b, validateGraph(b, Batch{})
	})
}

func (c *Cache) seedWith(ctx context.Context, load func() (Batch, error)) error {
	tx, version, hasPreview, err := c.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if version == 0 && !hasPreview {
		batch, err := load()
		if err != nil {
			return err
		}
		for group, records := range batch.Upserts {
			for i, record := range records {
				if historyGroup(group) {
					records[i] = record.versioned(Record{})
				}
			}
		}
		if err := writeCached(ctx, tx, batch.Public()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE content_cache_state SET has_preview=1 WHERE singleton=1`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (c *Cache) Apply(ctx context.Context, batch Batch) error {
	return c.apply(ctx, batch, false)
}

// Replace applies a fresh public snapshot even if the cached version is invalid.
func (c *Cache) Replace(ctx context.Context, batch Batch) error {
	if batch.FromVersion != 0 {
		return ErrVersion
	}
	return c.apply(ctx, batch, true)
}

func (c *Cache) apply(ctx context.Context, batch Batch, replace bool) error {
	batch = batch.Public()
	if batch.SchemaVersion != SchemaVersion || batch.FromVersion < 0 || batch.ToVersion < batch.FromVersion ||
		(batch.FromVersion == batch.ToVersion && (len(batch.Upserts) != 0 || len(batch.DeletedIDs) != 0)) {
		return ErrVersion
	}
	if err := batch.validateFor(true); err != nil {
		return err
	}
	for _, group := range []string{"tasks", "projects"} {
		for _, record := range batch.Upserts[group] {
			if record.TaskVersion < 1 || record.RuleVersion < 1 || record.RubricVersion < 1 {
				return fmt.Errorf("%w：%s 缺少历史版本", ErrVersion, record.ID)
			}
		}
	}
	tx, local, _, err := c.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if !replace && local != batch.FromVersion {
		return fmt.Errorf("%w：本地为 %d，增量从 %d 开始", ErrVersion, local, batch.FromVersion)
	}
	if !replace && batch.FromVersion == batch.ToVersion {
		return tx.Commit()
	}
	if batch.FromVersion == 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM content_cache_records`); err != nil {
			return err
		}
	}
	current, err := listCached(ctx, tx, local)
	if err != nil {
		return err
	}
	if err := validateGraph(current, batch); err != nil {
		return err
	}
	if err := writeCached(ctx, tx, batch); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE content_cache_state SET version=?, has_preview=0 WHERE singleton=1`, batch.ToVersion); err != nil {
		return err
	}
	return tx.Commit()
}

func (c *Cache) beginWrite(ctx context.Context) (*sql.Tx, int64, bool, error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE content_cache_state SET version=version WHERE singleton=1`); err != nil {
		tx.Rollback()
		return nil, 0, false, err
	}
	version, hasPreview, err := cacheState(ctx, tx)
	if err != nil {
		tx.Rollback()
		return nil, 0, false, err
	}
	return tx, version, hasPreview, nil
}

func writeCached(ctx context.Context, tx *sql.Tx, batch Batch) error {
	for _, group := range groups {
		for _, record := range batch.Upserts[group] {
			payload, err := json.Marshal(record)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO content_cache_records(kind, id, payload) VALUES(?, ?, ?)
				ON CONFLICT(kind, id) DO UPDATE SET payload=excluded.payload`, group, record.ID, string(payload)); err != nil {
				return err
			}
		}
		for _, id := range batch.DeletedIDs[group] {
			if _, err := tx.ExecContext(ctx, `DELETE FROM content_cache_records WHERE kind=? AND id=?`, group, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// Reset rebuilds the public cache state without touching personal tables.
func (c *Cache) Reset(ctx context.Context) error {
	tx, _, _, err := c.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM content_cache_records`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE content_cache_state SET version=0, has_preview=0 WHERE singleton=1`); err != nil {
		return err
	}
	return tx.Commit()
}

// SeedPublishedPreview installs an immutable release as a first-run preview.
// Keep the real task and rule versions, but force the first server sync to
// request a full copy (schools may publish different courses at the same version).
func (c *Cache) SeedPublishedPreview(ctx context.Context, release Batch) error {
	if err := release.ValidateSnapshot(); err != nil {
		return err
	}
	tx, version, _, err := c.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if version != 0 {
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM content_cache_records"); err != nil {
		return err
	}
	if err := writeCached(ctx, tx, release.Public()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE content_cache_state SET has_preview=1 WHERE singleton=1"); err != nil {
		return err
	}
	return tx.Commit()
}
