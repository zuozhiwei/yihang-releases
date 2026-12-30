package replay

import (
	"encoding/json"
	"testing"

	"allstack/internal/content"
)

func TestPlanAndCoverage(t *testing.T) {
	task := content.Record{ID: "service", DatabaseDriver: "mysql", Rule: json.RawMessage(`{"cases":[
 {"type":"file","caseId":"source"},{"type":"http","caseId":"get"},{"type":"http","caseId":"save"}]}`)}
	job, err := Plan(task)
	if err != nil || job.Driver != "" || job.Kind != "http" || !Dynamic(task) {
		t.Fatalf("plan: %+v %v", job, err)
	}
	get, save := Case{"get", "passed"}, Case{"save", "passed"}
	for _, cases := range [][]Case{nil, {get}, {get, get}, {get, {"save", "assertion_failed"}}, {save, get}, {get, save, save}} {
		if out := Confirm(job, Outcome{State: Passed, Cases: cases}); out.State != Unavailable {
			t.Fatalf("accepted incomplete verdict %+v", out)
		}
	}
	if out := Confirm(job, Outcome{State: Passed, Cases: []Case{get, save}}); out.State != Passed {
		t.Fatal(out)
	}
	for _, bad := range []string{
		`{"cases":[{"caseId":"one","type":"http"},{"caseId":"two","type":"browser"}]}`,
		`{"cases":[{"caseId":"one","type":"database","driver":"sqlite"}]}`,
		`{"cases":[{"caseId":"one","type":"unrecognized"}]}`,
	} {
		task.Rule = json.RawMessage(bad)
		if _, err := Plan(task); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	task.Rule = json.RawMessage(`{"cases":[{"type":"file","caseId":"one"}]}`)
	if Dynamic(task) {
		t.Fatal("file-only lesson scheduled a container")
	}
}
