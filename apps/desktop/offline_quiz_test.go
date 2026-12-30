package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"allstack/content/seed"
	"allstack/internal/content"

	"github.com/zalando/go-keyring"
)

const firstQuizPath = "/api/micro/workspace-folders"

func TestPracticeWhileGuestConnectionPending(t *testing.T) {
	keyring.MockInit()
	started, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/guest" {
			close(started)
			<-release
			_, _ = w.Write([]byte(`{"token":"t","user":{"id":"visitor","role":"guest"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"visitor","role":"guest"}`))
	}))
	defer server.Close()
	d := quizDesktop(t, t.TempDir(), server.URL)
	defer d.close()
	remote := make(chan error, 1)
	go func() {
		_, err := d.cloudCall(t.Context(), "GET", "/api/me", nil)
		remote <- err
	}()
	select {
	case <-started:
	case err := <-remote:
		t.Fatalf("guest connection ended unexpectedly %v", err)
	}
	local := make(chan error, 1)
	go func() {
		task := d.offlineTasks["workspace-folders"]
		state, err := d.offlineQuiz(t.Context(), "GET", firstQuizPath, nil)
		if err == nil {
			in := quizPayload(state.(offlineQuizState).TaskVersion, 0, task.Quiz[0].Answers[0])
			_, err = d.offlineQuiz(t.Context(), "POST", firstQuizPath+"/answer", in)
		}
		local <- err
	}()
	select {
	case err := <-local:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(2 * time.Second):
		t.Error("waiting for the server blocked local practice")
	}
	close(release)
	if err := <-remote; err != nil {
		t.Fatal(err)
	}
	if d.currentProfile() != "visitor" || quizGet(t, d, firstQuizPath).NextIndex != 1 {
		t.Fatal("guest did not inherit offline answer")
	}
}

func quizDesktop(t *testing.T, root, endpoint string) *Desktop {
	t.Helper()
	d, err := newDesktop(t.Context(), root, endpoint, "")
	if err != nil {
		t.Fatal(err)
	}
	// Source checkouts can run without generated assets.
	var catalog struct{ Tasks []content.Record }
	if err := json.Unmarshal([]byte(seed.Data), &catalog); err != nil {
		t.Fatal(err)
	}
	d.offlineTasks = map[string]content.Record{}
	for _, task := range catalog.Tasks {
		if task.Kind == "micro" {
			d.offlineTasks[task.ID] = task
		}
	}
	return d
}

func quizPayload(version int64, index int, answer string) json.RawMessage {
	raw, _ := json.Marshal(quizAnswer{TaskVersion: version, QuestionIndex: &index, Answer: answer})
	return raw
}

