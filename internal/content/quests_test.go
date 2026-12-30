package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

func requireQuestOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Test migration 4 in isolation. A full upgrade also adds the later stages.
func upgradeQuestsOnly(ctx context.Context, db *sql.DB) (*Store, error) {
	err := migrate(ctx, db, "content_server_migrations", []migration{{version: 4, apply: migrateQuests}})
	return &Store{db: db}, err
}

// Recreate a published v3 catalog with the original 2 + 3 challenges. Keep
// the other stages, projects and real tutorial snapshots in the fixture.
func beforeQuests(t *testing.T) *Store {
	t.Helper()
	ctx := t.Context()
	db := testHierarchyDB(t, "server.db")
	requireQuestOK(t, migrate(ctx, db, "content_server_migrations", []migration{
		{version: 1, script: serverMigration}, {version: 2, apply: migrateHierarchy}, {version: 3, apply: migrateBaseline},
	}))
	batch, err := readLegacySeed()
	requireQuestOK(t, err)
	old := overlay(batch, Batch{})
	for id, r := range old["tasks"] {
		if r.Kind == "micro" {
			delete(old["tasks"], id)
		}
	}
	for id, r := range old["courses"] {
		if _, ok := old["tasks"][r.TaskID]; !ok {
			delete(old["courses"], id)
		}
	}
	for id, order := range map[string]int{"file-workspace": 1, "archive-exercise": 2, "html-profile": 1, "css-layout": 2, "js-form": 3} {
		task := old["tasks"][id]
		task.Order = order
		old["tasks"][id] = task
	}
	store := &Store{db: db}
	data, err := json.Marshal(old.batch(0, 0).Upserts)
	requireQuestOK(t, err)
	requireQuestOK(t, store.Import(ctx, data))
	_, err = store.Publish(ctx)
	requireQuestOK(t, err)
	return store
}

func TestQuestsUpgradeInOneRelease(t *testing.T) {
	ctx := t.Context()
	store := beforeQuests(t)
	initial, err := store.Sync(ctx, 0)
	requireQuestOK(t, err)
	old := overlay(initial, Batch{})
	// Published teacher edits and removals must survive alongside a pending edit.
	task := old["tasks"]["file-workspace"]
	task.Title = "本班文件练习"
	requireQuestOK(t, store.SaveDraft(ctx, "tasks", task))
	requireQuestOK(t, store.RemoveDraft(ctx, "courses", "file-workspace-verify"))
	_, err = store.Publish(ctx)
	requireQuestOK(t, err)
	course := old["courses"]["file-workspace-lesson"]
	course.Markdown = "未公开的修改"
	requireQuestOK(t, store.SaveDraft(ctx, "courses", course))
	before, err := store.Sync(ctx, 0)
	requireQuestOK(t, err)
	frozen, err := store.Snapshot(ctx, task.ID, 0)
	requireQuestOK(t, err)
	cache, err := NewCache(ctx, testHierarchyDB(t, "cache.db"))
	requireQuestOK(t, err)
	requireQuestOK(t, cache.Apply(ctx, before.Public()))

	upgraded, err := upgradeQuestsOnly(ctx, store.db)
	requireQuestOK(t, err)
	delta, err := upgraded.Sync(ctx, before.ToVersion)
	requireQuestOK(t, err)
	if delta.ToVersion != before.ToVersion+1 || len(delta.Upserts["tasks"]) != 18 || len(delta.Upserts["courses"]) != 13 || len(delta.Upserts) != 2 || len(delta.DeletedIDs) != 0 {
		t.Fatalf("expected one release with 13 new lessons, 13 new exercises and 5 moved tasks, got v%d with %d tasks and %d courses", delta.ToVersion, len(delta.Upserts["tasks"]), len(delta.Upserts["courses"]))
	}
	requireQuestOK(t, cache.Apply(ctx, delta.Public()))
	full, err := upgraded.Sync(ctx, 0)
	requireQuestOK(t, err)
	cached, err := cache.List(ctx)
	requireQuestOK(t, err)
	if !sameJSON(cached, full.Public()) {
		t.Fatal("incremental update differs from fresh public sync")
	}
	live := overlay(full, Batch{})
	for _, oldTask := range before.Upserts["tasks"] {
		if n, ok := map[string]int{"file-workspace": 4, "archive-exercise": 6, "html-profile": 4, "css-layout": 8, "js-form": 12}[oldTask.ID]; ok {
			oldTask.Order = n
		}
		if !sameJSON(oldTask, live["tasks"][oldTask.ID]) {
			t.Errorf("unexpected revision to %s", oldTask.ID)
		}
	}
	if live["courses"]["file-workspace-verify"].ID != "" || live["courses"][course.ID].Markdown == course.Markdown {
		t.Fatal("restored a removed course or published a private draft")
	}
	drafts, err := upgraded.Drafts(ctx)
	requireQuestOK(t, err)
	if !sameJSON(drafts.Upserts["courses"], []Record{course}) {
		t.Fatal("teacher draft changed during migration")
	}
	snapshot, err := upgraded.Snapshot(ctx, task.ID, frozen.TaskVersion)
	requireQuestOK(t, err)
	if !sameJSON(snapshot, frozen) {
		t.Fatal("order change modified a frozen snapshot")
	}
	again, err := upgradeQuestsOnly(ctx, store.db)
	requireQuestOK(t, err)
	requireQuestOK(t, again.Seed(ctx))
	check, err := again.Sync(ctx, 0)
	requireQuestOK(t, err)
	if !sameJSON(check, full) {
		t.Fatal("reopening migrated database changed the live catalog")
	}
}

