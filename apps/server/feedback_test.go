package main

import (
	"allstack/internal/feedback"
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFeedbackInbox(t *testing.T) {
	a, h := testApp(t)
	admin := adminAccount(t, h).Token
	student := account(t, h, "feedback-learner").Token
	post := func(data any, want int) {
		body, _ := json.Marshal(data)
		req := httptest.NewRequest("POST", "/api/feedback", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("expected %d, got %d: %s", want, w.Code, w.Body.String())
		}
	}
	r := feedback.Report{ID: strings.Repeat("a", 32), Version: "26.12.25-beta.1", Kind: "crash", Category: "panic", Area: "startup", Platform: "windows-x64", OccurredAt: time.Now().Format(time.RFC3339), Frames: []string{"update.go:103"}}
	post(r, 201)
	post(r, 201)
	overview := expect[adminOverview](t, api(h, "GET", "/api/admin/overview", admin, nil), 200)
	if overview.Feedback != 1 {
		t.Fatal("overview double counted feedback")
	}
	r.ID = strings.Repeat("b", 32)
	post(r, 201)
	r.Frames = []string{"/Users/student/secret.go:1"}
	post(r, 400)
	r.Frames = nil
	r.Description = "password=SECRET"
	post(r, 400)
	post(map[string]any{"token": "private"}, 400)
	r.Kind = "manual"
	r.Category = "feedback"
	r.Description = ""
	post(r, 400)
	r.Description = "点击后白屏"
	r.ID = strings.Repeat("c", 32)
	post(r, 201)
	r.Kind = "ui"
	r.Category = "TypeError"
	r.Frames = []string{"index-Ab43d9c.js:12:389"}
	r.ID = strings.Repeat("d", 32)
	post(r, 201)
	path := "/api/admin/feedback"
	expect[failure](t, api(h, "GET", path, "", nil), 401)
	expect[failure](t, api(h, "GET", path, student, nil), 403)
	type feed struct {
		Total int
		Items []feedbackEntry
	}
	list := func(q string) feed { return expect[feed](t, api(h, "GET", path+q, admin, nil), 200) }
	all := list("?kind=crash&version=26.12.25-beta.1&limit=1")
	if all.Total != 2 || len(all.Items) != 1 || all.Items[0].Similar != 2 || len(all.Items[0].Frames) != 1 || list("").Total != 4 {
		t.Fatalf("unexpected results %#v", all)
	}
	update := map[string]string{"status": "resolved"}
	target := path + "/" + r.ID
	expect[failure](t, api(h, "PATCH", target, student, update), 403)
	expect[any](t, api(h, "PATCH", target, admin, update), 204)
	if list("?status=resolved").Total != 1 || list("?status=new").Total != 3 {
		t.Fatal("bad status")
	}
	if _, err := a.db.Exec("UPDATE feedback_reports SET created_at='2020-01-01' WHERE id=?", r.ID); err != nil {
		t.Fatal(err)
	}
	if list("").Total != 3 {
		t.Fatal("old report not pruned")
	}
	for range 21 {
		post(r, 201)
	}
	post(r, 429)
}
