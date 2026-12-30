package content

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func manualArchive(t *testing.T) *Store {
	t.Helper()
	ctx := t.Context()
	db := testHierarchyDB(t, "manual.db")
	requireQuestOK(t, migrate(ctx, db, "content_server_migrations", []migration{
		{version: 1, script: serverMigration}, {version: 2, apply: migrateHierarchy},
		{version: 3, apply: migrateBaseline}, {version: 4, apply: migrateQuests},
		{version: 5, apply: migrateWording}, {version: 6, apply: migrateSteps},
	}))
	raw, err := os.ReadFile("testdata/archive_manual.json")
	requireQuestOK(t, err)
	old := &Store{db: db}
	requireQuestOK(t, old.Import(ctx, raw))
	drafts, err := old.Drafts(ctx)
	requireQuestOK(t, err)
	for _, task := range drafts.Upserts["tasks"] {
		task.Order += 25
		task.XP += 7
		if task.ID == archiveTaskID {
			task.TutorialXP = 11
		}
		requireQuestOK(t, old.SaveDraft(ctx, "tasks", task))
	}
	_, err = old.Publish(ctx)
	requireQuestOK(t, err)
	return old
}

func TestArchiveUpgrade(t *testing.T) {
	ctx := t.Context()
	old := manualArchive(t)
	before, err := old.Sync(ctx, 0)
	requireQuestOK(t, err)
	prev := overlay(before, Batch{})
	draft := prev["courses"][archiveCourseID]
	draft.Markdown = "待发布的教师备课笔记"
	requireQuestOK(t, old.SaveDraft(ctx, "courses", draft))

	store, err := NewStore(ctx, old.db)
	requireQuestOK(t, err)
	delta, err := store.Sync(ctx, before.ToVersion)
	requireQuestOK(t, err)
	if delta.ToVersion != before.ToVersion+1 || len(delta.Upserts["tasks"]) != 2 ||
		len(delta.Upserts["courses"]) != 1 || len(delta.Upserts) != 2 || len(delta.DeletedIDs) != 0 {
		t.Fatal("expected a single release with the archive, its lesson and the quiz")
	}
	seed, err := readLegacySeed()
	requireQuestOK(t, err)
	stock, changed := overlay(seed, Batch{}), overlay(delta, Batch{})
	if !sameJSON(changed["courses"][archiveCourseID], stock["courses"][archiveCourseID]) {
		t.Fatal("missing new archive instructions")
	}
	for _, id := range []string{archiveTaskID, "zip-practice"} {
		prior := prev["tasks"][id]
		next := stock["tasks"][id]
		next.XP, next.TutorialXP, next.Order = prior.XP, prior.TutorialXP, prior.Order
		next.TaskVersion, next.RuleVersion, next.RubricVersion = prior.TaskVersion, prior.RuleVersion, prior.RubricVersion
		if id == archiveTaskID {
			next.TaskVersion++
			next.RuleVersion++
		}
		if !sameJSON(changed["tasks"][id], next) {
			t.Fatalf("wrong task, reward or version for %s", id)
		}
		frozen, err := store.Snapshot(ctx, id, prior.TaskVersion)
		requireQuestOK(t, err)
		prior.Tutorials = prev.tutorials()[id]
		if !sameJSON(frozen, prior) {
			t.Fatalf("overwrote historical %s", id)
		}
	}
	snapshot, err := store.Snapshot(ctx, archiveTaskID, changed["tasks"][archiveTaskID].TaskVersion)
	requireQuestOK(t, err)
	if snapshot.Evaluation != "auto" || !sameJSON(snapshot.Tutorials, stock.tutorials()[archiveTaskID]) {
		t.Fatal("new assessment snapshot and tutorial are out of sync")
	}
	drafts, err := store.Drafts(ctx)
	requireQuestOK(t, err)
	if !sameJSON(drafts.Upserts["courses"], []Record{draft}) {
		t.Fatal("draft lost or published")
	}
	again, err := NewStore(ctx, old.db)
	requireQuestOK(t, err)
	check, err := again.Sync(ctx, delta.ToVersion)
	requireQuestOK(t, err)
	if check.ToVersion != delta.ToVersion || len(check.Upserts) != 0 {
		t.Fatal("duplicate archive update on restart")
	}
}

func TestArchivePreservesTeacherPair(t *testing.T) {
	for _, mode := range []string{"custom task", "custom course", "removed course", "removed pair"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			old := manualArchive(t)
			all, err := old.Sync(ctx, 0)
			requireQuestOK(t, err)
			index := overlay(all, Batch{})
			task, lesson := index["tasks"][archiveTaskID], index["courses"][archiveCourseID]
			switch mode {
			case "custom task":
				task.Goal = "本班另有作业要求"
				requireQuestOK(t, old.SaveDraft(ctx, "tasks", task))
			case "custom course":
				lesson.Markdown = "学生在课堂上当面演示"
				requireQuestOK(t, old.SaveDraft(ctx, "courses", lesson))
			case "removed course", "removed pair":
				requireQuestOK(t, old.RemoveDraft(ctx, "courses", lesson.ID))
				if mode == "removed pair" {
					requireQuestOK(t, old.RemoveDraft(ctx, "tasks", task.ID))
				}
			}
			edited, err := old.Publish(ctx)
			requireQuestOK(t, err)
			before := overlay(all, edited)
			store, err := NewStore(ctx, old.db)
			requireQuestOK(t, err)
			updated, err := store.Sync(ctx, 0)
			requireQuestOK(t, err)
			after := overlay(updated, Batch{})
			if !sameJSON(before["tasks"][task.ID], after["tasks"][task.ID]) || !sameJSON(before["courses"][lesson.ID], after["courses"][lesson.ID]) {
				t.Fatal("teacher's archive and tutorial must stay together")
			}
		})
	}
}

func TestInvalidArchiveRuleCannotBePublished(t *testing.T) {
	ctx := t.Context()
	store, err := NewStore(ctx, testHierarchyDB(t, "rules.db"))
	requireQuestOK(t, err)
	requireQuestOK(t, store.Seed(ctx))
	task, err := store.Snapshot(ctx, archiveTaskID, 0)
	requireQuestOK(t, err)
	task.Rule = json.RawMessage(`{"cases":[{"caseId":"archive","type":"file","kind":"zip","path":"workshop.zip","entry":"folder/exercise.txt","restored":"restored","text":"归档练习"}]}`)
	if err := store.SaveDraft(ctx, "tasks", task); !errors.Is(err, ErrBadRecord) {
		t.Fatalf("invalid ZIP entry accepted as draft: %v", err)
	}
	raw, err := json.Marshal(map[string][]Record{"tasks": {task}})
	requireQuestOK(t, err)
	if err := store.Import(ctx, raw); !errors.Is(err, ErrBadRecord) {
		t.Fatalf("invalid ZIP import accepted: %v", err)
	}
	// Recreate a draft saved before ZIP fields were checked.
	requireQuestOK(t, saveDraft(ctx, store.db, "tasks", task))
	if _, err := store.Publish(ctx); !errors.Is(err, ErrBadRecord) {
		t.Fatalf("invalid ZIP rule accepted on publish: %v", err)
	}
	drafts, err := store.Drafts(ctx)
	requireQuestOK(t, err)
	if !sameJSON(drafts.Upserts["tasks"], []Record{task.draft()}) {
		t.Fatal("invalid draft must remain available for correction")
	}
}
