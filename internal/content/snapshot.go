package content

import (
	"context"
	"database/sql"
)

// PublishedSnapshot reads an existing server in one transaction. Unlike
// NewStore, it never migrates or seeds the source database during packaging.
func PublishedSnapshot(ctx context.Context, db *sql.DB) (Batch, error) {
	return (&Store{db: db}).Sync(ctx, 0)
}

// CachedSnapshot reads an immutable, already initialized student cache.
func CachedSnapshot(ctx context.Context, db *sql.DB) (Batch, error) {
	return (&Cache{db: db}).List(ctx)
}

// ValidateSnapshot verifies a full published catalog including grading keys.
func (b Batch) ValidateSnapshot() error {
	if b.SchemaVersion != SchemaVersion || b.FromVersion != 0 || b.ToVersion < 1 || len(b.DeletedIDs) != 0 {
		return ErrVersion
	}
	if len(b.Upserts["tasks"]) == 0 {
		return ErrBadRecord
	}
	for _, group := range []string{"tasks", "projects"} {
		for _, r := range b.Upserts[group] {
			if r.TaskVersion < 1 || r.RuleVersion < 1 || r.RubricVersion < 1 {
				return ErrVersion
			}
		}
	}
	if err := b.validate(); err != nil {
		return err
	}
	return validateGraph(Batch{}, b)
}