func TestQuestsPreserveCustomRoutes(t *testing.T) {
	for _, scenario := range []string{"extra task", "moved task", "custom order", "pending task edit", "reserved exercise", "reserved lesson", "previously removed"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := t.Context()
			store := beforeQuests(t)
			initial, err := store.Sync(ctx, 0)
			requireQuestOK(t, err)
			anchor := overlay(initial, Batch{})["tasks"]["file-workspace"]
			custom := anchor
			custom.ID = "my-extra"
			custom.Order = 3
			switch scenario {
			case "extra task", "moved task", "custom order":
				switch scenario {
				case "moved task":
					custom = overlay(initial, Batch{})["tasks"]["java-cost"]
					custom.StageID = "computer"
					custom.Order = 3
					for _, lesson := range initial.Upserts["courses"] {
						if lesson.TaskID == custom.ID {
							lesson.StageID = custom.StageID
							requireQuestOK(t, store.SaveDraft(ctx, "courses", lesson))
						}
					}
				case "custom order":
					custom.ID = anchor.ID
				}
				requireQuestOK(t, store.SaveDraft(ctx, "tasks", custom))
				_, err = store.Publish(ctx)
				requireQuestOK(t, err)
			case "pending task edit":
				anchor.Title = "教师未发布的修改"
				requireQuestOK(t, store.SaveDraft(ctx, "tasks", anchor))
			case "reserved exercise", "previously removed":
				custom.ID = "zip-practice"
				requireQuestOK(t, store.SaveDraft(ctx, "tasks", custom))
				if scenario == "previously removed" {
					_, err = store.Publish(ctx)
					requireQuestOK(t, err)
					requireQuestOK(t, store.RemoveDraft(ctx, "tasks", custom.ID))
					_, err = store.Publish(ctx)
					requireQuestOK(t, err)
				}
			case "reserved lesson":
				requireQuestOK(t, store.SaveDraft(ctx, "courses", Record{ID: "zip-practice-lesson", TaskID: anchor.ID, StageID: anchor.StageID, Title: "教师课程"}))
			}
			drafts, err := store.Drafts(ctx)
			requireQuestOK(t, err)
			upgraded, err := upgradeQuestsOnly(ctx, store.db)
			requireQuestOK(t, err)
			changes, err := upgraded.Sync(ctx, drafts.ToVersion)
			requireQuestOK(t, err)
			if len(changes.Upserts["tasks"]) != 12 || len(changes.Upserts["courses"]) != 9 {
				t.Fatalf("only web should upgrade, got %d tasks and %d courses", len(changes.Upserts["tasks"]), len(changes.Upserts["courses"]))
			}
			for _, records := range changes.Upserts {
				for _, r := range records {
					if r.StageID != "web" {
						t.Fatalf("migration touched protected record %s", r.ID)
					}
				}
			}
			after, err := upgraded.Drafts(ctx)
			requireQuestOK(t, err)
			if !sameJSON(drafts.Upserts, after.Upserts) || !sameJSON(drafts.DeletedIDs, after.DeletedIDs) {
				t.Fatal("reserved drafts changed")
			}
		})
	}
}

