package replay

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"allstack/internal/content"
	"allstack/internal/javacheck"
)

var costTask = content.Record{ID: "java-cost", Rule: json.RawMessage(`{"cases":[{"caseId":"readme","type":"file","path":"README.md"},{"caseId":"java-cost","type":"java","timeoutMs":30000}]}`)}

func TestJavaCostPlan(t *testing.T) {
	job, err := Plan(costTask)
	if err != nil || job.Kind != "java" || !Dynamic(costTask) {
		t.Fatalf("%+v %v", job, err)
	}
	if strings.Contains(string(job.Rule), "readme") {
		t.Fatal("should strip file rules")
	}
	for _, body := range []string{
		`{"cases":[{"type":"java","caseId":"java-cost","command":"run"}]}`,
		`{"cases":[{"type":"java","caseId":"java-cost"},{"type":"browser","caseId":"check"}]}`,
	} {
		if _, err := Plan(content.Record{Rule: json.RawMessage(body)}); err == nil {
			t.Fatal("accepted", body)
		}
	}
	for _, record := range []javacheck.Transcript{
		{State: javacheck.Unavailable}, {State: "passed"}, {State: javacheck.Complete, Lines: []string{"0", "0", "2"}},
	} {
		if got := javaResult(job, 80, record); got.State != Unavailable {
			t.Fatal("accepted an invalid transcript", got)
		}
	}
	if got := (Docker{}).Run(t.Context(), costTask, map[string][]byte{"Main.class": []byte("only a binary")}); got.State != Failed {
		t.Fatal(got)
	}
}

func TestJavaCostDockerReplay(t *testing.T) {
	if os.Getenv("ALLSTACK_SMOKE_REPLAY") != "1" {
		t.Skip("set ALLSTACK_SMOKE_REPLAY=1 after building the course images")
	}
	src, err := os.ReadFile("../../examples/acceptance/replay/java-cost/Main.java")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		source []byte
		want   string
	}{
		{"correct", src, Passed},
		{"boundary", bytes.Replace(src, []byte("days - 7"), []byte("days - 6"), 1), Failed},
		{"forged", []byte(`public class Main {public static void main(String[] args){System.out.println("{\"state\":\"passed\",\"cases\":[{\"caseId\":\"java-cost\",\"status\":\"passed\"}]}");}}`), Failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string][]byte{"Main.java": tc.source, "Main.class": []byte("stale"), "README.md": []byte("javac Main.java\njava Main 8")}
			out := Local().Run(t.Context(), costTask, files)
			t.Logf("%+v", out)
			if out.State != tc.want || len(out.Cases) != 1 || out.Cases[0].ID != javacheck.CaseID {
				t.Fatal("incorrect state or missing case")
			}
			if strings.Contains(out.Message, "cases") {
				t.Error("echoed student output")
			}
		})
	}
}
