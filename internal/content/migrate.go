package content

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
)

//go:embed migrations/001_server.sql
var serverMigration string

//go:embed migrations/001_cache.sql
var cacheMigration string

type migration struct {
	version int
	script  string
	apply   func(context.Context, *sql.Tx) error
}

func migrate(ctx context.Context, db *sql.DB, table string, migrations []migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS `+table+` (version INTEGER PRIMARY KEY)`); err != nil {
		return err
	}
	for _, entry := range migrations {
		result, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO `+table+`(version) VALUES (?)`, entry.version)
		if err != nil {
			return err
		}
		applied, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if applied == 0 {
			continue
		}
		if entry.script != "" {
			if _, err := tx.ExecContext(ctx, entry.script); err != nil {
				return fmt.Errorf("应用课程迁移 %d：%w", entry.version, err)
			}
		}
		if entry.apply != nil {
			if err := entry.apply(ctx, tx); err != nil {
				return fmt.Errorf("应用课程数据迁移 %d：%w", entry.version, err)
			}
		}
	}
	return tx.Commit()
}
