package content

import (
	"os"
	"testing"
)

func TestAutomatedAssessmentMigration(t *testing.T) {
	for _, edit := range []string{"stock", "teacher-task", "teacher-lesson", "removed-lesson"} {
		t.Run(edit, func(t *testing.T) {
			ctx := t.Context()
			db := testHierarchyDB(t, "manual.db")
			requireQuestOK(t, migrate(ctx, db, "content_server_migrations", []migration{
				{version: 1, script: serverMigration}, {version: 2, apply: migrateHierarchy},
				{version: 3, apply: migrateBaseline}, {version: 4, apply: migrateQuests},
				{version: 5, apply: migrateWording}, {version: 6, apply: migrateSteps}, {version: 7, apply: migrateArchive},
			}))
			old := &Store{db: db}
			raw, err := os.ReadFile("testdata/manual_java.json")
			requireQuestOK(t, err)
			requireQuestOK(t, old.Import(ctx, raw))
			drafts, err := old.Drafts(ctx)
			requireQuestOK(t, err)
			fixture := overlay(drafts, Batch{})
			task := fixture["tasks"]["java-cost"]
			task.Order, task.XP, task.TutorialXP = 37, 63, 12
			lesson := fixture["courses"]["java-course"]
			switch edit {
			case "teacher-task":
				task.Goal = "老师另定的目标"
			case "teacher-lesson":
				lesson.Markdown = "班级课堂示例"
			case "removed-lesson":
				requireQuestOK(t, old.RemoveDraft(ctx, "courses", lesson.ID))
			}
			requireQuestOK(t, old.SaveDraft(ctx, "tasks", task))
			if edit != "removed-lesson" {
				requireQuestOK(t, old.SaveDraft(ctx, "courses", lesson))
			}
			first, err := old.Publish(ctx)
			requireQuestOK(t, err)
			historical, err := old.Snapshot(ctx, task.ID, 0)
			requireQuestOK(t, err)
			draft := task
			draft.Title = "新学期备课，尚未发布"
			requireQuestOK(t, old.SaveDraft(ctx, "tasks", draft))
			store, err := NewStore(ctx, db)
			requireQuestOK(t, err)
			now, err := store.Snapshot(ctx, task.ID, 0)
			requireQuestOK(t, err)
			if edit == "stock" {
				if now.Evaluation != "auto" || now.XP != 63 || now.Order != 37 || now.TutorialXP != 12 || now.TaskVersion != historical.TaskVersion+1 || now.RuleVersion != historical.RuleVersion+1 || sameJSON(now.Tutorials, historical.Tutorials) {
					t.Fatal("expected automatic version with matching lesson and original rewards")
				}
			} else if !sameJSON(historical, now) {
				t.Fatal("customized or removed course must protect the complete assessment")
			}
			saved, err := store.Drafts(ctx)
			requireQuestOK(t, err)
			if len(saved.Upserts["tasks"]) != 1 || saved.Upserts["tasks"][0].Title != draft.Title {
				t.Fatal("draft lost")
			}
			prior, err := store.Snapshot(ctx, task.ID, historical.TaskVersion)
			requireQuestOK(t, err)
			if !sameJSON(prior, historical) {
				t.Fatal("historical version changed")
			}
			delta, err := store.Sync(ctx, first.ToVersion)
			requireQuestOK(t, err)
			if (delta.ToVersion > first.ToVersion) != (edit == "stock") {
				t.Fatal("unexpected catalog release")
			}
			_, err = NewStore(ctx, db)
			requireQuestOK(t, err)
			repeat, err := store.Sync(ctx, delta.ToVersion)
			requireQuestOK(t, err)
			if repeat.ToVersion != delta.ToVersion {
				t.Fatal("upgrade repeated")
			}
		})
	}
}
