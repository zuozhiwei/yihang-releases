package acceptance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrowserLayoutFromSelectedFileAndReplayRoot(t *testing.T) {
	runner := os.Getenv("ALLSTACK_TEST_RUNNER_DIR")
	if runner == "" {
		t.Skip("set ALLSTACK_TEST_RUNNER_DIR to the prepared Playwright package")
	}
	raw := json.RawMessage(`{"cases":[{"caseId":"cards","type":"browser","steps":[
		{"action":"goto","path":"/"},{"action":"responsiveCards","selector":".cards"}
	]}]}`)
	for _, fixture := range []string{"pass", "fail"} {
		dir, err := filepath.Abs(filepath.Join("../../examples/acceptance/layout", fixture))
		if err != nil {
			t.Fatal(err)
		}
		for mode, input := range map[string]Input{
			"selected-file": {Target: filepath.Join(dir, "index.html")},
			"root":          {ProjectDir: dir},
		} {
			t.Run(fixture+"/"+mode, func(t *testing.T) {
				results := Validate(t.Context(), raw, input, Config{RunnerDir: runner})
				if len(results) != 1 {
					t.Fatalf("unexpected result count: %+v", results)
				}
				got := results[0]
				if fixture == "pass" && got.Status != Passed {
					t.Fatalf("valid responsive cards rejected: %+v", got)
				}
				if fixture == "fail" && (got.Status != AssertionFailed || !strings.Contains(got.Message, "640px")) {
					t.Fatalf("missed inactive media query: %+v", got)
				}
			})
		}
	}
}

func TestStaticBrowserEntriesMatchSubmittedRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "demo.html", "nested/index.html"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("<h1>test</h1>"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, action := range []string{"responsiveCards", "submitProbe"} {
		current := rule{Steps: []browserStep{{Action: "goto", Path: "/"}, {Action: action}}}
		for _, target := range []string{"", "index.html", filepath.Join(dir, "index.html"), "demo.html", filepath.Join(dir, "nested", "index.html"), "http://127.0.0.1:3000/"} {
			addr, closeServer, message := browserTarget(current, Input{ProjectDir: dir, Target: target}, Config{})
			closeServer()
			allowed := target == "" || target == "index.html" || target == filepath.Join(dir, "index.html")
			if allowed && (addr == "" || message != "") || !allowed && (addr != "" || !strings.Contains(message, "index.html")) {
				t.Errorf("%s with %q returned %q, %q", action, target, addr, message)
			}
		}
	}
	// Vue and other service-backed assignments may still use a running URL.
	target := "http://127.0.0.1:3000/"
	addr, closeServer, message := browserTarget(rule{Steps: []browserStep{{Action: "clickGet"}}}, Input{Target: target}, Config{})
	closeServer()
	if message != "" || addr != target {
		t.Fatalf("ordinary URL was blocked: %q, %q", addr, message)
	}
}
