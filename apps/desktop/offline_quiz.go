package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"allstack/internal/content"
)

// Only the WebView's usual state and feedback leave Go. A correct answer on
// this device is provisional. The server re-grades each answer and awards XP.
type offlineQuizState struct {
	TaskVersion int64 `json:"taskVersion"`
	NextIndex   int   `json:"nextIndex"`
	Completed   bool  `json:"completed"`
	RetryIndex  *int  `json:"retryIndex,omitempty"`
	Offline     bool  `json:"offline"`
}

type offlineQuizResult struct {
	offlineQuizState
	Correct         bool                `json:"correct"`
	Feedback        string              `json:"feedback"`
	AwardedXP       int                 `json:"awardedXp"`
	FirstCompletion bool                `json:"firstCompletion"`
	Practice        offlineQuizPractice `json:"practice"`
}

type offlineQuizTask struct {
	TaskID      string `json:"taskId"`
	TaskVersion int64  `json:"taskVersion"`
}

type offlineQuizPractice struct {
	Today        int      `json:"today"`
	Streak       int      `json:"streak"`
	RetryTaskIDs []string `json:"retryTaskIds"`
}

type offlineQuizSummary struct {
	Progress   []offlineQuizTask   `json:"progress"`
	Completion []offlineQuizTask   `json:"completion"`
	Practice   offlineQuizPractice `json:"practice"`
	Pending    int                 `json:"pending"`
}

type quizAnswer struct {
	TaskVersion   int64  `json:"taskVersion"`
	QuestionIndex *int   `json:"questionIndex"`
	Answer        string `json:"answer"`
}

// Each unsent attempt gets its own settings key. Store.Adopt can move them
// to a returning student even when both profiles have tried the same lesson.
// '@' is outside the key alphabet accepted by the generic WebView save API.
const (
	quizSeen  = "@quiz/confirmed/"
	quizQueue = "@quiz/pending/"
)

type quizAttempt struct {
	TaskID    string
	Questions string
	At        int64
	Input     quizAnswer
	key       string
}

type quizCheckpoint struct {
	Questions string
	Version   int64
	Next      int
	Retry     [6]bool // the catalog accepts at most six questions per lesson
	Updated   int64
	FirstDay  string
}

type quizLesson struct {
	quizCheckpoint
	questions []content.MicroQuestion
}

type quizBook struct {
	lessons map[string]*quizLesson
	queue   []quizAttempt
}

func quizRoute(method, path string) (string, bool) {
	id, ok := strings.CutPrefix(path, "/api/micro/")
	if !ok {
		return "", false
	}
	switch method {
	case "GET":
	case "POST":
		id, ok = strings.CutSuffix(id, "/answer")
	default:
		return "", false
	}
	return id, ok && id != "" && !strings.ContainsAny(id, "/?#")
}

// Match the exact public question sequence. A fresh service can assign a
// different version to the same built-in lesson, and two services can use
// the same ID and version for completely different questions.
func (d *Desktop) quizBook(ctx context.Context, profile string) (quizBook, error) {
	book := quizBook{lessons: map[string]*quizLesson{}}
	catalog, err := d.cache.List(ctx)
	if err != nil {
		return book, err
	}
	for _, task := range catalog.Upserts["tasks"] {
		source, ok := d.offlineTasks[task.ID]
		if !ok || task.Kind != "micro" || len(task.Quiz) == 0 || len(source.Quiz) != len(task.Quiz) {
			continue
		}
		// A correction to an answer key can leave the public question text
		// unchanged. Official packages and their single server share versions.
		if officialBuild && d.release > 0 && source.TaskVersion != task.TaskVersion {
			continue
		}
		matches := true
		for i, q := range source.Quiz {
			p := task.Quiz[i]
			if len(q.Answers) == 0 || q.Type != p.Type || q.Prompt != p.Prompt || q.Snippet != p.Snippet || !slices.Equal(q.Options, p.Options) {
				matches = false
				break
			}
		}
		if !matches {
			continue
		}
		public, _ := json.Marshal(task.Quiz)
		book.lessons[task.ID] = &quizLesson{
			quizCheckpoint: quizCheckpoint{Version: task.TaskVersion, Questions: fmt.Sprintf("%x", sha256.Sum256(public))},
			questions:      source.Quiz,
		}
	}
	rows, err := d.store.DB.QueryContext(ctx, `SELECT key,value FROM settings WHERE profile=? AND key GLOB '@quiz/*' ORDER BY key`, profile)
	if err != nil {
		return book, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var data []byte
		if err := rows.Scan(&key, &data); err != nil {
			return book, err
		}
		if id, ok := strings.CutPrefix(key, quizSeen); ok {
			var state quizCheckpoint
			if err := json.Unmarshal(data, &state); err != nil {
				return book, err
			}
			if lesson := book.lessons[id]; lesson != nil && state.Questions == lesson.Questions && state.Version == lesson.Version {
				lesson.quizCheckpoint = state
			}
		} else if strings.HasPrefix(key, quizQueue) {
			var attempt quizAttempt
			if err := json.Unmarshal(data, &attempt); err != nil {
				return book, err
			}
			attempt.key = key
			book.queue = append(book.queue, attempt)
		}
	}
	return book, rows.Err()
}

func (l *quizLesson) state() offlineQuizState {
	s := offlineQuizState{TaskVersion: l.Version, NextIndex: l.Next, Completed: l.Next == len(l.questions), Offline: true}
	if s.Completed {
		if i := slices.Index(l.Retry[:], true); i >= 0 {
			s.RetryIndex = &i
		}
	}
	return s
}

