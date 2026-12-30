package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Disposable, loopback-only workshop. Uses the ordinary role, delivery and
// acceptance handlers in a temporary database. Nothing here ships in the API.
func TestTryJobMatching(t *testing.T) {
	if os.Getenv("ALLSTACK_TRY_JOB_MATCH") != "1" {
		t.Skip("opt in with scripts/try-job-match.command")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_STUDENT_DIR", filepath.Join(root, "apps/desktop/frontend/student-dist"))
	dir := filepath.Join(root, "apps/admin/dist")
	html, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal("请先构建管理后台", err)
	}
	w := setupJobWorkspace(t)
	w.begin(t)
	w.firstTeamDelivery(t)
	w.step(t, w.publisher, "review", jobAssessment(1, false), "changes_requested")
	w.step(t, w.member, "contribute", jobProof("补充接口空结果回归测试"), "changes_requested")
	w.step(t, w.leader, "deliver", jobRevision(strings.Repeat("b", 40)), "submitted")
	w.step(t, w.publisher, "review", jobAssessment(2, true), "accepted")
	// A third student has worked on the same project but only in the UI.
	other := *w
	other.member = w.outsider
	other.group = other.createTeam(t, "group", "前端协作组", w.leader, w.outsider)
	sample := bookJob()
	sample["title"] = "图书馆移动端适配"
	sample["milestones"] = []jobPayload{
		{"title": "查询表单", "criteria": "页面适配移动端", "skills": []string{"frontend"}},
		{"title": "结果页", "criteria": "显示空列表", "skills": []string{"frontend"}},
	}
	other.job = expect[jobView](t, api(w.h, "POST", "/api/jobs", w.publisher.Token, sample), 201)
	other.step(t, w.leader, "claim", jobPayload{"groupId": other.group.ID}, "planning")
	duties := other.duties()
	duties[1]["duty"] = "前端结果页和空状态"
	other.step(t, w.leader, "plan", jobPayload{"members": duties}, "planning")
	other.step(t, w.leader, "confirm", nil, "planning")
	other.step(t, w.outsider, "confirm", nil, "working")
	other.step(t, w.leader, "contribute", jobProof("查询表单适配"), "working")
	other.step(t, w.outsider, "contribute", jobProof("实现结果页面"), "working")
	other.step(t, w.leader, "deliver", jobRevision(strings.Repeat("c", 40)), "submitted")
	other.step(t, w.publisher, "review", jobAssessment(1, true), "accepted")

	// Set up an open follow-up job with three eligible students so visitors
	// can exercise both an existing team and a newly formed project team.
	expect[organization](t, api(w.h, "POST", "/api/organizations/join", w.outsider.Token, jobPayload{"inviteCode": w.group.InviteCode}), 200)
	next := bookJob()
	next["title"] = "馆藏检索二期 · 组队演练"
	next["milestones"] = []jobPayload{
		{"title": "筛选页面", "criteria": "空结果保留查询条件", "skills": []string{"frontend"}},
		{"title": "查询接口与回归测试", "criteria": "库存为零时返回空列表并通过接口测试", "skills": []string{"backend", "testing"}},
	}
	expect[jobView](t, api(w.h, "POST", "/api/jobs", w.admin.Token, next), 201)
	mux := http.NewServeMux()
	mux.Handle("/api/", w.h)
	mux.Handle("/learn/", w.h)
	mux.Handle("/assets/", http.FileServer(http.Dir(dir)))
	banner := `<div style="background:#ffefc7;color:#422900;font:14px/1.6 system-ui;padding:8px 16px;text-align:center">本机演练库 · 模拟 GitHub · 2 小时后清空，请勿输入真实信息　｜　演练账号 <b>owner</b>　密码 <b>` + testPassword + `</b>　｜　小组任务 → 馆藏检索二期 · 组队演练 → 选择 2 人 → 查看推荐 → 勾选候补并发出邀请<br><a href="/learn/" target="_blank" rel="noopener">打开学生端</a>　组长 team-leader · 组员 team-member · 候补 another-team　演练密码相同，请依次切换账号</div>`
	mux.HandleFunc("GET /{$}", func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "text/html; charset=utf-8")
		rw.Header().Set("Content-Security-Policy", "connect-src 'self'; frame-ancestors 'none'")
		fmt.Fprint(rw, strings.Replace(string(html), "<body>", "<body>"+banner, 1))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Println("本机演练地址", srv.URL, "　按 Control+C 结束，最多运行两小时。")
	if os.Getenv("ALLSTACK_OPEN_DEMO") == "1" {
		_ = exec.Command("open", srv.URL).Run()
	}
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Hour):
	}
}
