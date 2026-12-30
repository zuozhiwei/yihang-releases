// Package offlinecatalog builds and reads the desktop app's standalone course
// database. The student cache holds only public records. Offline feedback
// belongs to the local grader and must never be returned by the UI bridge.
package offlinecatalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"allstack/internal/content"
	_ "modernc.org/sqlite"
)

type gradingKey struct {
	Answers     []string `json:"answers"`
	Hint        string   `json:"hint"`
	Explanation string   `json:"explanation"`
}

func open(path, options string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(absolute), RawQuery: options}
	if !strings.HasPrefix(uri.Path, "/") {
		uri.Path = "/" + uri.Path
	}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// Read loads the app's immutable offline database. Call Batch.Public before
// writing a learner's local cache or sending records to the browser.
func Read(ctx context.Context, path string) (content.Batch, error) {
	db, err := open(path, "mode=ro&immutable=1")
	if err != nil {
		return content.Batch{}, err
	}
	defer db.Close()
	var schema int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&schema); err != nil {
		return content.Batch{}, err
	}
	if schema != content.SchemaVersion {
		return content.Batch{}, content.ErrVersion
	}
	batch, err := content.CachedSnapshot(ctx, db)
	if err != nil {
		return content.Batch{}, err
	}
	query, err := db.PrepareContext(ctx, "SELECT quiz FROM offline_quiz WHERE task_id=? AND task_version=?")
	if err != nil {
		return content.Batch{}, err
	}
	defer query.Close()
	for _, task := range batch.Upserts["tasks"] {
		if task.Kind != "micro" {
			continue
		}
		var payload string
		if err := query.QueryRowContext(ctx, task.ID, task.TaskVersion).Scan(&payload); err != nil {
			return content.Batch{}, fmt.Errorf("读取 %s 的离线练习：%w", task.ID, err)
		}
		var keys []gradingKey
		if err := json.Unmarshal([]byte(payload), &keys); err != nil || len(keys) != len(task.Quiz) {
			return content.Batch{}, fmt.Errorf("%w：%s 的离线题目不完整", content.ErrBadRecord, task.ID)
		}
		for i, key := range keys {
			q := &task.Quiz[i]
			q.Answers, q.Hint, q.Explanation = key.Answers, key.Hint, key.Explanation
		}
	}
	if err := batch.ValidateSnapshot(); err != nil {
		return content.Batch{}, err
	}
	return batch, nil
}