func quizGet(t *testing.T, d *Desktop, path string) offlineQuizState {
	t.Helper()
	v, err := d.offlineQuiz(t.Context(), "GET", path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return v.(offlineQuizState)
}

func quizTry(t *testing.T, d *Desktop, path string, v int64, i int, a string) offlineQuizResult {
	t.Helper()
	value, err := d.offlineQuiz(t.Context(), "POST", path+"/answer", quizPayload(v, i, a))
	if err != nil {
		t.Fatal(err)
	}
	return value.(offlineQuizResult)
}

func TestOfflineQuizCatalog(t *testing.T) {
	keyring.MockInit()
	d := quizDesktop(t, t.TempDir(), "http://127.0.0.1:1")
	defer d.close()
	ctx := t.Context()
	public, err := d.cache.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, task := range public.Upserts["tasks"] {
		if task.Kind != "micro" {
			continue
		}
		for i, q := range d.offlineTasks[task.ID].Quiz {
			if len(task.Quiz[i].Answers) > 0 || task.Quiz[i].Explanation != "" {
				t.Fatal("grading keys exposed in public catalog")
			}
			out := quizTry(t, d, "/api/micro/"+task.ID, task.TaskVersion, i, " "+q.Answers[0]+" ")
			finished := i+1 == len(task.Quiz)
			if !out.Offline || !out.Correct || out.NextIndex != i+1 || out.Feedback != q.Explanation || out.AwardedXP != 0 || out.Completed != finished || out.FirstCompletion != finished {
				t.Fatalf("wrong feedback for %s/%d: %+v", task.ID, i, out)
			}
			count++
		}
	}
	s, err := d.quizSummary(ctx)
	if err != nil || count == 0 || s.Pending != count || len(s.Completion) != len(d.offlineTasks) || len(s.Progress) != len(s.Completion) || len(s.Practice.RetryTaskIDs) != 0 {
		t.Fatalf("summary %+v %v", s, err)
	}
	t.Logf("completed %d lessons, %d answers pending", len(s.Completion), s.Pending)
}

func TestOfflineQuizRetryPersistenceAndIsolation(t *testing.T) {
	keyring.MockInit()
	ctx, root := t.Context(), t.TempDir()
	open := func() *Desktop { return quizDesktop(t, root, "http://127.0.0.1:1") }
	d := open()
	p := firstQuizPath
	v := quizGet(t, d, p).TaskVersion
	for _, invalid := range []json.RawMessage{quizPayload(v+1, 0, "file-workspace"), quizPayload(v, 1, "assets"), quizPayload(v, 0, "unknown"), quizPayload(v, -1, "notes"), quizPayload(v, 0, "   "), json.RawMessage(`{"taskVersion":1,"answer":"file-workspace"}`)} {
		if _, err := d.offlineQuiz(ctx, "POST", p+"/answer", invalid); err == nil {
			t.Errorf("accepted %s", invalid)
		}
	}
	wrong := quizTry(t, d, p, v, 0, "notes")
	if wrong.Correct || wrong.Feedback != d.offlineTasks["workspace-folders"].Quiz[0].Hint || !slices.Equal(wrong.Practice.RetryTaskIDs, []string{"workspace-folders"}) {
		t.Fatal(wrong)
	}
	quizTry(t, d, p, v, 0, "file-workspace")
	d.close()
	d = open()
	if state := quizGet(t, d, p); state.NextIndex != 1 || state.Completed {
		t.Fatal(state)
	}
	quizTry(t, d, p, v, 1, "assets")
	out := quizTry(t, d, p, v, 2, "把 assets 移到 notes 的上一层")
	if !out.FirstCompletion || out.AwardedXP != 0 || out.Practice.Today != 1 || out.Practice.Streak != 1 {
		t.Fatal(out)
	}
	quizTry(t, d, p, v, 1, "assets.txt")
	d.close()
	d = open()
	defer d.close()
	if state := quizGet(t, d, p); !state.Completed || state.RetryIndex == nil || *state.RetryIndex != 1 {
		t.Fatal(state)
	}
	if err := d.setSession(ctx, json.RawMessage(`{"token":"guest","user":{"id":"visitor","role":"guest"}}`), true); err != nil {
		t.Fatal(err)
	}
	if err := d.setSession(ctx, json.RawMessage(`{"token":"student","user":{"id":"learner","role":"student"}}`), true); err != nil {
		t.Fatal(err)
	}
	fixed := quizTry(t, d, p, v, 1, "assets")
	if !fixed.Correct || fixed.FirstCompletion || len(fixed.Practice.RetryTaskIDs) != 0 || !fixed.Completed {
		t.Fatal(fixed)
	}
	if s, err := d.quizSummary(ctx); err != nil || s.Pending != 6 {
		t.Fatalf("lost answers after adoption: %+v %v", s, err)
	}
	if _, err := d.Request(ctx, operation{Action: "logout"}); err != nil {
		t.Fatal(err)
	}
	if s, err := d.quizSummary(ctx); err != nil || s.Pending != 0 || len(s.Progress) != 0 {
		t.Fatalf("leaked answers to logged out profile: %+v %v", s, err)
	}
}

func TestOfflineQuizContinueOnlineState(t *testing.T) {
	keyring.MockInit()
	d := quizDesktop(t, t.TempDir(), "http://127.0.0.1:1")
	defer d.close()
	ctx := t.Context()
	p := firstQuizPath
	v := quizGet(t, d, p).TaskVersion
	state := offlineQuizState{TaskVersion: v, NextIndex: 1}
	data, _ := json.Marshal(state)
	if err := d.rememberQuiz(ctx, "offline", "GET", p, nil, data); err != nil {
		t.Fatal(err)
	}
	data, _ = json.Marshal(offlineQuizResult{offlineQuizState: state})
	if err := d.rememberQuiz(ctx, "offline", "POST", p+"/answer", quizPayload(v, 1, "assets.txt"), data); err != nil {
		t.Fatal(err)
	}
	if s, err := d.quizSummary(ctx); err != nil || s.Pending != 0 || len(s.Practice.RetryTaskIDs) != 1 {
		t.Fatalf("lost online progress: %+v %v", s, err)
	}
	got := quizTry(t, d, p, v, 1, "assets")
	if got.NextIndex != 2 || len(got.Practice.RetryTaskIDs) != 0 {
		t.Fatal(got)
	}
}

func TestOfflineQuizOrderedSync(t *testing.T) {
	keyring.MockInit()
	var mu sync.Mutex
	var received []int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var input quizAnswer
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if r.Method != "POST" || r.URL.Path != firstQuizPath+"/answer" || r.Header.Get("Authorization") != "Bearer visitor-token" || decoder.Decode(&input) != nil || input.TaskVersion != 7 || input.QuestionIndex == nil {
			t.Error("unexpected sync request")
			w.WriteHeader(400)
			return
		}
		i := *input.QuestionIndex
		received = append(received, i)
		if len(received) == 2 {
			w.WriteHeader(503)
			return
		}
		_ = json.NewEncoder(w).Encode(offlineQuizResult{offlineQuizState: offlineQuizState{TaskVersion: 7, NextIndex: i + 1, Completed: i == 2}, Correct: true, FirstCompletion: i == 2})
	}))
	defer server.Close()
	ctx, root := t.Context(), t.TempDir()
	d := quizDesktop(t, root, server.URL)
	v := quizGet(t, d, firstQuizPath).TaskVersion
	for i, q := range d.offlineTasks["workspace-folders"].Quiz {
		quizTry(t, d, firstQuizPath, v, i, q.Answers[0])
	}
	other := "/api/micro/first-note"
	quizTry(t, d, other, quizGet(t, d, other).TaskVersion, 0, d.offlineTasks["first-note"].Quiz[0].Answers[0])
	if err := d.setSession(ctx, json.RawMessage(`{"token":"visitor-token","user":{"id":"visitor","role":"guest"}}`), true); err != nil {
		t.Fatal(err)
	}
	_, err := d.catalog.ExecContext(ctx, `UPDATE content_cache_state SET version=42,has_preview=0;
UPDATE content_cache_records SET payload=json_set(payload,'$.taskVersion',7) WHERE kind='tasks' AND id='workspace-folders';
UPDATE content_cache_records SET payload=json_set(payload,'$.quiz[0].prompt','a different question') WHERE kind='tasks' AND id='first-note';`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.offlineQuiz(ctx, "GET", other, nil); err == nil || !strings.Contains(err.Error(), "联网") {
		t.Fatal("graded changed questions")
	}
	if err := d.syncQuiz(ctx); err == nil {
		t.Fatal("missed interruption")
	}
	if s, err := d.quizSummary(ctx); err != nil || s.Pending != 3 || len(s.Completion) != 1 {
		t.Fatalf("bad interrupted state: %+v %v", s, err)
	}
	d.close()
	d = quizDesktop(t, root, server.URL)
	defer d.close()
	for range 2 {
		if err := d.syncQuiz(ctx); err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(received, []int{0, 1, 1, 2}) {
		t.Fatal(received)
	}
	if s, err := d.quizSummary(ctx); err != nil || s.Pending != 0 || len(s.Completion) != 1 || s.Completion[0].TaskVersion != 7 {
		t.Fatalf("bad final state: %+v %v", s, err)
	}
}
