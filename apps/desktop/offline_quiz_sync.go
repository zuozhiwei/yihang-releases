package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// A state GET knows the first remaining mistake on a completed lesson.
// Answer responses identify exactly which mistake was made or corrected.
func (l *quizLesson) confirm(input quizAnswer, raw json.RawMessage) error {
	var result offlineQuizResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return err
	}
	if result.TaskVersion != l.Version || result.NextIndex < 0 || result.NextIndex > len(l.questions) || result.Completed != (result.NextIndex == len(l.questions)) {
		return errors.New("云端的题目版本或答题进度已变化，请先同步课程。")
	}
	if i := input.QuestionIndex; i != nil && *i >= 0 && *i < len(l.questions) {
		l.Retry[*i] = !result.Correct
	} else if result.Completed {
		if result.RetryIndex == nil {
			clear(l.Retry[:])
		} else if i := *result.RetryIndex; i >= 0 && i < len(l.questions) {
			clear(l.Retry[:i])
			l.Retry[i] = true
		}
	}
	l.Next = result.NextIndex
	if input.QuestionIndex != nil || l.Next > 0 {
		l.Updated = time.Now().UnixNano()
	}
	if result.FirstCompletion {
		l.FirstDay = quizDay(l.Updated).Format(time.DateOnly)
	}
	return nil
}

func (d *Desktop) rememberQuiz(ctx context.Context, profile, method, path string, request, raw json.RawMessage) error {
	id, ok := quizRoute(method, path)
	if !ok {
		return nil
	}
	d.quizMu.Lock()
	defer d.quizMu.Unlock()
	d.authMu.Lock()
	defer d.authMu.Unlock()
	if d.profile != profile {
		return nil
	}
	book, err := d.quizBook(ctx, profile)
	if err != nil {
		return err
	}
	l := book.lessons[id]
	if l == nil {
		return nil
	} // teacher-defined questions require an online grader
	var input quizAnswer
	if method == "POST" {
		if err := json.Unmarshal(request, &input); err != nil {
			return err
		}
	}
	if err := l.confirm(input, raw); err != nil {
		return err
	}
	data, err := json.Marshal(l.quizCheckpoint)
	if err != nil {
		return err
	}
	return d.store.Save(ctx, profile, quizSeen+id, data)
}

// Store the authoritative prefix and remove its queued answer atomically. If
// a request times out, replaying that index is allowed by the normal service
// and cannot grant a second first-completion award.
func (d *Desktop) acknowledgeQuiz(ctx context.Context, profile string, a quizAttempt, l *quizLesson) error {
	tx, err := d.store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	data, err := json.Marshal(l.quizCheckpoint)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings(profile,key,value) VALUES (?,?,?)
		ON CONFLICT(profile,key) DO UPDATE SET value=excluded.value`, profile, quizSeen+a.TaskID, string(data)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE profile=? AND key=?`, profile, a.key); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Desktop) syncQuiz(ctx context.Context) error {
	d.quizMu.Lock()
	defer d.quizMu.Unlock()
	d.authMu.Lock()
	profile, token := d.profile, d.token
	d.authMu.Unlock()
	var pending bool
	if err := d.store.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM settings WHERE profile=? AND key GLOB '@quiz/pending/*')`, profile).Scan(&pending); err != nil {
		return err
	}
	if !pending {
		return nil
	}
	if token == "" {
		return errors.New("离线练习已保存，联网后将同步。")
	}
	version, err := d.cache.Version(ctx)
	if err != nil {
		return err
	}
	if version == 0 {
		return errors.New("请先同步课程，再上传离线答题记录。")
	}
	book, err := d.quizBook(ctx, profile)
	if err != nil {
		return err
	}
	for _, a := range book.queue {
		if d.currentProfile() != profile {
			return errors.New("账号已切换，请重新同步。")
		}
		l := book.lessons[a.TaskID]
		archive := l == nil || l.Questions != a.Questions
		if !archive {
			a.Input.TaskVersion = l.Version
			data, err := json.Marshal(a.Input)
			if err != nil {
				return err
			}
			raw, err := d.remote(ctx, "POST", "/api/micro/"+a.TaskID+"/answer", data, token)
			if err != nil {
				var remote remoteError
				if !errors.As(err, &remote) || (remote.Code != "INVALID_INPUT" && remote.Code != "NOT_FOUND" && remote.Code != "CONFLICT") {
					return err
				}
				archive = true
			} else if err := l.confirm(a.Input, raw); err != nil {
				return err
			}
		}
		d.authMu.Lock()
		if profile != d.profile || token != d.token {
			d.authMu.Unlock()
			return errors.New("账号已切换，请重新同步。")
		}
		if archive {
			// Never apply old answers to a replacement quiz. Retain a local
			// archive without blocking unrelated lessons in the same queue.
			_, err = d.store.DB.ExecContext(ctx, `UPDATE settings SET key=? WHERE profile=? AND key=?`,
				"@quiz-archive/"+strings.TrimPrefix(a.key, quizQueue), profile, a.key)
		} else {
			err = d.acknowledgeQuiz(ctx, profile, a, l)
		}
		d.authMu.Unlock()
		if err != nil {
			return err
		}
	}
	return nil
}
