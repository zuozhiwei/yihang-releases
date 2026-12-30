package replayweb

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"allstack/content/seed"
	"allstack/internal/acceptance"
)

func published(t *testing.T, id string) json.RawMessage {
	t.Helper()
	var catalog struct {
		Tasks []struct {
			ID   string
			Rule json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(seed.Data), &catalog); err != nil {
		t.Fatal(err)
	}
	for _, item := range catalog.Tasks {
		if item.ID == id {
			return item.Rule
		}
	}
	t.Fatal("unknown task", id)
	return nil
}

func TestDisallowUnrelatedTargets(t *testing.T) {
	dir := t.TempDir()
	cfg := acceptance.Config{}
	if _, err := Validate(t.Context(), "js-form", dir, published(t, "js-form"), cfg); err == nil {
		t.Fatal("accepted source without index.html")
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>Fixture</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{"", "{}", `{"cases":[{"type":"http"}]}`, `{"cases":[{"type":"browser"},{"type":"database"}]}`} {
		if _, err := Validate(t.Context(), "js-form", dir, json.RawMessage(rule), cfg); err == nil {
			t.Fatalf("accepted %s", rule)
		}
	}
	if _, err := Validate(t.Context(), "js-form", "http://127.0.0.1:9000", published(t, "js-form"), cfg); err == nil {
		t.Fatal("accepted an HTTP site in place of the submitted files")
	}
}

func TestReplayBrowserRunsPublishedRules(t *testing.T) {
	runner := os.Getenv("ALLSTACK_TEST_RUNNER_DIR")
	if runner == "" {
		t.Skip("set ALLSTACK_TEST_RUNNER_DIR for the Playwright smoke test")
	}
	cfg := acceptance.Config{RunnerDir: runner}
	check := func(t *testing.T, id string, dir string, want acceptance.Status) {
		t.Helper()
		abs, err := filepath.Abs(dir)
		if err != nil {
			t.Fatal(err)
		}
		result, err := Validate(t.Context(), id, abs, published(t, id), cfg)
		if err != nil || len(result) != 1 || result[0].Status != want {
			t.Fatalf("%s: %+v, %v", id, result, err)
		}
	}
	for _, tc := range []struct {
		id, sample string
		want       acceptance.Status
	}{
		{"js-form", "browser/pass", acceptance.Passed},
		{"js-form", "browser/static", acceptance.AssertionFailed},
		{"vue-catalog", "catalog/pass", acceptance.Passed},
		{"vue-catalog", "catalog/static", acceptance.AssertionFailed},
	} {
		t.Run(tc.sample, func(t *testing.T) {
			check(t, tc.id, filepath.Join("../../examples/acceptance", tc.sample), tc.want)
		})
	}
	if root := os.Getenv("ALLSTACK_TEST_VUE_OUTPUT"); root != "" {
		t.Run("compiledVue", func(t *testing.T) {
			check(t, "vue-catalog", root, acceptance.Passed)
		})
	}
}
