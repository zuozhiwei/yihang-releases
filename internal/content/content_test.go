package content_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"allstack/internal/acceptance"
	"allstack/internal/content"
	"allstack/internal/database"
)

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "课程 中文.db")
	db, err := database.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func seededServer(t *testing.T) (*content.Store, *sql.DB) {
	t.Helper()
	db := openDatabase(t)
	store, err := content.NewStore(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Seed(t.Context()); err != nil {
		t.Fatal(err)
	}
	return store, db
}

func task(t *testing.T, records []content.Record, id string) content.Record {
	t.Helper()
	for _, record := range records {
		if record.ID == id {
			return record
		}
	}
	t.Fatalf("record %s missing from %d records", id, len(records))
	return content.Record{}
}

func sync(t *testing.T, store *content.Store, version int64) content.Batch {
	t.Helper()
	batch, err := store.Sync(t.Context(), version)
	if err != nil {
		t.Fatal(err)
	}
	return batch
}

func TestPublishAndSyncAcrossVersions(t *testing.T) {
	ctx := t.Context()
	store, _ := seededServer(t)
	first := sync(t, store, 0)
	if first.SchemaVersion != content.SchemaVersion || first.ToVersion != 1 || len(first.Upserts["stages"]) != 8 || len(first.Upserts["tasks"]) < 10 {
		t.Fatalf("unexpected initial release: v%d, %d stages, %d tasks", first.ToVersion, len(first.Upserts["stages"]), len(first.Upserts["tasks"]))
	}
	empty := sync(t, store, first.ToVersion)
	if empty.FromVersion != empty.ToVersion || len(empty.Upserts) != 0 || len(empty.DeletedIDs) != 0 {
		t.Fatalf("expected empty current release: %+v", empty)
	}
	oldTask := task(t, first.Upserts["tasks"], "html-profile")
	updated := oldTask
	updated.Markdown = "# 新教程"
	if err := store.SaveDraft(ctx, "tasks", updated); err != nil {
		t.Fatal(err)
	}
	drafts, err := store.Drafts(ctx)
	if err != nil || task(t, drafts.Upserts["tasks"], updated.ID).Markdown != updated.Markdown {
		t.Fatalf("draft missing: %v", err)
	}
	before := sync(t, store, 0)
	if task(t, before.Upserts["tasks"], oldTask.ID).Markdown != oldTask.Markdown {
		t.Fatal("draft incorrectly visible in public content")
	}
	second, err := store.Publish(ctx)
	if err != nil || second.ToVersion != 2 {
		t.Fatalf("second release: %v, version %d", err, second.ToVersion)
	}
	version2 := task(t, second.Upserts["tasks"], updated.ID)
	if version2.TaskVersion != 2 || version2.RuleVersion != oldTask.RuleVersion || version2.RubricVersion != oldTask.RubricVersion {
		t.Fatalf("markdown edit changed rule versions: %+v", version2)
	}
	updated.Rule = json.RawMessage(`{"cases":[{"caseId":"html","type":"file","path":"index.html","contains":"headline"}]}`)
	if err := store.SaveDraft(ctx, "tasks", updated); err != nil {
		t.Fatal(err)
	}
	added := updated
	added.ID, added.Directory, added.Title = "html-headline", "html-headline", "检查标题"
	if err := store.SaveDraft(ctx, "tasks", added); err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveDraft(ctx, "tasks", "archive-exercise"); err != nil {
		t.Fatal(err)
	}
	for _, course := range first.Upserts["courses"] {
		if course.TaskID == "archive-exercise" {
			if err := store.RemoveDraft(ctx, "courses", course.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	third, err := store.Publish(ctx)
	if err != nil || third.ToVersion != 3 {
		t.Fatalf("third release: %v, version %d", err, third.ToVersion)
	}
	delta := sync(t, store, 1)
	if delta.FromVersion != 1 || delta.ToVersion != 3 || len(delta.Upserts["tasks"]) != 2 ||
		len(delta.DeletedIDs["tasks"]) != 1 || delta.DeletedIDs["tasks"][0] != "archive-exercise" {
		t.Fatalf("unexpected cross-version delta: %+v", delta)
	}
	latest := task(t, delta.Upserts["tasks"], updated.ID)
	if latest.TaskVersion != 3 || latest.RuleVersion != 2 || latest.Markdown != updated.Markdown {
		t.Fatalf("expected latest full record: %+v", latest)
	}
	old, err := store.Snapshot(ctx, oldTask.ID, oldTask.TaskVersion)
	if err != nil || old.Markdown != oldTask.Markdown || string(old.Rule) != string(oldTask.Rule) {
		t.Fatalf("historical requirements changed: %v", err)
	}
	if _, err := store.Snapshot(ctx, "archive-exercise", 0); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("removed task still active: %v", err)
	}
	if _, err := store.Snapshot(ctx, "archive-exercise", 1); err != nil {
		t.Fatalf("removed task history is missing: %v", err)
	}
	full := sync(t, store, 0)
	if len(full.DeletedIDs) != 0 {
		t.Fatalf("full snapshot returned tombstones: %+v", full.DeletedIDs)
	}
	if err := store.SaveDraft(ctx, "tasks", latest); err != nil {
		t.Fatal(err)
	}
	unchanged, err := store.Publish(ctx)
	if err != nil || unchanged.FromVersion != 3 || unchanged.ToVersion != 3 {
		t.Fatalf("unchanged release consumed a version: %v, %d", err, unchanged.ToVersion)
	}
}

func TestVideoDraftRequiresBilibiliPageLink(t *testing.T) {
	store, _ := seededServer(t)
	course := task(t, sync(t, store, 0).Upserts["courses"], "file-workspace-lesson")
	for _, url := range []string{
		`<iframe src="//player.bilibili.com/player.html?aid=123"></iframe>`,
		"javascript:void(0)",
		"http://www.bilibili.com/video/av123",
		"https://www.bilibili.com.example.org/video/av123",
		"https://user@www.bilibili.com/video/av123",
	} {
		course.Videos = []content.Link{{Title: "操作演示", URL: url}}
		if err := store.SaveDraft(t.Context(), "courses", course); !errors.Is(err, content.ErrBadRecord) {
			t.Errorf("unexpected validation result for %q: %v", url, err)
		}
	}
}

func TestVideoOnlyTutorialsSurvivePublishAndStudentSync(t *testing.T) {
	ctx := t.Context()
	store, _ := seededServer(t)
	cache, err := content.NewCache(ctx, openDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	first := sync(t, store, 0)
	if err := cache.Apply(ctx, first.Public()); err != nil {
		t.Fatal(err)
	}
	intro := []content.Link{{Title: "关卡导读", URL: "https://www.bilibili.com/video/BV1xx411c7mD"}}
	lesson := []content.Link{{Title: "操作演示", URL: "https://www.bilibili.com/video/BV1xx411c7mD?p=2&cid=123456"}}
	ids := []string{"file-workspace", "workspace-folders"} // Practical task and micro-quiz.
	for _, id := range ids {
		work := task(t, first.Upserts["tasks"], id)
		work.Markdown, work.Videos = "", intro
		if err := store.SaveDraft(ctx, "tasks", work); err != nil {
			t.Fatal(err)
		}
		course := task(t, first.Upserts["courses"], id+"-lesson")
		course.Markdown, course.Videos = "", lesson
		if err := store.SaveDraft(ctx, "courses", course); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Publish(ctx); err != nil {
		t.Fatal(err)
	}
	if err := cache.Apply(ctx, sync(t, store, first.ToVersion).Public()); err != nil {
		t.Fatal(err)
	}
	cached, err := cache.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		work := task(t, cached.Upserts["tasks"], id)
		course := task(t, cached.Upserts["courses"], id+"-lesson")
		if work.Markdown != "" || course.Markdown != "" || !slices.Equal(work.Videos, intro) || !slices.Equal(course.Videos, lesson) {
			t.Fatalf("%s student cache lost video-only materials", id)
		}
		frozen, err := store.Snapshot(ctx, id, work.TaskVersion)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(frozen.Tutorials, func(c content.TutorialSnapshot) bool { return c.ID == course.ID })
		if i < 0 || !slices.Equal(frozen.Videos, intro) || !slices.Equal(frozen.Tutorials[i].Videos, lesson) {
			t.Fatalf("%s version %d lost video-only materials", id, work.TaskVersion)
		}
	}
}

func TestCacheTransactionAndReplacementPreservePersonalData(t *testing.T) {
	ctx := t.Context()
	store, _ := seededServer(t)
	db := openDatabase(t)
	cache, err := content.NewCache(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	preview, err := cache.List(ctx)
	if err != nil || preview.ToVersion != 0 || len(preview.Upserts["tasks"]) < 10 {
		t.Fatalf("offline preview invalid: %v", err)
	}
	first := sync(t, store, 0)
	if err := cache.Apply(ctx, first); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE personal_notes(note TEXT);
		INSERT INTO personal_notes(note) VALUES ('个人笔记');
		CREATE TRIGGER force_apply_failure BEFORE UPDATE OF version ON content_cache_state WHEN NEW.version=2
		BEGIN SELECT RAISE(ABORT, 'cancel during sync'); END`); err != nil {
		t.Fatal(err)
	}
	original := task(t, first.Upserts["tasks"], "html-profile")
	changed := original
	changed.Markdown = "# 第二版教程"
	if err := store.SaveDraft(ctx, "tasks", changed); err != nil {
		t.Fatal(err)
	}
	second, err := store.Publish(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.Apply(ctx, second); err == nil {
		t.Fatal("version update failure did not abort sync")
	}
	during, err := cache.List(ctx)
	if err != nil || during.ToVersion != 1 || task(t, during.Upserts["tasks"], original.ID).Markdown != original.Markdown {
		t.Fatal("data and version rolled back independently")
	}
	if _, err := db.ExecContext(ctx, `DROP TRIGGER force_apply_failure;
		UPDATE content_cache_state SET version=500 WHERE singleton=1`); err != nil {
		t.Fatal(err)
	}
	if err := cache.Apply(ctx, second); !errors.Is(err, content.ErrVersion) {
		t.Fatalf("mismatched base version accepted: %v", err)
	}
	if err := cache.Replace(ctx, sync(t, store, 0)); err != nil {
		t.Fatal(err)
	}
	reopened, err := content.NewCache(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	after, err := reopened.List(ctx)
	if err != nil || after.ToVersion != 2 || task(t, after.Upserts["tasks"], original.ID).Markdown != changed.Markdown {
		t.Fatal("full replacement or migration reopen failed")
	}
	var note string
	if err := db.QueryRowContext(ctx, "SELECT note FROM personal_notes").Scan(&note); err != nil || note != "个人笔记" {
		t.Fatalf("public sync altered personal data: %q, %v", note, err)
	}
}

func TestConcurrentSyncHasCoherentPublicVersion(t *testing.T) {
	store, db := seededServer(t)
	db.SetMaxOpenConns(8)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	original, err := store.Snapshot(ctx, "html-profile", 0)
	if err != nil {
		t.Fatal(err)
	}
	const releases = 12
	failed := make(chan error, 1)
	go func() {
		for version := 2; version <= releases; version++ {
			updated := original
			updated.Markdown = fmt.Sprintf("# release %d", version)
			if err := store.SaveDraft(ctx, "tasks", updated); err != nil {
				failed <- err
				return
			}
			if _, err := store.Publish(ctx); err != nil {
				failed <- err
				return
			}
		}
		failed <- nil
	}()
	for {
		select {
		case err := <-failed:
			if err != nil {
				t.Fatal(err)
			}
			if current := sync(t, store, 1); current.ToVersion != releases {
				t.Fatalf("version %d did not include all releases", current.ToVersion)
			}
			return
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		default:
			batch, err := store.Sync(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			if batch.ToVersion == 1 {
				continue
			}
			record := task(t, batch.Upserts["tasks"], original.ID)
			if record.Markdown != fmt.Sprintf("# release %d", batch.ToVersion) {
				t.Fatalf("published version %d returned %s", batch.ToVersion, record.Markdown)
			}
		}
	}
}

func TestPublishingFailureKeepsReleaseDraftsAndHistoryConsistent(t *testing.T) {
	ctx := t.Context()
	store, db := seededServer(t)
	original, err := store.Snapshot(ctx, "library-rating", 0)
	if err != nil {
		t.Fatal(err)
	}
	changed := original
	changed.Contract += "\n## 新增字段"
	changed.Rubric[0].Criteria[0] = "新版评价"
	if err := store.SaveDraft(ctx, "projects", changed); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER block_publish BEFORE INSERT ON content_releases
		WHEN NEW.version=2 BEGIN SELECT RAISE(ABORT, 'abort release'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Publish(ctx); err == nil {
		t.Fatal("release unexpectedly succeeded")
	}
	if _, err := store.Snapshot(ctx, original.ID, 2); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("history was not rolled back: %v", err)
	}
	full := sync(t, store, 0)
	live := task(t, full.Upserts["projects"], original.ID)
	if full.ToVersion != 1 || strings.Contains(live.Contract, "新增字段") || live.Rubric[0].Criteria[0] == "新版评价" {
		t.Fatal("failed release affected the published project")
	}
	drafts, err := store.Drafts(ctx)
	if err != nil || len(drafts.Upserts["projects"]) != 1 {
		t.Fatalf("failed release removed pending draft: %v", err)
	}
	if _, err := db.ExecContext(ctx, "DROP TRIGGER block_publish"); err != nil {
		t.Fatal(err)
	}
	released, err := store.Publish(ctx)
	if err != nil {
		t.Fatal(err)
	}
	newProject := task(t, released.Upserts["projects"], original.ID)
	oldProject, err := store.Snapshot(ctx, original.ID, 1)
	if err != nil || oldProject.Contract != original.Contract || oldProject.Rubric[0].Criteria[0] == "新版评价" ||
		newProject.RubricVersion != 2 || newProject.RuleVersion != 1 {
		t.Fatalf("old rating standards or distinct versions broken: %v", err)
	}
}

func TestSeedRulesDistinguishPassingAndFailingFixtures(t *testing.T) {
	store, _ := seededServer(t)
	fixtures := filepath.Join("..", "..", "examples", "acceptance")
	for _, fixture := range []string{"pass", "fail"} {
		t.Run(fixture, func(t *testing.T) {
			ctx := t.Context()
			html, err := store.Snapshot(ctx, "html-profile", 0)
			if err != nil {
				t.Fatal(err)
			}
			htmlChecks := acceptance.Validate(ctx, html.Rule,
				acceptance.Input{ProjectDir: filepath.Join(fixtures, "files", fixture)}, acceptance.Config{})
			assertFixture(t, fixture, htmlChecks)

			path := filepath.Join(t.TempDir(), "练习库.db")
			db, err := database.Open(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			script, err := os.ReadFile(filepath.Join(fixtures, "database", fixture+".sql"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(ctx, string(script)); err != nil {
				t.Fatal(err)
			}
			catalog, err := store.Snapshot(ctx, "sqlite-catalog", 0)
			if err != nil {
				t.Fatal(err)
			}
			dbChecks := acceptance.Validate(ctx, catalog.Rule,
				acceptance.Input{DatabasePath: path}, acceptance.Config{})
			assertFixture(t, fixture, dbChecks)
		})
	}
}

func assertFixture(t *testing.T, fixture string, checks []acceptance.Result) {
	t.Helper()
	if len(checks) == 0 {
		t.Fatal("no checks were executed")
	}
	sawFailure := false
	for _, check := range checks {
		switch check.Status {
		case acceptance.Passed:
		case acceptance.AssertionFailed:
			sawFailure = true
		default:
			t.Fatalf("fixture did not run: %+v", check)
		}
	}
	if (fixture == "fail") != sawFailure {
		t.Fatalf("fixture %s had unexpected results: %+v", fixture, checks)
	}
}
