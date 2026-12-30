package content

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// The fixture includes both an original single-body lesson and one with
// platform-specific blocks, frozen independently of the current seed.
func TestWordingMigration(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db := testHierarchyDB(t, "catalog.db")
	must(migrate(ctx, db, "content_server_migrations", []migration{
		{version: 1, script: serverMigration}, {version: 2, apply: migrateHierarchy},
		{version: 3, apply: migrateBaseline}, {version: 4, apply: migrateQuests},
	}))
	raw, err := os.ReadFile("testdata/wording_before.json")
	must(err)
	old := &Store{db: db}
	must(old.Import(ctx, raw))
	first, err := old.Publish(ctx)
	must(err)
	data := overlay(first, Batch{})
	const quizID = "workspace-folders"
	const workID = "file-workspace"

	quiz := data["tasks"][quizID]
	quiz.Order, quiz.XP = 41, 22
	must(old.SaveDraft(ctx, "tasks", quiz))
	work := data["tasks"][workID]
	work.Title = "老师为本班改写的标题"
	must(old.SaveDraft(ctx, "tasks", work))
	custom := data["courses"]["computer-course"]
	custom.Markdown = "老师已发布的补充资料"
	custom.Order = 0
	must(old.SaveDraft(ctx, "courses", custom))
	must(old.RemoveDraft(ctx, "courses", "file-workspace-verify"))
	_, err = old.Publish(ctx)
	must(err)
	draft := data["courses"]["file-workspace-lesson"]
	draft.Title = "老师还在备课"
	draft.Markdown = "这段话只在备课时可见"
	must(old.SaveDraft(ctx, "courses", draft))
	before, err := old.Sync(ctx, 0)
	must(err)
	frozen := map[string]Record{}
	for _, id := range []string{quizID, workID} {
		snap, err := old.Snapshot(ctx, id, 0)
		must(err)
		frozen[id] = snap
	}
	cache, err := NewCache(ctx, testHierarchyDB(t, "learner.db"))
	must(err)
	must(cache.Apply(ctx, before.Public()))

	store, err := NewStore(ctx, db)
	must(err)
	delta, err := store.Sync(ctx, before.ToVersion)
	must(err)
	if delta.ToVersion != before.ToVersion+1 || len(delta.DeletedIDs) != 0 {
		t.Fatalf("expected a single catalog release: %+v", delta)
	}
	must(cache.Apply(ctx, delta.Public()))
	full, err := store.Sync(ctx, 0)
	must(err)
	cached, err := cache.List(ctx)
	must(err)
	if !sameJSON(cached, full.Public()) {
		t.Fatal("incremental public sync disagrees with a fresh snapshot")
	}
	seed, err := readLegacySeed()
	must(err)
	stock, live := overlay(seed, Batch{}), overlay(full, Batch{})
	if !sameJSON(live["stages"]["computer"], stock["stages"]["computer"]) {
		t.Fatal("stale stage description")
	}
	for _, id := range []string{"workspace-folders-lesson", "file-workspace-lesson"} {
		if !sameJSON(live["courses"][id], stock["courses"][id]) {
			t.Errorf("stale built-in lesson %s", id)
		}
	}
	drafts, err := store.Drafts(ctx)
	must(err)
	if !sameJSON(drafts.Upserts["courses"], []Record{draft}) || !sameJSON(live["courses"][custom.ID], custom) || live["courses"]["file-workspace-verify"].ID != "" {
		t.Fatal("draft, published teacher edit, or removal was changed")
	}
	for id, prior := range frozen {
		historical, err := store.Snapshot(ctx, id, prior.TaskVersion)
		must(err)
		if !sameJSON(historical, prior) {
			t.Errorf("rewrote frozen work %s", id)
		}
		current, err := store.Snapshot(ctx, id, 0)
		must(err)
		want := live["tasks"][id]
		want.Tutorials = live.tutorials()[id]
		if !sameJSON(current, want) || current.TaskVersion != prior.TaskVersion || current.RuleVersion != prior.RuleVersion || current.RubricVersion != prior.RubricVersion {
			t.Errorf("stale current snapshot or interrupted learning progress for %s", id)
		}
	}
	if !sameJSON(frozen[workID].draft(), live["tasks"][workID].draft()) {
		t.Error("overwrote a teacher's work")
	}
	current := live["tasks"][quizID]
	if current.Order != quiz.Order || current.XP != quiz.XP || !sameJSON(current.Quiz, stock["tasks"][quizID].Quiz) {
		t.Error("wrong quiz wording, position or reward")
	}
	for i, q := range current.Quiz {
		if !slices.Equal(q.Answers, quiz.Quiz[i].Answers) {
			t.Error("changed a grading key")
		}
	}
	if err := cached.validateFor(true); err != nil {
		t.Fatal(err)
	}

	again, err := NewStore(ctx, db)
	must(err)
	all, err := again.Sync(ctx, 0)
	must(err)
	if !sameJSON(all, full) {
		t.Fatal("reopening produced another release")
	}
	_, err = again.Publish(ctx)
	must(err)
	edited, err := again.Snapshot(ctx, workID, 0)
	must(err)
	if edited.TaskVersion != frozen[workID].TaskVersion+1 || len(edited.Tutorials) != 2 || edited.Tutorials[1].Markdown != draft.Markdown {
		t.Fatal("ordinary teacher publication lost versioning or course order")
	}
}

