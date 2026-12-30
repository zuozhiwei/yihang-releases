package main

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTypingSpacedIntervals(t *testing.T) {
	const start = int64(1800000000000)
	r := typingReview{}
	round := start
	for i, days := range []int{1, 2, 4, 7, 15, 30, 30} {
		end := round + typingDuration.Milliseconds()
		r = r.next(round, end, false)
		if r.step != min(i+1, 6) || r.due != end+(time.Duration(days)*24*time.Hour).Milliseconds() {
			t.Fatalf("review %d scheduled incorrectly: %+v", i, r)
		}
		round = r.due
		// Even if the due time passes while practising, this was an early round.
		if early := r.next(round-1, round+60000, false); early != r {
			t.Fatalf("practice before due date changed schedule: %+v", early)
		}
	}
	fail := r.next(round-1, round+60000, true)
	if fail.step != 0 || fail.due != round+60000+10*time.Minute.Milliseconds() {
		t.Fatal(fail)
	}
	recovery := fail.next(fail.due, fail.due+60000, false)
	if recovery.step != 1 || recovery.due != fail.due+60000+(24*time.Hour).Milliseconds() {
		t.Fatal(recovery)
	}
}

func TestTypingReviewCalendarAndResumption(t *testing.T) {
	a, h := testApp(t)
	guest := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	student := account(t, h, "review-account")
	get := func(token string) *typingStudy {
		t.Helper()
		study := expect[typingBoard](t, api(h, "GET", typingPath+"cet4", token, nil), 200).Study
		if study == nil {
			t.Fatal("missing study data")
		}
		return study
	}
	list := typingDecks["cet4"]
	firstPreview := list[0]
	firstPreview.Kind, firstPreview.Position = "new", 1
	initial := &typingStudy{Total: len(list), NextWord: list[0].Word, Preview: &firstPreview}
	if study := get(guest.Token); !reflect.DeepEqual(study, initial) {
		t.Fatal(study)
	}
	first := beginTyping(t, h, guest.Token, "cet4")
	second := beginTyping(t, h, guest.Token, "cet4")
	if !slices.Equal(first.Words, second.Words) || !reflect.DeepEqual(get(guest.Token), initial) {
		t.Fatal("starting or abandoning a round advanced progress")
	}
	if len(list) > 1200 && len(second.Words) >= len(list) {
		t.Fatal("entire dictionary sent")
	}
	for i, w := range second.Words {
		if w.Kind != "new" || w.Word != list[i].Word || w.Position != i+1 {
			t.Fatal(w)
		}
	}
	// Two complete entries (first missed), plus one unfinished entry with a mistake.
	n := 2
	for typingLetterCount(list[n].Word) < 2 {
		n++
	}
	body := func(r typingRound, count, extra, errors int, missed []int) map[string]any {
		letters := extra
		for _, w := range r.Words[:count] {
			letters += typingLetterCount(w.Word)
		}
		return map[string]any{"id": r.ID, "correct": letters, "words": count, "errors": errors, "missed": missed}
	}
	const finish = typingPath + "cet4/finish"
	backdateTyping(t, a, second.ID, 61*time.Second)
	for _, bad := range [][]int{{0, 0}, {-1}, {n + 1}, {0, 1, 2}, {}} {
		expect[failure](t, api(h, "POST", finish, guest.Token, body(second, n, 1, 2, bad)), 400)
	}
	if !reflect.DeepEqual(get(guest.Token), initial) {
		t.Fatal("invalid completion advanced progress")
	}
	input := body(second, n, 1, 2, []int{0, n})
	before := time.Now().UnixMilli()
	next := expect[typingResult](t, api(h, "POST", finish, guest.Token, input), 200)
	after := time.Now().UnixMilli()
	expect[failure](t, api(h, "POST", finish, guest.Token, input), 409)
	if next.Study == nil || next.Study.Seen != n || next.Study.Due != 0 || next.Study.NextWord != list[n].Word {
		t.Fatalf("invalid progress %+v", next.Study)
	}
	reviews, err := loadTypingReviews(t.Context(), a.db, guest.User.ID)
	if err != nil || len(reviews) != n {
		t.Fatal(err, reviews)
	}
	for i, w := range list[:n] {
		step := 1
		delay := (24 * time.Hour).Milliseconds()
		if i == 0 {
			step = 0
			delay = (10 * time.Minute).Milliseconds()
		}
		item := reviews[w.Word]
		if item.step != step || item.due < before+delay || item.due > after+delay {
			t.Fatal(w.Word, item)
		}
	}
	if next.Study.NextReviewAt != reviews[list[0].Word].due || !reflect.DeepEqual(get(guest.Token), next.Study) {
		t.Fatal("clock or duplicate finish mismatch")
	}
	if !reflect.DeepEqual(get(student.Token), initial) {
		t.Fatal("progress leaked across accounts")
	}
	for range 2 {
		expect[user](t, api(h, "POST", "/api/auth/merge", student.Token, map[string]string{"guestToken": guest.Token}), 200)
		if !reflect.DeepEqual(get(student.Token), next.Study) {
			t.Fatal("guest schedule not merged")
		}
	}
	// A second login with another token must resume from the uncompleted word.
	login := expect[loginResult](t, api(h, "POST", "/api/auth/login", "", credentials{Username: student.User.Username, Password: testPassword}), 200)
	resumed := beginTyping(t, h, login.Token, "cet4")
	if next.Study.Preview == nil || *next.Study.Preview != resumed.Words[0] || resumed.Words[0].Position != n+1 || resumed.Words[0].Kind != "new" {
		t.Fatal(resumed.Words[0])
	}
	if b := expect[typingBoard](t, api(h, "GET", typingPath+"code", login.Token, nil), 200); b.Study != nil {
		t.Fatal("CET4 state included in code board")
	}
	// Make two entries due. The second now has the older due date.
	if _, err := a.db.Exec("UPDATE typing_reviews SET due_ms=CASE WHEN word=? THEN 1 ELSE 2 END WHERE user_id=?", list[1].Word, student.User.ID); err != nil {
		t.Fatal(err)
	}
	due := get(student.Token)
	if due.Due != n || due.NextReviewAt != 1 || due.NextWord != list[n].Word {
		t.Fatal(due)
	}
	mixed := beginTyping(t, h, student.Token, "cet4")
	if due.Preview == nil || *due.Preview != mixed.Words[0] {
		t.Fatal("review preview mismatch", due.Preview)
	}
	for i, pos := range []int{2, n + 1, n + 2, 1, n + 3, n + 4} {
		kind := "new"
		if i%3 == 0 {
			kind = "review"
		}
		if w := mixed.Words[i]; w.Position != pos || w.Kind != kind || w.Word != list[pos-1].Word {
			t.Fatal(i, w)
		}
	}
	backdateTyping(t, a, mixed.ID, 61*time.Second)
	done := expect[typingResult](t, api(h, "POST", finish, student.Token, body(mixed, 4, 0, 0, []int{})), 200)
	if done.Study.Due != n-2 || done.Study.Seen != n+2 || done.Study.NextWord != list[n+2].Word || !reflect.DeepEqual(get(login.Token), done.Study) {
		t.Fatal(done.Study)
	}
	reviews, err = loadTypingReviews(t.Context(), a.db, student.User.ID)
	if err != nil || reviews[list[1].Word].step != 2 || reviews[list[0].Word].step != 1 {
		t.Fatal(err, reviews)
	}
	// Starting on one device invalidates another device's old round.
	expect[failure](t, api(h, "POST", finish, login.Token, body(resumed, 1, 0, 0, nil)), 409)
}

