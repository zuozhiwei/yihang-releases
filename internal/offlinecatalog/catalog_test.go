package offlinecatalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"allstack/internal/content"
	"allstack/internal/database"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func sameBatch(t *testing.T, got, want content.Batch) {
	t.Helper()
	a, err := json.Marshal(got)
	check(t, err)
	b, err := json.Marshal(want)
	check(t, err)
	if !bytes.Equal(a, b) {
		t.Fatalf("snapshot mismatch, got v%d, want v%d", got.ToVersion, want.ToVersion)
	}
}

func TestExportOnlyPublishedCatalog(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	source := filepath.Join(dir, "教师 #1.db")
	db, err := database.Open(ctx, source)
	check(t, err)
	defer db.Close()
	store, err := content.NewStore(ctx, db)
	check(t, err)
	check(t, store.Seed(ctx))
	_, err = db.ExecContext(ctx, `
		CREATE TABLE users(token TEXT);
		INSERT INTO users VALUES('PRIVATE_USER_TOKEN');
		CREATE TABLE submissions(notes TEXT);
		INSERT INTO submissions VALUES('PRIVATE_SUBMISSION');`)
	check(t, err)

	task, err := store.Snapshot(ctx, "first-note", 0)
	check(t, err)
	task.Title = "PRIVATE_OLD_REVISION"
	check(t, store.SaveDraft(ctx, "tasks", task))
	_, err = store.Publish(ctx)
	check(t, err)
	task.Title = "本学期的第一篇笔记"
	task.Quiz[0].Hint = "只提示当前题目"
	check(t, store.SaveDraft(ctx, "tasks", task))
	_, err = store.Publish(ctx)
	check(t, err)
	task.Title = "PRIVATE_FUTURE_DRAFT"
	check(t, store.SaveDraft(ctx, "tasks", task))

	want, err := store.Sync(ctx, 0)
	check(t, err)
	if want.ToVersion != 3 {
		t.Fatal("fixture requires a catalog newer than the preview")
	}
	// While the server remains open in WAL mode, the latest publication
	// must be included without migrating or changing the original database.
	out := filepath.Join(dir, "试用版 #1.db")
	_, err = Export(ctx, source, out)
	check(t, err)
	original, err := store.Sync(ctx, 0)
	check(t, err)
	sameBatch(t, original, want)
	drafts, err := store.Drafts(ctx)
	check(t, err)
	if len(drafts.Upserts["tasks"]) != 1 || drafts.Upserts["tasks"][0].Title != task.Title {
		t.Fatal("the export modified a draft")
	}
	contents, err := os.ReadFile(out)
	check(t, err)
	if bytes.Contains(contents, []byte("PRIVATE_")) {
		t.Fatal("unpublished or personal information in bundle")
	}
	standalone := filepath.Join(t.TempDir(), "catalog.db")
	check(t, os.WriteFile(standalone, contents, 0444))
	got, err := Read(ctx, standalone)
	check(t, err)
	sameBatch(t, got, want)
	readonly, err := open(standalone, "mode=ro&immutable=1")
	check(t, err)
	defer readonly.Close()
	public, err := content.CachedSnapshot(ctx, readonly)
	check(t, err)
	sameBatch(t, public, want.Public())
	var extra int
	check(t, readonly.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table'
		AND name NOT IN ('content_cache_state','content_cache_migrations','content_cache_records','offline_quiz')`).Scan(&extra))
	if extra != 0 {
		t.Fatal("unexpected tables in the bundled catalog")
	}
}

func TestSeedAndInvalidCatalog(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	out := filepath.Join(dir, "catalog.db")
	if _, err := Export(ctx, filepath.Join(dir, "missing-server.db"), out); err == nil {
		t.Fatal("invalid explicit source fell back to the seed")
	}
	want, err := Export(ctx, "", out)
	check(t, err)
	if want.ToVersion != 1 {
		t.Fatal("expected seed release 1")
	}
	if _, err := Export(ctx, "", out); !errors.Is(err, os.ErrExist) {
		t.Fatal("export did not protect an existing destination", err)
	}
	got, err := Read(ctx, out)
	check(t, err)
	sameBatch(t, got, want)
	original, err := os.ReadFile(out)
	check(t, err)
	for _, query := range []string{
		"UPDATE offline_quiz SET task_version=task_version+1 WHERE task_id='first-note'",
		"UPDATE offline_quiz SET quiz='[]' WHERE task_id='first-note'",
		"UPDATE offline_quiz SET quiz=json_remove(quiz, '$[0].answers') WHERE task_id='first-note'",
		"PRAGMA user_version=0",
	} {
		check(t, os.WriteFile(out, original, 0644))
		db, err := open(out, "mode=rw")
		check(t, err)
		_, err = db.ExecContext(ctx, query)
		check(t, err)
		check(t, db.Close())
		if _, err := Read(ctx, out); err == nil {
			t.Fatalf("invalid snapshot accepted after %q", query)
		}
	}
}
