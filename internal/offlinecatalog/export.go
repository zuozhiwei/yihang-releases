package offlinecatalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"

	"allstack/internal/content"
)

func published(ctx context.Context, source string) (content.Batch, error) {
	if source != "" {
		// Live publishers may have newer commits in the WAL. Do not use
		// immutable=1 here or read the main database file in isolation.
		db, err := open(source, "mode=ro&_pragma=busy_timeout(5000)")
		if err != nil {
			return content.Batch{}, err
		}
		defer db.Close()
		return content.PublishedSnapshot(ctx, db)
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return content.Batch{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	store, err := content.NewStore(ctx, db)
	if err != nil {
		return content.Batch{}, err
	}
	if err := store.Seed(ctx); err != nil {
		return content.Batch{}, err
	}
	return store.Sync(ctx, 0)
}

// Export creates a new database from published records only. Building a fresh
// cache instead of copying server pages excludes drafts, history and accounts.
// An empty source explicitly selects the built-in course seed.
func Export(ctx context.Context, source, destination string) (content.Batch, error) {
	batch, err := published(ctx, source)
	if err != nil {
		return content.Batch{}, err
	}
	if err := batch.ValidateSnapshot(); err != nil {
		return content.Batch{}, err
	}
	file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return content.Batch{}, err
	}
	if err := file.Close(); err != nil {
		os.Remove(destination)
		return content.Batch{}, err
	}
	if err := write(ctx, destination, batch); err != nil {
		os.Remove(destination)
		return content.Batch{}, err
	}
	return batch, nil
}

func write(ctx context.Context, path string, batch content.Batch) error {
	db, err := open(path, "mode=rw")
	if err != nil {
		return err
	}
	defer db.Close()
	cache, err := content.NewCache(ctx, db)
	if err != nil {
		return err
	}
	if err := cache.Apply(ctx, batch.Public()); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version=%d", content.SchemaVersion)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE offline_quiz (
		task_id TEXT PRIMARY KEY, task_version INTEGER NOT NULL,
		quiz TEXT NOT NULL CHECK(json_valid(quiz))
	)`); err != nil {
		return err
	}
	for _, task := range batch.Upserts["tasks"] {
		if task.Kind != "micro" {
			continue
		}
		keys := make([]gradingKey, len(task.Quiz))
		for i, q := range task.Quiz {
			keys[i] = gradingKey{q.Answers, q.Hint, q.Explanation}
		}
		encoded, err := json.Marshal(keys)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO offline_quiz(task_id, task_version, quiz) VALUES(?, ?, ?)",
			task.ID, task.TaskVersion, string(encoded)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
