package main

import (
	"context"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Like the team workshop, this runs only as an opt-in test on loopback.
// Each tab signs in to a different, disposable learner account.
func TestTryMentors(t *testing.T) {
	if os.Getenv("ALLSTACK_TRY_MENTORS") != "1" {
		t.Skip("opt in with scripts/try-mentors.command")
	}
	site, err := filepath.Abs("../desktop/frontend/student-dist")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(site, "index.html")); err != nil {
		t.Fatal("请先构建学生网页", err)
	}
	t.Setenv("APP_STUDENT_DIR", site)
	t.Setenv("APP_ALLOWED_ORIGINS", "")
	t.Setenv("APP_ADMIN_DIR", "")
	a, h := testApp(t)
	learners := map[string]loginResult{}
	for name, xp := range map[string]int{
		"river": 35, "maple_one": 100, "maple_two": 140, "leaf_one": 35, "leaf_two": 10,
		"maple": 80, "maple_sky": 120, "leaf": 30, "leaf_sun": 30, "spring": 60, "bamboo": 5,
	} {
		person := account(t, h, name)
		addMentorTestXP(t, a, person.User.ID, xp)
		learners[name] = person
	}
	admin := adminAccount(t, h)
	addMentorTestXP(t, a, admin.User.ID, 60)
	publishReviewFixture(t, a, manualCostTask)
	passMentorTask(t, a, learners["river"], manualCostTask) // 35 + 25 = 60 XP
	connect := func(student, mentor string, confirm bool) {
		s, m := learners[student], learners[mentor]
		expect[mentorRelation](t, api(h, "POST", "/api/mentors", s.Token, map[string]string{"userId": m.User.ID}), 201)
		if confirm {
			expect[any](t, api(h, "PATCH", "/api/mentors/"+s.User.ID, m.Token, map[string]string{"status": "confirmed"}), 200)
		}
	}
	connect("river", "maple_one", true)
	connect("river", "maple_two", true)
	connect("leaf_one", "river", true)
	connect("leaf_two", "river", true)
	connect("bamboo", "river", false)

	// Real routing and grading on a disposable fixture. The three submissions
	// use the same task version but belong to different priority tiers.
	expect[any](t, api(h, "PUT", "/api/admin/users/"+learners["maple"].User.ID+"/review-tasks", admin.Token, map[string]any{"taskIds": []string{manualCostTask}}), 204)
	for _, example := range []struct{ name, source string }{{"leaf_one", "mentor"}, {"leaf", "peer"}, {"spring", "course"}} {
		input := sampleSubmission(manualCostTask, "demo-review-"+example.name, "https://github.com/learner/course", manualCostTask)
		input.Notes = "本机演练 · 已验证第 7 天和第 8 天的计费边界。可填写 60、20、10、10 和评审意见，再点「通过」。"
		input.AINotes = "演练样例，提交版本由本机模拟。"
		work := expect[submission](t, api(h, "POST", "/api/submissions", learners[example.name].Token, input), 201)
		if work.ReviewSource != example.source {
			t.Fatalf("unexpected review source %s for %s", work.ReviewSource, example.name)
		}
	}

	page := template.Must(template.ParseFiles("testdata/mentor-demo.html"))
	mux := http.NewServeMux()
	mux.Handle("/api/", h)
	mux.Handle("/learn/", h)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
		if err := page.Execute(w, testPassword); err != nil {
			t.Error(err)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Println("本机师徒演练", srv.URL, "　按 Control+C 结束，最多运行两小时。")
	if os.Getenv("ALLSTACK_OPEN_DEMO") == "1" {
		_ = exec.Command("open", srv.URL).Run()
	}
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Hour):
	}
}
