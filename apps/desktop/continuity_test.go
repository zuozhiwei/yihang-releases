package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"allstack/internal/acceptance"
	"allstack/internal/content"
	"allstack/internal/localstore"

	"github.com/zalando/go-keyring"
)

func TestServerSwitchSeparatesDataAndSessions(t *testing.T) {
	if officialBuild {
		t.Skip("only development builds allow switching servers")
	}
	keyring.MockInit()
	ctx, root := t.Context(), t.TempDir()
	const second = "https://camp.example.edu/course"
	open := func(override string) *Desktop {
		d, err := configuredDesktop(ctx, root, defaultServer, override, "")
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := open("")
	for _, address := range []string{"http://school.example", "https://school.example:0", "https://school.example:65536", "https://school.example/x/../y", "https://school.example/%2e", "https://school.example/?a", "https://school.example/#", "https://user@school.example", "javascript:alert(0)", "https://"} {
		if _, err := d.Request(ctx, operation{Action: "setServer", Path: address}); err == nil {
			t.Fatalf("accepted invalid server %s", address)
		}
	}
	const session = `{"token":"first-server","user":{"id":"same-id","role":"student"}}`
	if err := d.setSession(ctx, json.RawMessage(session), true); err != nil {
		t.Fatal(err)
	}
	if err := d.store.Save(ctx, d.currentProfile(), "task/file-workspace", json.RawMessage(`{"notes":"private"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := d.catalog.Exec("UPDATE content_cache_state SET version=98"); err != nil {
		t.Fatal(err)
	}
	next, err := d.Request(ctx, operation{Action: "setServer", Path: second + "/"})
	if err != nil || next.(serverSettings).Next != second || d.cloud.String() != defaultServer {
		t.Fatalf("invalid planned switch %v %v", next, err)
	}
	d.close()

	d = open("")
	if d.cloud.String() != second || d.token != "" || d.currentProfile() != "offline" {
		t.Fatal("account or server leaked into new session")
	}
	if v, err := d.cache.Version(ctx); err != nil || v != 0 {
		t.Fatalf("server B opened the wrong course cache %d %v", v, err)
	}
	if err := d.setSession(ctx, json.RawMessage(`{"token":"second-server","user":{"id":"same-id","role":"student"}}`), true); err != nil {
		t.Fatal(err)
	}
	if data, err := d.store.Read(ctx, d.currentProfile(), "task/file-workspace"); err != nil || string(data) != "null" {
		t.Fatal("data leaked across servers")
	}
	if _, err := d.Request(ctx, operation{Action: "setServer"}); err != nil {
		t.Fatal(err)
	}
	d.close()

	d = open("")
	if d.token != "first-server" || d.currentProfile() != "same-id" {
		t.Fatal("original session was not restored")
	}
	if data, err := d.store.Read(ctx, d.currentProfile(), "task/file-workspace"); err != nil || !strings.Contains(string(data), "private") {
		t.Fatal("lost original data")
	}
	d.close()
	d = open(second)
	defer d.close()
	if v, err := d.Request(ctx, operation{Action: "serverSettings"}); err != nil || !v.(serverSettings).Locked || d.token != "second-server" {
		t.Fatalf("invalid env override %v %v", v, err)
	}
	if _, err := d.Request(ctx, operation{Action: "setServer", Path: defaultServer}); err == nil {
		t.Fatal("overrode locked server")
	}
}

func TestExpiredGuestRecoveryPreservesOnlyLocalData(t *testing.T) {
	for _, action := range []string{"login", "register"} {
		t.Run(action, func(t *testing.T) {
			ctx := t.Context()
			keyring.MockInit()
			var attempts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var data map[string]any
				if r.URL.Path != "/api/auth/"+action || json.NewDecoder(r.Body).Decode(&data) != nil || data["username"] != "student" {
					t.Error("unexpected auth call")
				}
				attempts.Add(1)
				if data["guestToken"] == "old" {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"code":"GUEST_SESSION_EXPIRED","message":"expired"}`))
					return
				}
				_, _ = w.Write([]byte(`{"token":"fresh","user":{"id":"student","role":"student"}}`))
			}))
			defer server.Close()
			d, err := newDesktop(ctx, t.TempDir(), server.URL, "")
			if err != nil {
				t.Fatal(err)
			}
			defer d.close()
			if err := d.setSession(ctx, json.RawMessage(`{"token":"old","user":{"id":"visitor","role":"guest"}}`), true); err != nil {
				t.Fatal(err)
			}
			const key = "task/file-workspace"
			if err := d.store.Save(ctx, "visitor", key, json.RawMessage(`{"notes":"a new draft","pending":true}`)); err != nil {
				t.Fatal(err)
			}
			if err := d.store.Save(ctx, "student", key, json.RawMessage(`{"notes":"another draft","pending":true}`)); err != nil {
				t.Fatal(err)
			}
			response, err := d.cloudCall(ctx, "POST", "/api/auth/"+action, json.RawMessage(`{"username":"student","password":"test"}`))
			if err != nil || response.(map[string]any)["expiredGuest"] != true || d.currentProfile() != "student" || attempts.Load() != 2 {
				t.Fatalf("failed account recovery %v %v", response, err)
			}
			v, err := d.Request(ctx, operation{Action: "draftBackups"})
			if err != nil {
				t.Fatal(err)
			}
			backups := v.([]localstore.DraftBackup)
			if len(backups) != 1 || !backups[0].Pending {
				t.Fatalf("lost conflict %v", backups)
			}
			id, _ := json.Marshal(backups[0].ID)
			restored, err := d.Request(ctx, operation{Action: "restoreDraft", Value: id})
			if err != nil || restored != "file-workspace" {
				t.Fatalf("failed draft restore %v %v", restored, err)
			}
			if restored, err := d.store.Read(ctx, "student", key); err != nil || !strings.Contains(string(restored), "a new draft") {
				t.Fatalf("draft contents %s %v", restored, err)
			}
		})
	}
}

