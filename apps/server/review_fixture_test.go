package main

import (
	"database/sql"
	"encoding/json"
	"testing"

	"allstack/internal/content"
)

func passMentorTask(t *testing.T, a *app, actor loginResult, id string) {
	t.Helper()
	task, err := a.courses.Snapshot(t.Context(), id, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := mutation(t.Context(), a.db, func(tx *sql.Tx) error {
		return complete(t.Context(), tx, actor.User.ID, task)
	}); err != nil {
		t.Fatal(err)
	}
}

const (
	manualCostTask  = "manual-cost-review"
	mixedLayoutTask = "mixed-layout-review"
)

// Keep testing teacher-defined review modes independently of the built-in
// Java and CSS tasks.
func publishReviewFixture(t *testing.T, a *app, id string) int64 {
	t.Helper()
	task := content.Record{ID: id, Directory: id, AIPolicy: "restricted", Order: 20, Evaluation: "manual"}
	switch id {
	case manualCostTask:
		task.StageID, task.Kind, task.Title, task.XP = "java", "manual", "讲解费用计算器的边界条件", 25
		task.Rule = json.RawMessage(`{"cases":[]}`)
	case mixedLayoutTask:
		task.StageID, task.Kind, task.Title, task.XP = "web", "file", "评审卡片页面的版式", 20
		task.Rule = json.RawMessage(`{"cases":[
            {"caseId":"stylesheet","type":"file","path":"index.html","kind":"file","html":["stylesheet"]},
            {"caseId":"layout","type":"file","path":"style.css","kind":"file","match":"(?i)display\\s*:\\s*(grid|flex)"},
            {"caseId":"breakpoint","type":"file","path":"style.css","kind":"file","match":"(?i)@media\\s*\\(\\s*max-width\\s*:\\s*640px"}
        ]}`)
	default:
		t.Fatalf("unknown review fixture %q", id)
	}
	if err := a.courses.SaveDraft(t.Context(), "tasks", task); err != nil {
		t.Fatal(err)
	}
	release, err := a.courses.Publish(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return release.ToVersion
}

// Keep testing verified online submissions for teacher-defined file and
// layout tasks, without requiring GitHub for the built-in beginner exercises.
func publishOnlineFixture(t *testing.T, a *app, source string) string {
	t.Helper()
	task, err := a.courses.Snapshot(t.Context(), source, 0)
	if err != nil {
		t.Fatal(err)
	}
	task.ID = "online-" + source
	task.Evaluation = "auto"
	task.Order = 100
	if err := a.courses.SaveDraft(t.Context(), "tasks", task); err != nil {
		t.Fatal(err)
	}
	if _, err := a.courses.Publish(t.Context()); err != nil {
		t.Fatal(err)
	}
	return task.ID
}
