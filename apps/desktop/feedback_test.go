package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCrashMonitorAndPrivacy(t *testing.T) {
	root := t.TempDir()
	t.Setenv("ALLSTACK_LOCAL_DIR", root)
	done := startCrashMonitor()
	done(nil)
	if len(crashReports(root)) != 0 {
		t.Fatal("normal shutdown reported as crash")
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	cmd.Env = append(os.Environ(), "YIHANG_TEST_PANIC_CHILD=1")
	if err := cmd.Run(); err == nil {
		t.Fatal("fixture did not panic")
	}
	for n := 0; n < 100 && len(crashReports(root)) == 0; n++ {
		time.Sleep(time.Millisecond * 30)
	}
	reports := crashReports(root)
	if len(reports) != 1 || reports[0].Category != "panic" || len(reports[0].Frames) == 0 {
		t.Fatalf("missing crash %#v", reports)
	}
	data, err := os.ReadFile(filepath.Join(root, "diagnostics", reports[0].ID+".json"))
	if err != nil || strings.Contains(string(data), "do-not-store") || strings.Contains(string(data), "/") || strings.Contains(string(data), "TestUser") {
		t.Fatal("leaked crash text or paths", err)
	}
	d := &Desktop{root: root}
	if _, err := d.Request(t.Context(), operation{Action: "discardCrash", Key: "../personal"}); err == nil {
		t.Fatal("allowed unsafe path")
	}
	if _, err := d.Request(t.Context(), operation{Action: "discardCrash", Key: reports[0].ID}); err != nil || len(crashReports(root)) > 0 {
		t.Fatal("discard", err)
	}
	for i := 0; i < 7; i++ {
		captureCrash(root, strings.NewReader(""))
	}
	if len(crashReports(root)) != maxNativeReports {
		t.Fatal("unbounded crash files")
	}
}

func TestFeedbackIsAnonymousAndRespectsOfflineMode(t *testing.T) {
	root := t.TempDir()
	captureCrash(root, strings.NewReader("startup"))
	r := crashReports(root)[0]
	data, _ := json.Marshal(r)
	sent := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.URL.Path != "/api/feedback" || r.Method != "POST" {
			t.Error("unexpected request")
		}
		sent++
		w.WriteHeader(201)
	}))
	defer s.Close()
	remote, _ := url.Parse(s.URL)
	d := &Desktop{root: root, client: s.Client(), cloud: remote, token: "private"}
	d.offlineMode.Store(true)
	op := operation{Action: "sendFeedback", Value: data}
	if _, err := d.Request(t.Context(), op); !errors.Is(err, errOfflineMode) || sent != 0 {
		t.Fatal("offline submission", err)
	}
	d.offlineMode.Store(false)
	if _, err := d.Request(t.Context(), op); err != nil || sent != 1 {
		t.Fatal("send", err)
	}
}
