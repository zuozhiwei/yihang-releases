package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"allstack/internal/acceptance"
	"allstack/internal/content"
	"allstack/internal/offlinecatalog"
	"github.com/zalando/go-keyring"
)

func TestTrialFirstLaunchAndReconnect(t *testing.T) {
	ctx := t.Context()
	keyring.MockInit()
	root := t.TempDir()
	catalogPath := filepath.Join(root, "catalog.db")
	release, err := offlinecatalog.Export(ctx, "", catalogPath)
	if err != nil {
		t.Fatal(err)
	}
	var requests, checks, reading, completed, answered atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.URL.Path {
		case "/api/content/sync":
			if r.URL.Query().Get("sinceVersion") != "0" {
				t.Error("first sync skipped full course fetch")
			}
			json.NewEncoder(w).Encode(release.Public())
		case "/api/auth/guest":
			io.WriteString(w, `{"token":"guest-token","user":{"id":"newguest","role":"guest"}}`)
		case "/api/me":
			io.WriteString(w, `{"id":"newguest","username":"guest","role":"guest","xp":0}`)
		case "/api/micro/workspace-folders/answer":
			answered.Add(1)
			io.WriteString(w, `{"taskVersion":1,"nextIndex":1,"correct":true}`)
		case "/api/me/reading/file-workspace":
			reading.Add(1)
			raw, _ := io.ReadAll(r.Body)
			if strings.Contains(string(raw), "dirty") {
				t.Error("device metadata sent to server")
			}
			w.Write(raw)
		case "/api/progress/file-workspace":
			var in struct{ Completed bool }
			if json.NewDecoder(r.Body).Decode(&in) != nil || !in.Completed || reading.Load() != 1 {
				t.Error("completion sent before reading")
			}
			completed.Add(1)
		case "/api/me/checks/file-workspace":
			checks.Add(1)
			body, _ := io.ReadAll(r.Body)
			var pass localReport
			if json.Unmarshal(body, &pass) != nil || pass.Status != "passed" || len(pass.WorktreeDigest) != 64 || len(pass.Results) != 3 {
				t.Error("incomplete local report")
			}
			for _, s := range []string{"message", "actual", "expected", "projectDir", "notes/readme.txt"} {
				if strings.Contains(string(body), s) {
					t.Errorf("private result field %q", s)
				}
			}
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	open := func() *Desktop {
		d, err := newDesktop(ctx, filepath.Join(root, "trial"), srv.URL, "")
		if err != nil {
			t.Fatal(err)
		}
		if err = d.loadResources(ctx, catalogPath, true); err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := open()
	request := func(op operation) any {
		t.Helper()
		value, err := d.Request(ctx, op)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	batch := request(operation{Action: "catalog"}).(content.Batch)
	if batch.ToVersion != release.ToVersion || !request(operation{Action: "serverSettings"}).(serverSettings).Offline {
		t.Fatal("incorrect release or trial mode")
	}
	for _, task := range batch.Upserts["tasks"] {
		for _, q := range task.Quiz {
			if len(q.Answers) > 0 || q.Hint != "" || q.Explanation != "" {
				t.Fatal("leaked answer key")
			}
		}
	}
	path := "/api/micro/workspace-folders/answer"
	answer := d.offlineTasks["workspace-folders"].Quiz[0].Answers[0]
	input := quizPayload(1, 0, answer)
	graded := request(operation{Action: "cloud", Method: "POST", Path: path, Value: input}).(offlineQuizResult)
	if !graded.Correct || !graded.Offline || graded.AwardedXP != 0 {
		t.Fatal("wrong local answer")
	}
	const id = "file-workspace"
	mark := json.RawMessage(`{"taskVersion":1,"courseId":"file-workspace-verify","read":["file-workspace-lesson","computer-course","file-workspace-verify"],"dirty":true}`)
	request(operation{Action: "save", Key: "reading/" + id, Value: mark})
	dir, err := filepath.Abs("../../examples/acceptance/files/pass/file-workspace")
	if err != nil {
		t.Fatal(err)
	}
	request(operation{Action: "run", TaskID: id, Input: acceptance.Input{ProjectDir: dir}})
	d.close()
	d = open()
	me := request(operation{Action: "cloud", Method: "GET", Path: "/api/me"}).(offlineProfile)
	if !me.Offline || !me.ModeOffline || len(me.Completion) != 1 || me.Completion[0].TaskID != id || me.Pending != 3 || requests.Load() != 0 {
		t.Fatal(me, requests.Load())
	}
	request(operation{Action: "setOffline", Value: json.RawMessage("false")})
	d.close()
	d = open()
	defer d.close()
	if d.offlineMode.Load() {
		t.Fatal("setting lost on restart")
	}
	request(operation{Action: "sync"})
	request(operation{Action: "cloud", Method: "GET", Path: "/api/me"})
	for range 2 {
		request(operation{Action: "sendProgress"})
	}
	me = request(operation{Action: "offlineMe"}).(offlineProfile)
	if me.Pending != 0 || checks.Load() != 1 || reading.Load() != 1 || completed.Load() != 1 || answered.Load() != 1 {
		t.Fatal(me, checks.Load(), reading.Load(), completed.Load(), answered.Load())
	}
}

func TestOfflineFallbackRequiresConnectivityFailure(t *testing.T) {
	ctx := t.Context()
	keyring.MockInit()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"code":"UNAUTHENTICATED","message":"expired"}`)
	}))
	defer srv.Close()
	d := quizDesktop(t, t.TempDir(), srv.URL)
	defer d.close()
	me := operation{Action: "cloud", Method: "GET", Path: "/api/me"}
	if _, err := d.Request(ctx, me); err == nil {
		t.Fatal("hid authorization error")
	}
	srv.Close()
	result, err := d.Request(ctx, me)
	if err != nil || !result.(offlineProfile).Offline || result.(offlineProfile).ModeOffline {
		t.Fatal(result, err)
	}
}