func TestTypingReviewAfterLastEntry(t *testing.T) {
	list := typingDecks["cet4"]
	p := typingPlan{now: 10000, reviews: map[string]typingReview{}}
	for _, w := range list {
		p.reviews[w.Word] = typingReview{1, 30000}
	}
	p.reviews[list[7].Word] = typingReview{2, 20000}
	p.reviews[list[1].Word] = typingReview{3, 9000}
	p.Due = 1
	plan := p.plan()
	if plan[0].Kind != "review" || plan[0].Position != 2 || plan[1].Kind != "practice" || plan[1].Position != 8 || plan[2].Position != 1 {
		t.Fatal(plan[:3])
	}
	seen := map[string]bool{}
	total := 0
	for i, w := range plan {
		if seen[w.Word] || i > 0 && w.Kind != "practice" {
			t.Fatal("unexpected practice word", w)
		}
		seen[w.Word] = true
		total += typingLetterCount(w.Word)
	}
	if total <= typingMaxLetters {
		t.Fatal("queue exhausted before cap")
	}
}

func TestTypingStudyPunctuationAndLegacyRound(t *testing.T) {
	const sample = "co-operate\t合作\nMrs. Smith's\t姓名\n"
	words := typingVocabulary(sample)
	if len(words) != 2 || words[1].Word != "Mrs. Smith's" || typingLetterCount(words[0].Word) != 9 || typingLetterCount(words[1].Word) != 9 {
		t.Fatal(words)
	}
	a, h := testApp(t)
	u := account(t, h, "legacy-typing")
	// Old clients send an empty object and accept only letter keystrokes.
	legacy := expect[typingRound](t, api(h, "POST", typingPath+"cet4/start", u.Token, struct{}{}), 201)
	round := beginTyping(t, h, u.Token, "cet4")
	converted := 0
	for i, w := range round.Words {
		old := legacy.Words[i]
		if typingLetterCount(old.Word) != len(old.Word) || len(old.Word) != typingLetterCount(w.Word) {
			t.Fatal("untypable legacy entry", old)
		}
		if old.Word != w.Word {
			converted++
			if !strings.Contains(old.Meaning, w.Word) {
				t.Fatal("original spelling missing", old)
			}
		}
	}
	if converted == 0 {
		t.Fatal("expected a punctuated entry in the first CET4 round")
	}
	backdateTyping(t, a, round.ID, 61*time.Second)
	if _, err := a.db.Exec("UPDATE typing_rounds SET study_words=NULL WHERE id=?", round.ID); err != nil {
		t.Fatal(err)
	}
	result := expect[typingResult](t, api(h, "POST", typingPath+"cet4/finish", u.Token, round.attempt(60, 2)), 200)
	if !result.NewBest || result.Study == nil || result.Study.Seen != 0 {
		t.Fatal("legacy round should settle only the score")
	}
}