func TestQuestsPublicSyncAndOfflinePreview(t *testing.T) {
	ctx := t.Context()
	store, err := NewStore(ctx, testHierarchyDB(t, "server.db"))
	requireQuestOK(t, err)
	requireQuestOK(t, store.Seed(ctx))
	original, err := store.Sync(ctx, 0)
	requireQuestOK(t, err)
	private, err := json.Marshal(original)
	requireQuestOK(t, err)
	public := original.Public()
	requireQuestOK(t, public.validateFor(true))
	if !errors.Is(public.validate(), ErrBadRecord) {
		t.Fatal("redacted quiz accepted for teacher import")
	}
	if !sameJSON(original, json.RawMessage(private)) {
		t.Fatal("public sync mutated grading copy")
	}

	exercise := overlay(public, Batch{})["tasks"]["workspace-folders"]
	if len(exercise.Quiz) == 0 || len(exercise.Quiz[0].Options) < 2 || exercise.Quiz[0].Prompt == "" {
		t.Fatal("public snapshot must preserve the choice question")
	}
	if !errors.Is(store.SaveDraft(ctx, "tasks", exercise), ErrBadRecord) {
		t.Fatal("accepted a redacted exercise as the teacher's copy")
	}
	db := testHierarchyDB(t, "preview.db")
	cache, err := NewCache(ctx, db)
	requireQuestOK(t, err)
	check := func() {
		t.Helper()
		batch, err := cache.List(ctx)
		requireQuestOK(t, err)
		if !sameJSON(batch.Upserts, public.Upserts) {
			t.Fatal("student cache and public snapshot differ")
		}
		var count, leaks int
		err = db.QueryRow(`SELECT count(*),count(*) FILTER (
    WHERE json_type(q.value,'$.answers') IS NOT NULL OR json_type(q.value,'$.hint') IS NOT NULL
       OR json_type(q.value,'$.explanation') IS NOT NULL)
    FROM content_cache_records c,json_each(c.payload,'$.quiz') q`).Scan(&count, &leaks)
		requireQuestOK(t, err)
		if count < 13 || leaks != 0 {
			t.Fatalf("cached %d questions, %d with private fields", count, leaks)
		}
	}
	requireQuestOK(t, cache.Seed(ctx))
	check()
	requireQuestOK(t, cache.Apply(ctx, public))
	check()
	// A trusted internal caller may accidentally pass the full admin snapshot.
	requireQuestOK(t, cache.Replace(ctx, original))
	check()

	// A change to only the solution is invisible in the public question text
	// but still requires a fresh task version for grading and saved attempts.
	question := overlay(original, Batch{})["tasks"]["workspace-folders"]
	previous, err := store.Snapshot(ctx, question.ID, question.TaskVersion)
	requireQuestOK(t, err)
	q := &question.Quiz[0]
	for _, option := range q.Options {
		if !q.Correct(option) {
			q.Answers = []string{option}
			break
		}
	}
	requireQuestOK(t, store.SaveDraft(ctx, "tasks", question))
	delta, err := store.Publish(ctx)
	requireQuestOK(t, err)
	requireQuestOK(t, cache.Apply(ctx, delta.Public()))
	current, err := store.Snapshot(ctx, question.ID, 0)
	requireQuestOK(t, err)
	old, err := store.Snapshot(ctx, question.ID, previous.TaskVersion)
	requireQuestOK(t, err)
	if current.TaskVersion != previous.TaskVersion+1 || !sameJSON(previous, old) || sameJSON(current.Quiz, previous.Quiz) {
		t.Fatal("answer revision did not preserve history")
	}
	snapshot, err := store.Sync(ctx, 0)
	requireQuestOK(t, err)
	public = snapshot.Public()
	check()
}