func TestLatestTaskSummaries(t *testing.T) {
	keyring.MockInit()
	ctx := t.Context()
	d, err := newDesktop(ctx, t.TempDir(), defaultServer, "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	const id = "file-workspace"
	const draft = `{"seen":true,"pending":true,"notes":"private","checkedTarget":"/private","projectDir":"/private"}`
	if err := d.store.Save(ctx, "offline", "task/"+id, json.RawMessage(draft)); err != nil {
		t.Fatal(err)
	}
	if err := d.store.Save(ctx, "other", "task/other-task", json.RawMessage(draft)); err != nil {
		t.Fatal(err)
	}
	if err := d.store.RecordCheck(ctx, "other", "another-task", 1, 1, json.RawMessage("[]"), ""); err != nil {
		t.Fatal(err)
	}
	batch, err := d.cache.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var record content.Record
	for _, r := range batch.Upserts["tasks"] {
		if r.ID == id {
			record = r
		}
	}
	results := []acceptance.Result{}
	for key := range checkIDs(record.Rule) {
		results = append(results, acceptance.Result{CaseID: key, Status: acceptance.Passed, Message: "private"})
	}
	if len(results) == 0 {
		t.Fatal("test requires a task with checks")
	}
	read := func() taskSummary {
		v, err := d.Request(ctx, operation{Action: "taskSummaries"})
		if err != nil {
			t.Fatal(err)
		}
		items := v.([]taskSummary)
		if len(items) != 1 || items[0].TaskID != id || !items[0].Seen || !items[0].Pending {
			t.Fatalf("wrong summaries %+v", items)
		}
		public, _ := json.Marshal(items)
		if strings.Contains(string(public), "private") {
			t.Fatal("summary leaked check or draft details")
		}
		return items[0]
	}
	saveCheck := func(checks []acceptance.Result, version int64) {
		raw, _ := json.Marshal(checks)
		if err := d.store.RecordCheck(ctx, "offline", id, version, record.RuleVersion, raw, strings.Repeat("a", 64)); err != nil {
			t.Fatal(err)
		}
	}
	if read().LatestCheck != nil {
		t.Fatal("invented check")
	}
	saveCheck(results, record.TaskVersion)
	if !read().LatestCheck.Passed {
		t.Fatal("valid report rejected")
	}
	saveCheck(results[:len(results)-1], record.TaskVersion)
	if read().LatestCheck.Passed {
		t.Fatal("incomplete check accepted")
	}
	if len(results) > 1 {
		copied := append([]acceptance.Result(nil), results...)
		copied[0] = copied[1]
		saveCheck(copied, record.TaskVersion)
		if read().LatestCheck.Passed {
			t.Fatal("duplicate report accepted")
		}
	}
	saveCheck(results, record.TaskVersion+1)
	if read().LatestCheck.Passed {
		t.Fatal("wrong task version accepted")
	}
	results[0].Status = acceptance.AssertionFailed
	saveCheck(results, record.TaskVersion)
	if read().LatestCheck.Passed {
		t.Fatal("older pass overrides latest failure")
	}
	if err := d.store.Save(ctx, "offline", "task/"+id, json.RawMessage(strings.Replace(draft, `"projectDir":"/private"`, `"projectDir":"/edited"`, 1))); err != nil {
		t.Fatal(err)
	}
	if read().LatestCheck != nil {
		t.Fatal("summarized report after input changed")
	}
	if _, err := d.catalog.Exec(`UPDATE content_cache_records SET payload=json_set(payload,'$.rule',json('{"cases":[]}')) WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := d.runCheck(ctx, id, acceptance.Input{}); err == nil {
		t.Fatal("empty rule should not run")
	}
}

func TestProgressSkipsRejectedRecordsAndRetriesTransientFailures(t *testing.T) {
	ctx := t.Context()
	keyring.MockInit()
	var rejected, accepted, retry atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/progress/archived":
			rejected.Add(1)
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"NOT_FOUND"}`))
		case "/api/progress/bad-project":
			rejected.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"INVALID_INPUT"}`))
		case "/api/progress/file-workspace":
			accepted.Add(1)
			_, _ = w.Write([]byte("{}"))
		case "/api/progress/html-profile":
			if retry.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"code":"UNAVAILABLE"}`))
				return
			}
			_, _ = w.Write([]byte("{}"))
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer server.Close()
	d, err := newDesktop(ctx, t.TempDir(), server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	if err := d.setSession(ctx, json.RawMessage(`{"token":"active","user":{"id":"student","role":"student"}}`), true); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"archived", "bad-project", "file-workspace", "html-profile"} {
		if _, err := d.Request(ctx, operation{Action: "progress", TaskID: id, TaskVersion: 1, Completed: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.sendProgress(ctx); err == nil {
		t.Fatal("transient error not reported")
	}
	if left, err := d.store.PendingProgress(ctx, "student"); err != nil || len(left) != 1 || left[0].TaskID != "html-profile" {
		t.Fatalf("unexpected retry queue: %+v %v", left, err)
	}
	if err := d.sendProgress(ctx); err != nil {
		t.Fatal(err)
	}
	if pending, err := d.store.PendingProgress(ctx, "student"); err != nil || len(pending) != 0 || rejected.Load() != 2 || accepted.Load() != 1 || retry.Load() != 2 {
		t.Fatalf("pending %+v %v rejected=%d accepted=%d retry=%d", pending, err, rejected.Load(), accepted.Load(), retry.Load())
	}
	if archived, err := d.store.Read(ctx, "student", "archived-progress/archived/1/true"); err != nil || string(archived) == "null" {
		t.Fatal("rejected record was lost")
	}
}