// Simulate successive maximum-speed rounds across every vocabulary entry.
// The incomplete boundary word must lead the next round without being skipped.
func TestTypingEntireOrderedDeck(t *testing.T) {
	list := typingDecks["cet4"]
	p := typingPlan{now: 1000, reviews: map[string]typingReview{}}
	completed := 0
	for completed < len(list) {
		before := completed
		budget := typingMaxLetters
		for _, w := range p.plan() {
			budget -= typingLetterCount(w.Word)
			if budget < 0 || w.Kind == "practice" {
				break
			}
			if w.Kind != "new" || w.Position != completed+1 || w.Word != list[completed].Word {
				t.Fatalf("expected vocabulary entry %d, got %+v", completed+1, w)
			}
			p.reviews[w.Word] = typingReview{1, 100000}
			completed++
		}
		if completed == before {
			t.Fatal("no progress at", completed)
		}
	}
	if len(p.reviews) != len(list) || p.plan()[0].Kind != "practice" {
		t.Fatal("deck did not switch to practice after all entries")
	}
}

func TestTypingPracticeDoesNotDelayReview(t *testing.T) {
	a, h := testApp(t)
	u := account(t, h, "post-completion")
	list := typingDecks["cet4"]
	keys := make([]string, len(list))
	for i, w := range list {
		keys[i] = w.Word
	}
	data, err := json.Marshal(keys)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	due := now.Add(48 * time.Hour).UnixMilli()
	// Make the last word the next scheduled review even though the entire
	// deck has already been seen and no reviews are currently due.
	_, err = a.db.Exec(`INSERT INTO typing_reviews(user_id,word,step,due_ms,updated_ms)
 SELECT ?,value,4,?-key,? FROM json_each(?)`, u.User.ID, due, now.UnixMilli(), string(data))
	if err != nil {
		t.Fatal(err)
	}
	board := expect[typingBoard](t, api(h, "GET", typingPath+"cet4", u.Token, nil), 200)
	study := board.Study
	if study == nil || study.Preview == nil || study.Preview.Position != len(list) || study.Preview.Kind != "practice" || study.NextWord != "" || study.Seen != len(list) || study.Due != 0 {
		t.Fatal(study)
	}
	round := beginTyping(t, h, u.Token, "cet4")
	if *study.Preview != round.Words[0] {
		t.Fatal(study.Preview, round.Words[0])
	}
	backdateTyping(t, a, round.ID, 61*time.Second)
	first, second := round.Words[0].Word, round.Words[1].Word
	payload := map[string]any{"id": round.ID, "correct": typingLetterCount(first) + typingLetterCount(second), "words": 2, "errors": 1, "missed": []int{1}}
	result := expect[typingResult](t, api(h, "POST", typingPath+"cet4/finish", u.Token, payload), 200)
	if result.Study.Seen != len(list) || result.Study.Preview.Word != second {
		t.Fatal(result.Study)
	}
	records, err := loadTypingReviews(t.Context(), a.db, u.User.ID)
	if err != nil || records[first].step != 4 || records[first].due != study.NextReviewAt || records[second].step != 0 || records[second].due >= study.NextReviewAt {
		t.Fatal("incorrect early practice schedule", err, records[first], records[second])
	}
}
