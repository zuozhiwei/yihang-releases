package main

import (
	"path/filepath"
	"testing"

	"allstack/internal/database"
)

// A pre-upgrade job may already have several deliveries. The current group
// roster and any newer edits to duties must not rewrite the accepted version.
func TestJobSettlementMigration(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "previous.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Seed a disposable pre-settlement database, then use the real migrator twice.
	const old = `
      CREATE TABLE platform_migrations(version TEXT PRIMARY KEY);
      INSERT INTO platform_migrations VALUES('009_team_payments.sql');`
	if _, err := db.Exec(old); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`DELETE FROM platform_migrations WHERE version='009_team_payments.sql';
      INSERT INTO users(id,username,password_hash) VALUES ('u','teacher','-'),('a','alpha','-'),('b','beta','-');
      INSERT INTO organizations(id,owner_id,kind,title,invite_code) VALUES ('g','u','group','早期小组','sample');
      INSERT INTO team_jobs(id,publisher_id,terms,status,group_id,leader_id,created_at,updated_at)
        VALUES ('j','u','{"budgetFen":101}','accepted','g','a','old','old');
      INSERT INTO team_deliveries VALUES
        ('j',1,'first','{"members":[{"userId":"a","shareFen":101}]}'),
        ('j',2,'last','{"members":[{"userId":"a","shareFen":0},{"userId":"b","shareFen":101}]}');
      INSERT INTO team_reviews VALUES
        ('j',1,'u','{"decision":"changes_requested"}'),
        ('j',2,'u','{"decision":"accepted"}');`)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := migrate(ctx, db); err != nil {
			t.Fatal(err)
		}
		assertRows(t, db, "SELECT count(*) FROM team_payouts", 1)
		assertRows(t, db, "SELECT count(*) FROM team_payouts WHERE version=2 AND user_id='b' AND amount_fen=101", 1)
		assertRows(t, db, "SELECT count(*) FROM team_payout_progress WHERE status='pending'", 1)
		assertRows(t, db, "SELECT count(*) FROM team_payments", 0)
		assertRows(t, db, "SELECT count(*) FROM team_receipts", 0)
	}
}