func quizDay(at int64) time.Time {
	return time.Unix(0, at).UTC().Add(8 * time.Hour)
}

func (l *quizLesson) grade(in quizAnswer, at int64) (offlineQuizResult, error) {
	var out offlineQuizResult
	if in.TaskVersion != l.Version {
		return out, errors.New("本关已更新，请重新进入后答题。")
	}
	if in.QuestionIndex == nil || *in.QuestionIndex < 0 || *in.QuestionIndex >= len(l.questions) || in.Answer == "" || utf8.RuneCountInString(in.Answer) > 200 {
		return out, errors.New("请检查题号并填写 1 至 200 个字的答案。")
	}
	i := *in.QuestionIndex
	if i > l.Next {
		return out, errors.New("请先答对前面的题目。")
	}
	q := l.questions[i]
	if q.Type == "choice" && !q.HasOption(in.Answer) {
		return out, errors.New("请选择题目中的一个选项。")
	}
	out.Correct = q.Correct(in.Answer)
	l.Updated = at
	l.Retry[i] = !out.Correct
	out.Feedback = q.Hint
	if out.Correct {
		out.Feedback = q.Explanation
		if i == l.Next {
			l.Next++
			if l.Next == len(l.questions) {
				l.FirstDay = quizDay(at).Format(time.DateOnly)
				out.FirstCompletion = true
			}
		}
	}
	out.offlineQuizState = l.state()
	return out, nil
}

// Overlay the unsent suffix for local display only. A checkpoint always
// represents the last server response, never a guess at the server's state.
func (b quizBook) applyPending() {
	for _, a := range b.queue {
		l := b.lessons[a.TaskID]
		if l != nil && l.Questions == a.Questions {
			a.Input.TaskVersion = l.Version
			_, _ = l.grade(a.Input, a.At)
		}
	}
}

func (b quizBook) summary() offlineQuizSummary {
	s := offlineQuizSummary{Pending: len(b.queue), Progress: []offlineQuizTask{}, Completion: []offlineQuizTask{}, Practice: offlineQuizPractice{RetryTaskIDs: []string{}}}
	days := map[string]int{}
	for id, l := range b.lessons {
		if l.Updated == 0 {
			continue
		}
		t := offlineQuizTask{TaskID: id, TaskVersion: l.Version}
		s.Progress = append(s.Progress, t)
		if l.Next == len(l.questions) {
			s.Completion = append(s.Completion, t)
			if l.FirstDay != "" {
				days[l.FirstDay]++
			}
		}
		if slices.Contains(l.Retry[:], true) {
			s.Practice.RetryTaskIDs = append(s.Practice.RetryTaskIDs, id)
		}
	}
	slices.SortFunc(s.Progress, func(a, bTask offlineQuizTask) int {
		return cmp.Compare(b.lessons[bTask.TaskID].Updated, b.lessons[a.TaskID].Updated)
	})
	slices.SortFunc(s.Completion, func(a, b offlineQuizTask) int { return strings.Compare(a.TaskID, b.TaskID) })
	slices.Sort(s.Practice.RetryTaskIDs)
	today := quizDay(time.Now().UnixNano())
	s.Practice.Today = days[today.Format(time.DateOnly)]
	if s.Practice.Today == 0 {
		today = today.AddDate(0, 0, -1)
	}
	for days[today.Format(time.DateOnly)] > 0 {
		s.Practice.Streak++
		today = today.AddDate(0, 0, -1)
	}
	return s
}

func (d *Desktop) quizSummary(ctx context.Context) (offlineQuizSummary, error) {
	d.quizMu.Lock()
	defer d.quizMu.Unlock()
	book, err := d.quizBook(ctx, d.currentProfile())
	if err != nil {
		return offlineQuizSummary{}, err
	}
	book.applyPending()
	return book.summary(), nil
}

func (d *Desktop) offlineQuiz(ctx context.Context, method, path string, value json.RawMessage) (any, error) {
	d.quizMu.Lock()
	defer d.quizMu.Unlock()
	d.authMu.Lock()
	defer d.authMu.Unlock()
	id, ok := quizRoute(method, path)
	if !ok {
		return nil, errors.New("无效的练习请求。")
	}
	book, err := d.quizBook(ctx, d.profile)
	if err != nil {
		return nil, err
	}
	lesson := book.lessons[id]
	if lesson == nil {
		return nil, errors.New("这组题与随包练习不同，请联网后答题。")
	}
	book.applyPending()
	if method == "GET" {
		return lesson.state(), nil
	}
	var input quizAnswer
	if err := json.Unmarshal(value, &input); err != nil {
		return nil, errors.New("答题内容格式有误。")
	}
	input.Answer = strings.TrimSpace(input.Answer)
	now := time.Now().UnixNano()
	if n := len(book.queue); n > 0 {
		now = max(now, book.queue[n-1].At+1)
	}
	result, err := lesson.grade(input, now)
	if err != nil {
		return nil, err
	}
	attempt := quizAttempt{TaskID: id, Questions: lesson.Questions, At: now, Input: input}
	data, err := json.Marshal(attempt)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%s%020d-%s", quizQueue, now, rand.Text())
	if err := d.store.Save(ctx, d.profile, key, data); err != nil {
		return nil, err
	}
	result.Practice = book.summary().Practice
	return result, nil
}
