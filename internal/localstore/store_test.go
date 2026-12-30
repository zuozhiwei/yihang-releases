package localstore

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"allstack/internal/database"
)

func TestUpgradeAndRecoverGuestDraft(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "personal.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, initialMigration); err != nil {
		t.Fatal(err)
	}
	const key = "task/file-workspace"
	existing := json.RawMessage(`{"seen":true,"pending":true,"outgoing":{"idempotencyKey":"existing"}}`)
	incoming := json.RawMessage(`{"seen":true,"pending":true,"outgoing":{"idempotencyKey":"guest"},"notes":"guest notes"}`)
	old := Store{DB: db}
	if err := old.Save(ctx, "student", key, existing); err != nil {
		t.Fatal(err)
	}
	if err := old.Save(ctx, "guest", key, incoming); err != nil {
		t.Fatal(err)
	}
	store, err := New(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Adopt(ctx, "guest", "student"); err != nil {
		t.Fatal(err)
	}
	if err := store.Adopt(ctx, "guest", "student"); err != nil {
		t.Fatal(err)
	}
	for _, profile := range []string{"guest", "other"} {
		backups, err := store.DraftBackups(ctx, profile)
		if err != nil || len(backups) > 0 {
			t.Fatalf("unexpected %s backups %v %v", profile, backups, err)
		}
	}
	for _, wanted := range []json.RawMessage{incoming, existing} {
		backups, err := store.DraftBackups(ctx, "student")
		if err != nil || len(backups) != 1 || !backups[0].Pending || backups[0].TaskID != "file-workspace" {
			t.Fatalf("invalid backups %v %v", backups, err)
		}
		if _, err := store.RestoreDraft(ctx, "other", backups[0].ID); err == nil {
			t.Fatal("restored a different learner's draft")
		}
		if id, err := store.RestoreDraft(ctx, "student", backups[0].ID); err != nil || id != "file-workspace" {
			t.Fatalf("%s %v", id, err)
		}
		saved, err := store.Read(ctx, "student", key)
		if err != nil || string(saved) != string(wanted) {
			t.Fatalf("draft mismatch: %s %v", saved, err)
		}
		if _, err := store.RestoreDraft(ctx, "student", backups[0].ID); err == nil {
			t.Fatal("stale restore request accepted")
		}
	}
}

func TestPendingGuestDraftTakesPriorityOverVisitedTask(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "personal.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s, err := New(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	const key = "task/example"
	draft := json.RawMessage(`{"seen":true,"pending":true,"notes":"unsent","outgoing":{"idempotencyKey":"retain-this"}}`)
	if err := s.Save(ctx, "student", key, json.RawMessage(`{"seen":true}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(ctx, "guest", key, draft); err != nil {
		t.Fatal(err)
	}
	if err := s.Adopt(ctx, "guest", "student"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Read(ctx, "student", key); err != nil || string(got) != string(draft) {
		t.Fatalf("guest idempotency key not preserved: %s %v", got, err)
	}
	if backups, err := s.DraftBackups(ctx, "student"); err != nil || len(backups) > 0 {
		t.Fatalf("visited-only backup created: %v %v", backups, err)
	}
}

func TestMergeReadingAndPreserveConcurrentChanges(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "personal.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s, err := New(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	const key = "reading/file-workspace"
	if err := s.Save(ctx, "guest", key, json.RawMessage(`{"taskVersion":1,"courseId":"two","read":["one"],"dirty":true}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(ctx, "student", key, json.RawMessage(`{"taskVersion":1,"courseId":"one","read":["two"]}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Adopt(ctx, "guest", "student"); err != nil {
		t.Fatal(err)
	}
	value, err := s.Read(ctx, "student", key)
	var state struct {
		Read     []string
		CourseID string
		Dirty    bool
	}
	if err != nil || json.Unmarshal(value, &state) != nil || !state.Dirty || len(state.Read) != 2 || state.CourseID != "two" {
		t.Fatalf("offline reading lost: %s %v", value, err)
	}
	first := Progress{TaskID: "task", TaskVersion: 1, Completed: true}
	second := Progress{TaskID: "task", TaskVersion: 2, Completed: true}
	if err := s.RememberProgress(ctx, "student", first); err != nil {
		t.Fatal(err)
	}
	if err := s.RememberProgress(ctx, "student", second); err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveProgress(ctx, "student", first); err != nil {
		t.Fatal(err)
	}
	if pending, err := s.PendingProgress(ctx, "student"); err != nil || len(pending) != 1 || pending[0] != second {
		t.Fatalf("concurrent progress lost %+v %v", pending, err)
	}
}