func TestQuestsUpgradeCacheOnlyReplacesPackagedPreview(t *testing.T) {
	ctx := t.Context()
	store := beforeQuests(t)
	batch, err := store.Sync(ctx, 0)
	requireQuestOK(t, err)
	for _, preview := range []bool{true, false} {
		db := testHierarchyDB(t, "cache.db")
		requireQuestOK(t, migrate(ctx, db, "content_cache_migrations", []migration{
			{version: 1, script: cacheMigration}, {version: 2, script: resetPreview},
		}))
		old := &Cache{db: db}
		requireQuestOK(t, old.Apply(ctx, batch))
		if preview {
			_, err = db.Exec("UPDATE content_cache_state SET version=0,has_preview=1")
			requireQuestOK(t, err)
		}
		cache, err := NewCache(ctx, db)
		requireQuestOK(t, err)
		requireQuestOK(t, cache.Seed(ctx))
		current, err := cache.List(ctx)
		requireQuestOK(t, err)
		if preview {
			seed, err := readSeed()
			requireQuestOK(t, err)
			if current.ToVersion != 0 || len(current.Upserts["tasks"]) != len(seed.Upserts["tasks"]) {
				t.Fatal("packaged preview was not replaced with new route")
			}
		} else if !sameJSON(current, batch) {
			t.Fatal("synchronized cache was overwritten before the next sync")
		}
	}
}

func TestQuestsQuizValidation(t *testing.T) {
	choice := MicroQuestion{Type: "choice", Prompt: "正确的文件后缀是？", Options: []string{" txt ", "jpg"}, Answers: []string{"txt"}, Hint: "看一下目标格式", Explanation: "这是纯文本"}
	fill := MicroQuestion{Type: "fill", Prompt: "文件夹名", Answers: []string{"assets", "images"}, Hint: "保存图片", Explanation: "存放素材"}
	quiz := func() Record {
		return Record{ID: "check", Title: "小练习", StageID: "computer", Kind: "micro", Evaluation: "micro", Quiz: []MicroQuestion{choice, fill}}
	}
	requireQuestOK(t, quiz().validate("tasks"))
	if !choice.HasOption("txt") || choice.Correct("TXT") || !fill.Correct(" images ") || fill.Correct("image") {
		t.Fatal("answers must match after trimming, with case preserved")
	}
	if !errors.Is(quiz().validate("projects"), ErrBadRecord) {
		t.Fatal("project accepted quiz")
	}
	cases := map[string]func(*Record){
		"not micro":           func(r *Record) { r.Kind = "file" },
		"manual":              func(r *Record) { r.Evaluation = "manual" },
		"no questions":        func(r *Record) { r.Quiz = nil },
		"too many questions":  func(r *Record) { r.Quiz = slices.Repeat(r.Quiz, 4) },
		"submission":          func(r *Record) { r.Directory = "work" },
		"rule":                func(r *Record) { r.Rule = json.RawMessage(`{"cases":[]}`) },
		"ability":             func(r *Record) { r.Skills = []string{"frontend"} },
		"reading reward":      func(r *Record) { r.TutorialXP = 5 },
		"unknown type":        func(r *Record) { r.Quiz[0].Type = "other" },
		"empty prompt":        func(r *Record) { r.Quiz[0].Prompt = " " },
		"long snippet":        func(r *Record) { r.Quiz[0].Snippet = strings.Repeat("例", 1001) },
		"duplicate options":   func(r *Record) { r.Quiz[0].Options = []string{"txt", "txt "} },
		"invalid choice":      func(r *Record) { r.Quiz[0].Answers = []string{"TXT"} },
		"multiple choices":    func(r *Record) { r.Quiz[0].Answers = []string{"txt", "jpg"} },
		"missing hint":        func(r *Record) { r.Quiz[0].Hint = " " },
		"missing explanation": func(r *Record) { r.Quiz[1].Explanation = "" },
		"fill options":        func(r *Record) { r.Quiz[1].Options = []string{"assets"} },
		"duplicate answers":   func(r *Record) { r.Quiz[1].Answers = []string{"assets", " assets"} },
		"too many answers":    func(r *Record) { r.Quiz[1].Answers = []string{"a", "b", "c", "d", "e", "f", "g"} },
		"oversize answer":     func(r *Record) { r.Quiz[1].Answers = []string{strings.Repeat("填", 201)} },
	}
	for name, change := range cases {
		r := quiz()
		change(&r)
		if !errors.Is(r.validate("tasks"), ErrBadRecord) {
			t.Errorf("invalid exercise accepted: %s", name)
		}
	}
}
