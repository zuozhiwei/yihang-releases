package main

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// A first clean spelling earns the one-day interval. A mistake puts the
// headword back on the short interval, even during optional extra practice.
var typingIntervals = [...]time.Duration{
	10 * time.Minute, 24 * time.Hour, 2 * 24 * time.Hour, 4 * 24 * time.Hour,
	7 * 24 * time.Hour, 15 * 24 * time.Hour, 30 * 24 * time.Hour,
}

type typingReview struct {
	step int
	due  int64
}

type typingStudy struct {
	Total        int         `json:"total"`
	Seen         int         `json:"seen"`
	Due          int         `json:"due"`
	NextReviewAt int64       `json:"nextReviewAt,omitempty"`
	NextWord     string      `json:"nextWord,omitempty"`
	Preview      *typingWord `json:"preview,omitempty"`
}

type typingPlan struct {
	typingStudy
	now     int64
	reviews map[string]typingReview
}

// Use the most recent practice on either device. An older guest mistake
// must not undo a subsequent successful review on the student account.
const mergeTypingReviews = `INSERT INTO typing_reviews(user_id,word,step,due_ms,updated_ms)
 SELECT ?,word,step,due_ms,updated_ms FROM typing_reviews WHERE user_id=?
 ON CONFLICT(user_id,word) DO UPDATE SET step=excluded.step,due_ms=excluded.due_ms,updated_ms=excluded.updated_ms
 WHERE excluded.updated_ms>typing_reviews.updated_ms`

func loadTypingReviews(ctx context.Context, q rowsQuery, owner string) (map[string]typingReview, error) {
	rows, err := q.QueryContext(ctx, `SELECT word,step,due_ms FROM typing_reviews WHERE user_id=?`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reviews := make(map[string]typingReview)
	for rows.Next() {
		var key string
		var r typingReview
		if err := rows.Scan(&key, &r.step, &r.due); err != nil {
			return nil, err
		}
		reviews[key] = r
	}
	return reviews, rows.Err()
}

func readTypingStudy(ctx context.Context, q rowsQuery, owner string, now time.Time) (typingPlan, error) {
	reviews, err := loadTypingReviews(ctx, q, owner)
	if err != nil {
		return typingPlan{}, err
	}
	p := typingPlan{now: now.UnixMilli(), reviews: reviews}
	list := typingDecks["cet4"]
	p.Total = len(list)
	firstNew, earliest := -1, -1
	for i, item := range list {
		if r, ok := reviews[item.Word]; ok {
			p.Seen++
			if r.due <= p.now {
				p.Due++
			}
			if earliest < 0 || r.due < p.NextReviewAt {
				earliest = i
				p.NextReviewAt = r.due
			}
		} else if p.NextWord == "" {
			p.NextWord = item.Word
			firstNew = i
		}
	}
	// Find the first item during the summary scan. Standings do not need
	// to sort all of a learner's review records to display one preview.
	index, kind := earliest, "review"
	if p.Due == 0 {
		if firstNew >= 0 {
			index, kind = firstNew, "new"
		} else {
			kind = "practice"
		}
	}
	if index >= 0 {
		entry := list[index]
		entry.Position, entry.Kind = index+1, kind
		p.Preview = &entry
	}
	return p, nil
}

func (p typingPlan) plan() []typingWord {
	list := typingDecks["cet4"]
	// Preserve dictionary order for new words and for ties in review dates.
	var fresh, seen []int
	for i, item := range list {
		if _, ok := p.reviews[item.Word]; ok {
			seen = append(seen, i)
		} else {
			fresh = append(fresh, i)
		}
	}
	slices.SortStableFunc(seen, func(i, j int) int {
		return cmp.Compare(p.reviews[list[i].Word].due, p.reviews[list[j].Word].due)
	})
	due, extra := seen[:p.Due], seen[p.Due:]
	var words []typingWord
	letters := 0
	take := func(indices *[]int, kind string) {
		i := (*indices)[0]
		*indices = (*indices)[1:]
		entry := list[i]
		entry.Position, entry.Kind = i+1, kind
		words = append(words, entry)
		letters += typingLetterCount(entry.Word)
	}
	// Include the word crossing the attempt cap so prefix validation still
	// works when a student reaches exactly the maximum number of letters.
	for letters <= typingMaxLetters && (len(due) > 0 || len(fresh) > 0) {
		if len(due) > 0 {
			take(&due, "review")
		}
		for range 2 {
			if len(fresh) > 0 && letters <= typingMaxLetters {
				take(&fresh, "new")
			}
		}
	}
	for letters <= typingMaxLetters && len(extra) > 0 {
		take(&extra, "practice")
	}
	return words
}

func (r typingReview) next(started, finished int64, missed bool) typingReview {
	step := 0
	if !missed {
		// An early appearance is extra practice. Check against start time,
		// so a word cannot advance merely by becoming due during the round.
		if r.due > started {
			return r
		}
		step = min(r.step+1, len(typingIntervals)-1)
	}
	return typingReview{step, finished + typingIntervals[step].Milliseconds()}
}

// Only fully spelled entries advance the plan. The optional missed list
// can include the unfinished tail. Older clients only reported error totals.
func saveTypingReviews(ctx context.Context, tx *sql.Tx, owner, queue string, started, finished int64, totals typingTotals, missed []int) error {
	var keys []string
	if err := json.Unmarshal([]byte(queue), &keys); err != nil || len(keys) <= totals.Words {
		return errors.New("invalid typing round word list")
	}
	if missed != nil && (len(missed) > totals.Errors || totals.Errors > 0 && len(missed) == 0) {
		return bad("错词与本局错误次数不符。")
	}
	wrong := make(map[int]bool, len(missed))
	for _, i := range missed {
		if i < 0 || i > totals.Words || wrong[i] {
			return bad("错词位置超出本局范围或重复。")
		}
		wrong[i] = true
	}
	if totals.Words == 0 {
		return nil
	}
	reviews, err := loadTypingReviews(ctx, tx, owner)
	if err != nil {
		return err
	}
	write, err := tx.PrepareContext(ctx, `INSERT INTO typing_reviews(user_id,word,step,due_ms,updated_ms)
 VALUES(?,?,?,?,?) ON CONFLICT(user_id,word) DO UPDATE SET
 step=excluded.step,due_ms=excluded.due_ms,updated_ms=excluded.updated_ms`)
	if err != nil {
		return err
	}
	defer write.Close()
	for i, word := range keys[:totals.Words] {
		prior := reviews[word]
		next := prior.next(started, finished, wrong[i])
		if prior == next {
			continue
		}
		if _, err := write.ExecContext(ctx, owner, word, next.step, next.due, finished); err != nil {
			return err
		}
	}
	return nil
}