// A server which already applied migration 5 needs migration 6 even though
// both migrate only text. A teacher edit protects that individual record.
func TestStepsAfterWording(t *testing.T) {
	ctx := t.Context()
	raw, err := os.ReadFile("testdata/wording_zip.json")
	requireQuestOK(t, err)
	seed, err := readLegacySeed()
	requireQuestOK(t, err)
	stock := overlay(seed, Batch{})
	for _, name := range []string{"stock", "teacher"} {
		t.Run(name, func(t *testing.T) {
			db := testHierarchyDB(t, "steps.db")
			requireQuestOK(t, migrate(ctx, db, "content_server_migrations", []migration{
				{version: 1, script: serverMigration}, {version: 2, apply: migrateHierarchy},
				{version: 3, apply: migrateBaseline}, {version: 4, apply: migrateQuests}, {version: 5, apply: migrateWording},
			}))
			old := &Store{db: db}
			requireQuestOK(t, old.Import(ctx, raw))
			drafts, err := old.Drafts(ctx)
			requireQuestOK(t, err)
			quiz, lesson := drafts.Upserts["tasks"][0], drafts.Upserts["courses"][0]
			quiz.XP, quiz.Order = 15, 42
			if name == "teacher" {
				quiz.Quiz[0].Hint = "请看本班示范图"
				lesson.Markdown = "本班使用另一份练习材料。"
				stage := drafts.Upserts["stages"][0]
				stage.Summary = "本班练习"
				requireQuestOK(t, old.SaveDraft(ctx, "stages", stage))
			}
			requireQuestOK(t, old.SaveDraft(ctx, "tasks", quiz))
			requireQuestOK(t, old.SaveDraft(ctx, "courses", lesson))
			before, err := old.Publish(ctx)
			requireQuestOK(t, err)
			frozen, err := old.Snapshot(ctx, quiz.ID, 0)
			requireQuestOK(t, err)
			store, err := NewStore(ctx, db)
			requireQuestOK(t, err)
			delta, err := store.Sync(ctx, before.ToVersion)
			requireQuestOK(t, err)
			after, err := store.Snapshot(ctx, quiz.ID, 0)
			requireQuestOK(t, err)
			historical, err := store.Snapshot(ctx, quiz.ID, frozen.TaskVersion)
			requireQuestOK(t, err)
			if !sameJSON(historical, frozen) {
				t.Fatal("changed historical snapshot")
			}
			if name == "teacher" {
				if delta.ToVersion != before.ToVersion || !sameJSON(frozen, after) {
					t.Fatal("teacher content changed or empty version published")
				}
				return
			}
			want := stock["tasks"][quiz.ID]
			want.XP, want.Order = quiz.XP, quiz.Order
			want.TaskVersion, want.RuleVersion, want.RubricVersion = frozen.TaskVersion, frozen.RuleVersion, frozen.RubricVersion
			want.Tutorials = stock.tutorials()[quiz.ID]
			if !sameJSON(after, want) || delta.ToVersion != before.ToVersion+1 ||
				!sameJSON(delta.Upserts["courses"], []Record{stock["courses"][lesson.ID]}) {
				t.Fatal("new ZIP lesson, quiz, rewards, or work versions did not survive upgrade")
			}
		})
	}
}

func TestWordingDoesNotReplaceGradingSettings(t *testing.T) {
	old := Record{ID: "p", Title: "旧标题", Order: 41, XP: 77, TutorialXP: 5, TaskVersion: 8, RuleVersion: 4, RubricVersion: 2,
		Directory: "app", Evaluation: "rating", AIPolicy: "encouraged", Rule: json.RawMessage(`{"cases":[]}`),
		Rubric: []Dimension{{ID: "go"}}, Milestones: []Milestone{{Title: "初稿", TaskIDs: []string{"a"}}}}
	fresh := Record{ID: "p", Title: "新标题", Contract: "新约定", Markdown: "说明", Milestones: []Milestone{{Title: "第一步", Description: "起草接口", TaskIDs: []string{"a"}}}}
	out := withWording("projects", old, fresh)
	want := old
	want.Title, want.Contract, want.Markdown, want.Milestones = fresh.Title, fresh.Contract, fresh.Markdown, fresh.Milestones
	if !sameJSON(out, want) || old.Milestones[0].Title != "初稿" {
		t.Error("unexpected project configuration change")
	}
	fresh.Milestones[0].TaskIDs = []string{"b"}
	if !sameJSON(withWording("projects", old, fresh), old) {
		t.Error("retitled a different milestone")
	}
}

func TestWordingRefreshesOnlyUnsynchronizedPreviews(t *testing.T) {
	ctx := t.Context()
	for _, preview := range []bool{false, true} {
		db := testHierarchyDB(t, "cache.db")
		requireQuestOK(t, migrate(ctx, db, "content_cache_migrations", []migration{
			{version: 1, script: cacheMigration}, {version: 2, script: resetPreview},
			{version: 3, script: resetPreview}, {version: 4, script: resetPreview},
			{version: 5, script: resetPreview},
		}))
		old := &Cache{db: db}
		requireQuestOK(t, old.Seed(ctx))
		if !preview {
			_, err := db.Exec("UPDATE content_cache_state SET version=8,has_preview=0")
			requireQuestOK(t, err)
		}
		_, err := db.Exec("UPDATE content_cache_records SET payload=json_set(payload,'$.title','已缓存') WHERE kind='courses' AND id='computer-course'")
		requireQuestOK(t, err)
		cache, err := NewCache(ctx, db)
		requireQuestOK(t, err)
		requireQuestOK(t, cache.Seed(ctx))
		got, err := cache.List(ctx)
		requireQuestOK(t, err)
		title := overlay(got, Batch{})["courses"]["computer-course"].Title
		if preview && (title == "已缓存" || title == "" || got.ToVersion != 0) || !preview && (title != "已缓存" || got.ToVersion != 8) {
			t.Errorf("unexpected title %q at v%d (preview %v)", title, got.ToVersion, preview)
		}
	}
}
