package content

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestLocalAssessmentRules(t *testing.T) {
	ok := Record{ID: "practice", StageID: "computer", Kind: "file", Title: "本地练习", Evaluation: "local", AIPolicy: "restricted", Rule: json.RawMessage(`{"cases":[{"caseId":"hello","type":"file","path":"hello.txt"}]}`)}
	requireQuestOK(t, ok.validate("tasks"))
	if !errors.Is(ok.validate("projects"), ErrBadRecord) {
		t.Error("project allowed to bypass online assessment")
	}
	manual := ok
	manual.Kind = "manual"
	if !errors.Is(manual.validate("tasks"), ErrBadRecord) {
		t.Error("manual input accepted for local task")
	}
	for _, invalid := range []string{"", "{}", `{"cases":[]}`, `{"cases":[{"caseId":"a","type":"file"},{"caseId":"a","type":"file"}]}`} {
		ok.Rule = json.RawMessage(invalid)
		if !errors.Is(ok.validate("tasks"), ErrBadRecord) {
			t.Errorf("accepted invalid local check %q", invalid)
		}
	}
}

func TestLearningPathUpgrade(t *testing.T) {
	ctx := t.Context()
	for _, mode := range []string{"stock", "custom", "reserved", "occupied", "deleted"} {
		t.Run(mode, func(t *testing.T) {
			db := testHierarchyDB(t, "server.db")
			requireQuestOK(t, migrate(ctx, db, "content_server_migrations", []migration{{version: 1, script: serverMigration}}))
			for v := 2; v <= 8; v++ {
				_, err := db.Exec("INSERT INTO content_server_migrations VALUES(?)", v)
				requireQuestOK(t, err)
			}
			before, err := readLegacySeed()
			requireQuestOK(t, err)
			old := overlay(before, Batch{})
			prior := &Store{db: db}
			raw, err := json.Marshal(before.Upserts)
			requireQuestOK(t, err)
			requireQuestOK(t, prior.Import(ctx, raw))
			task := old["tasks"]["file-workspace"]
			task.XP = 73
			requireQuestOK(t, prior.SaveDraft(ctx, "tasks", task))
			if mode == "custom" {
				lesson := old["courses"]["first-github"]
				lesson.Markdown = "为本班准备的提交方式"
				requireQuestOK(t, prior.SaveDraft(ctx, "courses", lesson))
			}
			if mode == "deleted" {
				requireQuestOK(t, prior.RemoveDraft(ctx, "courses", "file-workspace-verify"))
			}
			if mode == "occupied" {
				lesson := old["courses"]["system-course"]
				lesson.ID, lesson.Title, lesson.Order = "git-diff-lesson", "班级自编课", 99
				requireQuestOK(t, prior.SaveDraft(ctx, "courses", lesson))
			}
			initial, err := prior.Publish(ctx)
			requireQuestOK(t, err)
			frozen, err := prior.Snapshot(ctx, task.ID, 0)
			requireQuestOK(t, err)
			pending := old["courses"]["file-workspace-lesson"]
			pending.Title = "新学期备课"
			if mode == "reserved" {
				pending.ID = "git-diff-lesson"
			}
			requireQuestOK(t, prior.SaveDraft(ctx, "courses", pending))
			cache, err := NewCache(ctx, testHierarchyDB(t, "cache.db"))
			requireQuestOK(t, err)
			requireQuestOK(t, cache.Apply(ctx, initial.Public()))
			store, err := NewStore(ctx, db)
			requireQuestOK(t, err)
			full, err := store.Sync(ctx, 0)
			requireQuestOK(t, err)
			delta, err := store.Sync(ctx, initial.ToVersion)
			requireQuestOK(t, err)
			requireQuestOK(t, cache.Apply(ctx, delta.Public()))
			after, err := cache.List(ctx)
			requireQuestOK(t, err)
			if !sameJSON(after, full.Public()) || delta.ToVersion != initial.ToVersion+1 {
				t.Fatal("incremental release differs from fresh sync")
			}
			earlier, err := store.Snapshot(ctx, task.ID, frozen.TaskVersion)
			requireQuestOK(t, err)
			if !sameJSON(earlier, frozen) {
				t.Fatal("historical work changed")
			}
			drafts, err := store.Drafts(ctx)
			requireQuestOK(t, err)
			if !sameJSON(drafts.Upserts["courses"], []Record{pending}) {
				t.Fatal("unpublished edits changed")
			}
			live := overlay(full, Batch{})
			if mode == "occupied" && live["courses"]["git-diff-lesson"].Title != "班级自编课" {
				t.Fatal("overwrote a lesson in another stage")
			}
			if live["tasks"]["java-cost"].Order < 4 {
				t.Error("independent Java lessons were not added")
			}
			if mode == "stock" {
				fresh, err := readSeed()
				requireQuestOK(t, err)
				if len(live["tasks"]) != len(fresh.Upserts["tasks"]) {
					t.Error("missing stock tasks")
				}
				for group, records := range fresh.Upserts {
					for _, want := range records {
						if group == "tasks" && want.ID == task.ID {
							want.XP = task.XP
						}
						if !sameJSON(live[group][want.ID].draft(), want) {
							t.Errorf("stale %s/%s", group, want.ID)
						}
					}
				}
				current, err := store.Snapshot(ctx, task.ID, 0)
				requireQuestOK(t, err)
				if current.TaskVersion != frozen.TaskVersion+1 || current.RuleVersion != frozen.RuleVersion || len(current.Tutorials) != 3 {
					t.Fatal("wrong version or tutorial count for local exercise")
				}
			} else if live["tasks"]["web-publish"].ID != "" || live["courses"]["first-github"].TaskID != task.ID || live["tasks"][task.ID].Evaluation != "auto" {
				t.Fatal("partially replaced a teacher's custom introductory route")
			}
			again, err := NewStore(ctx, db)
			requireQuestOK(t, err)
			repeat, err := again.Sync(ctx, full.ToVersion)
			requireQuestOK(t, err)
			if repeat.ToVersion != full.ToVersion {
				t.Error("repeated migration")
			}
		})
	}
}
