package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"allstack/internal/worktree"
)

// Opt-in integration test with isolated storage. GitHub's API responses
// are fixtures. Do not add a fixture switch to the production server.
func TestStudentJourney(t *testing.T) {
	// Use separate learner stores. Passing the desktop smoke check now
	// grants the guest a completion which would merge into the next login.
	t.Run("catalog", func(t *testing.T) { runJourney(t, "smoke.mjs") })
	t.Run("assessment", func(t *testing.T) { runJourney(t, "phase1-smoke.mjs") })
}

func TestMentorJourney(t *testing.T) {
	runJourney(t, "mentor-smoke.mjs")
}

func TestTeamJourney(t *testing.T) {
	runJourney(t, "team-smoke.mjs")
}

func runJourney(t *testing.T, scripts ...string) {
	t.Helper()
	binary := os.Getenv("ALLSTACK_SMOKE_DESKTOP_BIN")
	if binary == "" {
		t.Skip("build both student UIs and set ALLSTACK_SMOKE_DESKTOP_BIN")
	}
	if !filepath.IsAbs(binary) {
		t.Fatal("use an absolute desktop binary path")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_STUDENT_DIR", filepath.Join(root, "apps/desktop/frontend/student-dist"))
	a, handler := testApp(t)
	if scripts[0] == "phase1-smoke.mjs" {
		publishReviewFixture(t, a, manualCostTask)
		publishOnlineFixture(t, a, "file-workspace")
	}
	sample := practiceSource()
	practiceDigest, err := worktree.DigestFiles(sample)
	if err != nil {
		t.Fatal(err)
	}
	apiRepo := githubFixtureFiles(t, sample)
	jsRepo := githubFixtureFiles(t, fixtureSource(t, filepath.Join(root, "examples/acceptance/browser/pass")))
	archive := archiveFiles(t, "exercise.txt", "归档练习")
	const archiveTree = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const computerAPI = "/repos/camp/work/git/"
	examples := filepath.Join(root, "examples/acceptance")
	const cssTree = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const webAPI = "/repos/camp/web/git/"
	layout := fixtureSource(t, filepath.Join(examples, "layout/pass"))
	repos := map[string]http.RoundTripper{}
	for id, folder := range map[string]string{"java": "replay/java-cost", "nginx-proxy": "replay/nginx"} {
		repos[id] = githubFixtureFiles(t, fixtureSource(t, filepath.Join(examples, folder)))
	}
	javaBad := fixtureSource(t, filepath.Join(examples, "replay/java-cost"))
	javaBad["Main.java"] = bytes.Replace(javaBad["Main.java"], []byte("* 2L"), []byte("* 2"), 1)
	site := http.FileServer(http.Dir(filepath.Join(examples, "replay/nginx/dist")))
	nginx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Allstack-Upstream", "127.0.0.1:8091")
			fmt.Fprint(w, `{"status":"ok"}`)
			return
		}
		site.ServeHTTP(w, r)
	}))
	defer nginx.Close()
	defaultRepo := a.github.client.Transport
	a.github.client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		for id, repo := range repos {
			if strings.HasPrefix(r.URL.Path, "/repos/camp/"+id+"/") {
				return repo.RoundTrip(r)
			}
		}
		switch {
		case strings.HasPrefix(r.URL.Path, "/repos/example/library-lab/"):
			return apiRepo.RoundTrip(r)
		case r.URL.Path == webAPI+"trees/"+testTree && r.URL.RawQuery == "":
			return treeResponse(t, map[string]any{"tree": []map[string]string{
				{"path": "js-form", "mode": "040000", "type": "tree", "sha": testTree},
				{"path": "css-layout", "mode": "040000", "type": "tree", "sha": cssTree},
			}}), nil
		case r.URL.Path == webAPI+"trees/"+cssTree || strings.HasPrefix(r.URL.Path, webAPI+"blobs/"):
			if object, ok := evidenceObject(r, layout); ok {
				return treeResponse(t, object), nil
			}
			return jsRepo.RoundTrip(r)
		case strings.HasPrefix(r.URL.Path, "/repos/camp/web/"):
			return jsRepo.RoundTrip(r)
		case r.URL.Path == computerAPI+"trees/"+testTree && r.URL.RawQuery == "":
			// Both assignments share a stage repository, with distinct trees.
			return treeResponse(t, map[string]any{"tree": []map[string]string{
				{"path": "file-workspace", "mode": "040000", "type": "tree", "sha": testTree},
				{"path": "archive-exercise", "mode": "040000", "type": "tree", "sha": archiveTree},
			}}), nil
		case r.URL.Path == computerAPI+"trees/"+archiveTree || strings.HasPrefix(r.URL.Path, computerAPI+"blobs/"):
			if object, ok := evidenceObject(r, archive); ok {
				return treeResponse(t, object), nil
			}
		}
		return defaultRepo.RoundTrip(r)
	})
	if os.Getenv("ALLSTACK_SMOKE_REPLAY") != "1" {
		a.replayer = replayFunc(testVerdict)
	}
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() { defer close(stopped); a.replayWorker(ctx) }()
	defer func() { cancel(); <-stopped }()
	mux := http.NewServeMux()
	mux.Handle("/api/", handler)
	mux.Handle("/learn/", handler)
	mux.Handle("/", http.FileServer(http.Dir(filepath.Join(root, "apps/admin/dist"))))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	local := "http://" + addr
	proc := exec.CommandContext(t.Context(), binary, "--web", addr)
	proc.Dir = root
	proc.Env = append(os.Environ(), "ALLSTACK_LOCAL_DIR="+t.TempDir(), "ALLSTACK_API="+srv.URL)
	proc.Stderr = os.Stderr
	if err = proc.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		client := &http.Client{Timeout: 5 * time.Second}
		if resp, err := client.Post(local+"/_apprentice", "application/json", bytes.NewBufferString(`{"action":"logout"}`)); err == nil {
			resp.Body.Close()
		}
		proc.Process.Kill()
		proc.Wait()
	}()
	for i := 0; ; i++ {
		if r, err := http.Get(local); err == nil {
			r.Body.Close()
			break
		}
		if i > 150 {
			t.Fatal("desktop launch timed out")
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, name := range scripts {
		if name == "typing-smoke.mjs" {
			learner := account(t, handler, "review_guest")
			now := time.Now()
			// The older review comes first, even though "a" precedes it in the dictionary.
			if _, err := a.db.Exec(`INSERT INTO typing_reviews(user_id,word,step,due_ms,updated_ms)
				VALUES(?,'a',1,?,?),(?,'abandon',0,?,?),(?,'ice-cream',0,?,?)`,
				learner.User.ID, now.Add(-time.Minute).UnixMilli(), now.Add(-24*time.Hour-time.Minute).UnixMilli(),
				learner.User.ID, now.Add(-5*time.Minute).UnixMilli(), now.Add(-15*time.Minute).UnixMilli(),
				learner.User.ID, now.Add(-time.Second).UnixMilli(), now.Add(-10*time.Minute-time.Second).UnixMilli()); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.CommandContext(t.Context(), "node", filepath.Join(root, "scripts", name))
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "SMOKE_PRACTICE_DIGEST="+practiceDigest,
			"SMOKE_WORKDIR="+writeFixtureDirectory(t, "file-workspace", exampleFiles()), "SMOKE_DIGEST="+exampleDigest(t),
			"SMOKE_DESKTOP="+local, "SMOKE_API="+srv.URL, "SMOKE_ADMIN_USERNAME=owner", "SMOKE_ADMIN_PASSWORD="+testPassword,
			"SMOKE_ADMIN_URL=", "SMOKE_SCREENSHOT=")
		if name == "phase1-smoke.mjs" {
			broken := archiveFiles(t, "exercise.txt", "归档练习")
			broken["restored/exercise.txt"] = []byte("归档练笔")
			cmd.Env = append(cmd.Env, "SMOKE_NGINX="+nginx.URL, "SMOKE_JAVA_BAD="+writeFixtureDirectory(t, "java-cost", javaBad), "SMOKE_ARCHIVE_BAD="+writeFixtureDirectory(t, "archive-exercise", broken),
				"SMOKE_ARCHIVE_GOOD="+writeFixtureDirectory(t, "archive-exercise", archive))
		}
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err = cmd.Run(); err != nil {
			t.Fatal(name, err)
		}
	}
}

// The fixture uses the same source address, production password cost and
// actual account/session/organization handlers for a full class.
func TestClassroomJourney(t *testing.T) {
	if os.Getenv("ALLSTACK_SMOKE_DESKTOP_BIN") == "" {
		t.Skip("opt-in classroom integration test")
	}
	a, h := testApp(t)
	mentor := adminAccount(t, h)
	org := expect[organization](t, api(h, "POST", "/api/organizations", mentor.Token, map[string]string{"title": "实训班", "kind": "class"}), 201)
	path := "/api/organizations/" + org.ID
	id := "file-workspace"
	expect[taskAssignment](t, api(h, "PUT", path+"/assignments/"+id, mentor.Token, nil), 200)
	want := map[string]bool{mentor.User.ID: true}
	for i := range 31 {
		name := fmt.Sprintf("student-%02d", i)
		guest := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
		c := credentials{Username: name, Password: testPassword, GuestToken: guest.Token}
		expect[loginResult](t, api(h, "POST", "/api/auth/register", "", c), 201)
		c.GuestToken = ""
		user := expect[loginResult](t, api(h, "POST", "/api/auth/login", "", c), 200)
		want[user.User.ID] = true
		expect[organization](t, api(h, "POST", "/api/organizations/join", user.Token, map[string]string{"inviteCode": org.InviteCode}), 200)
		expect[any](t, api(h, "PUT", checkURL, user.Token, passingReport(t, a, id)), 204)
	}
	for _, offset := range []string{"0", "20"} {
		type roster struct {
			Members     []membership
			MemberCount int
		}
		r := expect[roster](t, api(h, "GET", path+"?taskId="+id+"&limit=20&memberOffset="+offset, mentor.Token, nil), 200)
		if r.MemberCount != 32 {
			t.Fatalf("missing class members: %d", r.MemberCount)
		}
		for _, m := range r.Members {
			if !want[m.UserID] || m.UserID != mentor.User.ID && m.WorkStatus != "completed" {
				t.Fatalf("unexpected roster entry %+v", m)
			}
			delete(want, m.UserID)
		}
	}
	if len(want) != 0 {
		t.Fatalf("incomplete roster: %d missing", len(want))
	}
}

// Opt in to read-only checks against the public GitHub API. Never use a
// developer's token, real student work or a persistent DB for this test.
func TestTeamPublicCommit(t *testing.T) {
	if os.Getenv("ALLSTACK_SMOKE_GITHUB") != "1" {
		t.Skip("set ALLSTACK_SMOKE_GITHUB=1 to check public GitHub metadata")
	}
	const base = "https://github.com/octocat/Hello-World/commit/"
	const sha = "7fd1a60b01f91b314f59955a4e4d4e80d8edf11d"
	w := setupJobWorkspace(t)
	w.a.github = newGitHub("", "")
	w.begin(t)
	w.step(t, w.leader, "contribute", jobProof("测试记录 A"), "working")
	w.step(t, w.member, "contribute", jobProof("测试记录 B"), "working")
	input := jobPayload{"summary": "公开示例元数据联调", "testNotes": "只核验仓库与提交，不作为业务验收依据。"}
	input["commitUrl"] = base + "0000000000000000000000000000000000000000"
	w.reject(t, w.leader, "deliver", input, 422)
	input["commitUrl"] = base + sha
	w.step(t, w.leader, "deliver", input, "submitted")
	if len(w.job.Deliveries) != 1 || w.job.Deliveries[0].CommitSHA != sha || w.job.Deliveries[0].RepositoryID <= 0 || w.job.Deliveries[0].Review != nil {
		t.Fatal("expected only the verified version, awaiting human review")
	}
}

func TestTypingJourney(t *testing.T) {
	runJourney(t, "typing-smoke.mjs")
}

func TestMicroJourney(t *testing.T) {
	runJourney(t, "micro-smoke.mjs")
}
