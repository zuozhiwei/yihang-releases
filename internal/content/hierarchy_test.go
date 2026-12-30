package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"allstack/internal/database"
)

func testHierarchyDB(t *testing.T, name string) *sql.DB {
	t.Helper()
	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func insertLegacyContent(t *testing.T, ctx context.Context, db *sql.DB) Batch {
	t.Helper()
	if err := migrate(ctx, db, "content_server_migrations", []migration{{version: 1, script: serverMigration}}); err != nil {
		t.Fatal(err)
	}
	batch := emptyBatch(0, 1)
	batch.Upserts["stages"] = []Record{{ID: "alpha", Title: "图文学习"}, {ID: "beta", Title: "其他阶段"}}
	batch.Upserts["courses"] = []Record{
		{ID: "shared", StageID: "alpha", Title: "共享导读", Order: 2, Markdown: "# 公开共享导读"},
		{ID: "orphan", StageID: "beta", Title: "待补实验", Order: 1, Markdown: "# 无现存关卡的公开课程"},
	}
	batch.Upserts["tasks"] = []Record{
		{ID: "one", StageID: "alpha", CourseID: "shared", Title: "第一关", Order: 1, Kind: "manual", Evaluation: "manual",
			AIPolicy: "restricted", Markdown: "# 第一关旧版正文", TaskVersion: 1, RuleVersion: 1, RubricVersion: 1},
		{ID: "two", StageID: "alpha", CourseID: "shared", Title: "第二关", Order: 2, Kind: "manual", Evaluation: "manual",
			AIPolicy: "restricted", Markdown: "# 第二关旧版正文", TaskVersion: 1, RuleVersion: 1, RubricVersion: 1},
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for group, records := range batch.Upserts {
		for _, record := range records {
			payload, err := json.Marshal(record)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO content_records(kind,id,payload,published_version) VALUES(?,?,?,1)`, group, record.ID, string(payload)); err != nil {
				t.Fatal(err)
			}
			if group == "tasks" {
				_, err = tx.ExecContext(ctx, `INSERT INTO content_work_history VALUES(?,1,1,1,1,?)`, record.ID, string(payload))
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	pending := batch.Upserts["tasks"][0]
	pending.Markdown = "# 第一关草稿正文"
	if err := saveDraft(ctx, tx, "tasks", pending); err != nil {
		t.Fatal(err)
	}
	pending = batch.Upserts["courses"][0]
	pending.Markdown = "# 共享导读草稿"
	if err := saveDraft(ctx, tx, "courses", pending); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE content_server_state SET version=1;
		INSERT INTO content_releases(version,changed_records) VALUES(1,6)`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return batch
}

func TestHierarchyMigratesDraftsAndOfflineCache(t *testing.T) {
	ctx := t.Context()
	server := testHierarchyDB(t, "server.db")
	legacy := insertLegacyContent(t, ctx, server)
	local := testHierarchyDB(t, "cache.db")
	cache, err := NewCache(ctx, local)
	if err != nil {
		t.Fatal(err)
	}
	tx, _, _, err := cache.beginWrite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := writeCached(ctx, tx, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE content_cache_state SET version=1;
		CREATE TABLE personal_notes(note TEXT);
		INSERT INTO personal_notes VALUES ('个人数据');`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	offline, err := cache.List(ctx)
	if err != nil || offline.ToVersion != 1 || len(offline.Upserts["courses"]) != 5 {
		t.Fatalf("legacy offline view was incomplete: v%d, %v", offline.ToVersion, err)
	}
	if err := validateGraph(offline, Batch{}); err != nil {
		t.Fatal(err)
	}

	store, err := NewStore(ctx, server)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := store.Sync(ctx, 1)
	if err != nil || batch.SchemaVersion != SchemaVersion || batch.ToVersion != 2 {
		t.Fatalf("legacy release not converted once: v%d, %v", batch.ToVersion, err)
	}
	if err := cache.Apply(ctx, batch); err != nil {
		t.Fatal(err)
	}
	online, err := cache.List(ctx)
	if err != nil || online.ToVersion != 2 || len(online.Upserts["courses"]) != 5 {
		t.Fatalf("incremental upgrade left incorrect courses: v%d, %v", online.ToVersion, err)
	}
	previous, err := store.Snapshot(ctx, "one", 1)
	if err != nil || previous.CourseID != "shared" || previous.Markdown != "# 第一关旧版正文" || len(previous.Tutorials) != 0 {
		t.Fatalf("legacy snapshot changed: %+v, %v", previous, err)
	}
	current, err := store.Snapshot(ctx, "one", 0)
	if err != nil || current.TaskVersion != 2 || current.RuleVersion != 1 || current.RubricVersion != 1 ||
		current.CourseID != "" || current.Markdown != "" || len(current.Tutorials) != 2 ||
		current.Tutorials[0].Markdown != "# 第一关旧版正文" || current.Tutorials[1].Markdown != "# 公开共享导读" {
		t.Fatalf("live snapshot misses ordered migrated content: %+v, %v", current, err)
	}
	second, err := store.Snapshot(ctx, "two", 0)
	if err != nil || len(second.Tutorials) != 2 || second.Tutorials[1].Markdown != "# 公开共享导读" {
		t.Fatalf("shared course was lost from second task: %+v, %v", second, err)
	}
	group, err := GroupOf(ctx, server, "one")
	if err != nil || group != "tasks" {
		t.Fatalf("task classification failed: %s, %v", group, err)
	}
	drafts, err := store.Drafts(ctx)
	if err != nil || len(drafts.Upserts["courses"]) != 3 || len(drafts.Upserts["tasks"]) != 0 {
		t.Fatalf("legacy draft materials lost or leaked: %+v, %v", drafts, err)
	}
	published, err := store.Publish(ctx)
	if err != nil || published.ToVersion != 3 {
		t.Fatalf("converted drafts could not publish: %+v, %v", published, err)
	}
	current, err = store.Snapshot(ctx, "one", 0)
	if err != nil || current.TaskVersion != 3 || current.RuleVersion != 1 || current.Tutorials[0].Markdown != "# 第一关草稿正文" ||
		current.Tutorials[1].Markdown != "# 共享导读草稿" {
		t.Fatalf("course-only publication failed to freeze new tutorial version: %+v, %v", current, err)
	}
	frozen, err := store.Snapshot(ctx, "one", 2)
	if err != nil || frozen.Tutorials[0].Markdown != "# 第一关旧版正文" || frozen.Tutorials[1].Markdown != "# 公开共享导读" {
		t.Fatalf("course revision changed historical tutorials: %+v, %v", frozen, err)
	}
	var personal string
	if err := local.QueryRowContext(ctx, "SELECT note FROM personal_notes").Scan(&personal); err != nil || personal != "个人数据" {
		t.Fatalf("cache migration altered personal data: %q, %v", personal, err)
	}
	reopened, err := NewStore(ctx, server)
	if err != nil {
		t.Fatal(err)
	}
	noChanges, err := reopened.Sync(ctx, 3)
	if err != nil || noChanges.ToVersion != 3 || len(noChanges.Upserts) != 0 {
		t.Fatalf("reopening converted the hierarchy again: v%d, %v", noChanges.ToVersion, err)
	}
}

func TestHierarchyMigrationRollsBackOnReleaseFailure(t *testing.T) {
	ctx := t.Context()
	db := testHierarchyDB(t, "server.db")
	insertLegacyContent(t, ctx, db)
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER reject_hierarchy_release BEFORE INSERT ON content_releases
		WHEN NEW.version=2 BEGIN SELECT RAISE(ABORT, 'reject release'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(ctx, db); err == nil {
		t.Fatal("forced hierarchy migration failure was ignored")
	}
	var version, released int
	if err := db.QueryRowContext(ctx, `SELECT version,(SELECT count(*) FROM content_server_migrations)
		FROM content_server_state`).Scan(&version, &released); err != nil || version != 1 || released != 1 {
		t.Fatalf("database advanced despite failed migration: %d/%d, %v", version, released, err)
	}
	original, err := Snapshot(ctx, db, "one", 0)
	if err != nil || original.CourseID != "shared" || original.Markdown != "# 第一关旧版正文" {
		t.Fatalf("failed migration did not retain original course state: %+v, %v", original, err)
	}
	if _, err := Snapshot(ctx, db, "one", 2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("failed migration retained partial task history: %v", err)
	}
}

func TestCourseMustReferenceTaskInMatchingStage(t *testing.T) {
	ctx := t.Context()
	store, err := NewStore(ctx, testHierarchyDB(t, "server.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	missing := Record{ID: "new-course", StageID: "computer", Title: "无所属关卡"}
	if err := store.SaveDraft(ctx, "courses", missing); !errors.Is(err, ErrBadRecord) {
		t.Fatalf("course without a parent was accepted: %v", err)
	}
	missing.TaskID = "html-profile"
	if err := store.SaveDraft(ctx, "courses", missing); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Publish(ctx); !errors.Is(err, ErrBadRecord) {
		t.Fatalf("course with a mismatched stage was published: %v", err)
	}
	missing.StageID = "web"
	if err := store.SaveDraft(ctx, "courses", missing); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Publish(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveDraft(ctx, "tasks", "html-profile"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Publish(ctx); !errors.Is(err, ErrBadRecord) {
		t.Fatalf("publication created an orphan child course: %v", err)
	}
}
