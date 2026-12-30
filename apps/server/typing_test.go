package main

import (
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const typingPath = "/api/typing/"

func TestTypingVocabulary(t *testing.T) {
	letters := regexp.MustCompile("^[a-zA-Z.' -]+$")
	chinese := regexp.MustCompile(`\p{Han}`)
	for _, deck := range []string{"cet4", "code"} {
		list := typingDecks[deck]
		if deck == "cet4" && len(list) < 6000 {
			t.Fatalf("incomplete CET4 list: %d entries", len(list))
		}
		previous := ""
		seen := map[string]bool{}
		total := 0
		for _, entry := range list {
			headword := strings.ToLower(entry.Word)
			if deck == "cet4" && headword <= previous {
				t.Fatalf("out of order: %q then %q", previous, entry.Word)
			}
			previous = headword
			if seen[headword] || typingLetterCount(entry.Word) < 1 || typingLetterCount(entry.Word) > 255 || !letters.MatchString(entry.Word) || !chinese.MatchString(entry.Meaning) {
				t.Fatalf("invalid or duplicate %s entry: %+v", deck, entry)
			}
			total += typingLetterCount(entry.Word)
			seen[headword] = true
		}
		if len(list) < 150 || total <= typingMaxLetters {
			t.Fatalf("%s: %d words, %d letters", deck, len(list), total)
		}
	}
}

type typingAttempt struct {
	ID string `json:"id"`
	typingTotals
}

func beginTyping(t *testing.T, h http.Handler, token, deck string) typingRound {
	t.Helper()
	options := map[string]bool{}
	if deck == "cet4" {
		options["study"] = true
	}
	round := expect[typingRound](t, api(h, "POST", typingPath+deck+"/start", token, options), 201)
	total := 0
	for _, w := range round.Words {
		total += typingLetterCount(w.Word)
	}
	if len(round.ID) != 32 || total <= typingMaxLetters || deck == "code" && len(round.Words) != len(typingDecks[deck]) {
		t.Fatalf("invalid round %q, words %d", round.ID, len(round.Words))
	}
	return round
}

func (r typingRound) attempt(correct, errors int) typingAttempt {
	input := typingAttempt{r.ID, typingTotals{Correct: correct, Errors: errors}}
	for _, entry := range r.Words {
		correct -= typingLetterCount(entry.Word)
		if correct < 0 {
			break
		}
		input.Words++
	}
	return input
}

// Move only the persisted start timestamp in the isolated fixture. The server
// uses its own clock, and the production protocol has no user-supplied time.
func backdateTyping(t *testing.T, a *app, id string, age time.Duration) {
	t.Helper()
	if _, err := a.db.Exec("UPDATE typing_rounds SET started_ms=? WHERE id=?", time.Now().Add(-age).UnixMilli(), id); err != nil {
		t.Fatal(err)
	}
}

func TestTypingValidatesClockPrefixAndOwnership(t *testing.T) {
	a, h := testApp(t)
	guest := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	other := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	token := guest.Token
	finish := typingPath + "code/finish"
	for _, url := range []string{"code", "code/start", "code/finish"} {
		method := "POST"
		if url == "code" {
			method = "GET"
		}
		expect[failure](t, api(h, method, typingPath+url, "", nil), 401)
		expect[failure](t, api(h, method, typingPath+strings.Replace(url, "code", "unknown", 1), token, nil), 404)
	}
	old := beginTyping(t, h, token, "code")
	backdateTyping(t, a, old.ID, 65*time.Second)
	active := beginTyping(t, h, token, "code")
	if old.ID == active.ID || slices.Equal(old.Words, active.Words) {
		t.Fatal("expected a fresh round")
	}
	expect[failure](t, api(h, "POST", finish, token, old.attempt(100, 0)), 409)
	good := active.attempt(100, 2)
	expect[failure](t, api(h, "POST", finish, token, good), 409)
	backdateTyping(t, a, active.ID, 91*time.Second)
	expect[failure](t, api(h, "POST", finish, token, good), 409)
	backdateTyping(t, a, active.ID, 61*time.Second)
	expect[failure](t, api(h, "POST", finish, other.Token, good), 409)
	expect[failure](t, api(h, "POST", typingPath+"cet4/finish", token, good), 409)
	first := len(active.Words[0].Word)
	invalid := []any{
		map[string]any{"id": active.ID, "correct": 0, "words": 0},
		map[string]any{"id": active.ID, "correct": 0, "words": 0, "errors": 0, "wpm": 999},
		map[string]any{"id": active.ID, "correct": 0, "words": 0, "errors": 0, "started_ms": 123},
		map[string]any{"id": active.ID, "correct": 0.2, "words": 0, "errors": 0},
		active.attempt(-1, 0), active.attempt(1, -1),
		active.attempt(typingMaxLetters+1, 0), active.attempt(100, math.MaxInt),
		typingAttempt{active.ID, typingTotals{Words: -1}},
		typingAttempt{active.ID, typingTotals{Words: len(active.Words)}},
		typingAttempt{active.ID, typingTotals{Correct: first - 1, Words: 1}},
		typingAttempt{active.ID, typingTotals{Correct: first, Words: 0}},
	}
	for _, badInput := range invalid {
		expect[failure](t, api(h, "POST", finish, token, badInput), 400)
	}
	board := expect[typingBoard](t, api(h, "GET", typingPath+"code", token, nil), 200)
	if len(board.Leaders) != 0 || board.Best != nil {
		t.Fatalf("invalid attempts altered board %+v", board)
	}
	successes := 0
	results := make(chan int, 4)
	for range cap(results) {
		go func() { results <- api(h, "POST", finish, token, good).Code }()
	}
	for range cap(results) {
		switch status := <-results; status {
		case 200:
			successes++
		case 409:
		default:
			t.Errorf("unexpected status %d", status)
		}
	}
	if successes != 1 {
		t.Fatalf("expected exactly one recorded finish, got %d", successes)
	}
	board = expect[typingBoard](t, api(h, "GET", typingPath+"code", token, nil), 200)
	if board.Best == nil || board.Best.Correct != 100 || len(board.Leaders) != 0 {
		t.Fatalf("wrong guest board %+v", board)
	}
}

func TestTypingPersonalRecordsLeaderboardAndMerge(t *testing.T) {
	a, h := testApp(t)
	s := account(t, h, "typing-one")
	peer := account(t, h, "student@example.test")
	guest := expect[loginResult](t, api(h, "POST", "/api/auth/guest", "", nil), 201)
	admin := adminAccount(t, h)
	before := api(h, "GET", "/api/me", s.Token, nil).Body.String()
	play := func(player loginResult, deck string, correct, errors int) typingResult {
		t.Helper()
		r := beginTyping(t, h, player.Token, deck)
		input := r.attempt(correct, errors)
		backdateTyping(t, a, r.ID, 61*time.Second)
		res := expect[typingResult](t, api(h, "POST", typingPath+deck+"/finish", player.Token, input), 200)
		if res.Score.typingTotals != input.typingTotals || res.Score.Points != correct+5*input.Words || res.Score.WPM != float64(correct)/5 || !res.Score.Mine {
			t.Fatalf("unexpected result: %+v", res.Score)
		}
		return res
	}
	idle := play(s, "cet4", 0, 0)
	if idle.NewBest || idle.Best != nil || idle.Score.Accuracy != 0 || len(idle.Leaders) != 0 {
		t.Fatal("empty round published")
	}
	first := play(s, "cet4", 100, 3)
	if !first.NewBest || first.Best == nil || first.Best.Rank != 1 || len(first.Leaders) != 1 || first.Score.Accuracy != 97.1 || first.Score != first.Leaders[0] {
		t.Fatalf("wrong first result %+v", first)
	}
	repeat := play(s, "cet4", 100, 3)
	slower := play(s, "cet4", 99, 0)
	if repeat.NewBest || slower.NewBest || *repeat.Best != first.Score || *slower.Best != first.Score {
		t.Fatal("repeat or slower run replaced personal best")
	}
	better := play(s, "cet4", 100, 2)
	if !better.NewBest || better.Best.Accuracy != 98 || better.Score.Rank != 1 {
		t.Fatalf("accuracy not used to break ties: %+v", better)
	}
	next := play(peer, "cet4", 100, 1)
	if next.Score.Rank != 1 || len(next.Leaders) != 2 || next.Leaders[1].Mine || next.Leaders[1].Name != s.User.Username || strings.Contains(next.Leaders[0].Name, "@") {
		t.Fatalf("unexpected peer ranking %+v", next)
	}
	for _, p := range []loginResult{guest, admin} {
		result := play(p, "cet4", 111, 8)
		if !result.NewBest || result.Best.Rank != 0 || len(result.Leaders) != 2 || result.Leaders[0].Mine || result.Leaders[1].Mine {
			t.Fatalf("non-student placed on student board %+v", result)
		}
	}
	code := play(s, "code", 120, 7)
	if code.Best.Rank != 1 || len(code.Leaders) != 1 {
		t.Fatal("deck rankings leaked")
	}
	play(guest, "code", 15, 0)
	if after := api(h, "GET", "/api/me", s.Token, nil).Body.String(); after != before {
		t.Fatalf("training modified learning profile\n%s\n%s", before, after)
	}
	for range 2 {
		merged := expect[user](t, api(h, "POST", "/api/auth/merge", s.Token, map[string]string{"guestToken": guest.Token}), 200)
		if merged.XP != 0 {
			t.Fatal("unexpected XP")
		}
		best := expect[typingBoard](t, api(h, "GET", typingPath+"cet4", s.Token, nil), 200)
		if best.Best.Correct != 111 || len(best.Leaders) != 2 || best.Best.Rank != 1 || best.Best.Name != s.User.Username {
			t.Fatalf("guest record not claimed %+v", best)
		}
		kept := expect[typingBoard](t, api(h, "GET", typingPath+"code", s.Token, nil), 200)
		if *kept.Best != code.Score || len(kept.Leaders) != 1 {
			t.Fatalf("existing better record lost %+v", kept)
		}
	}
	expect[failure](t, api(h, "GET", typingPath+"code", guest.Token, nil), 401)

	// Outside the top ten, the caller still receives their own global position.
	for i := range 10 {
		name := fmt.Sprintf("ranked-%d", i)
		if _, err := a.db.Exec(`INSERT INTO users(id,username,role,password_hash) VALUES(?,?,'student','fixture')`, name, name); err != nil {
			t.Fatal(err)
		}
		if _, err := a.db.Exec(`INSERT INTO typing_best VALUES(?,'cet4',200,1,33,?)`, name, i); err != nil {
			t.Fatal(err)
		}
	}
	top := expect[typingBoard](t, api(h, "GET", typingPath+"cet4", s.Token, nil), 200)
	if len(top.Leaders) != 10 || top.Best.Rank != 11 || !top.Best.Mine || top.Leaders[0].Name != "ranked-0" || top.Leaders[9].Name != "ranked-9" {
		t.Fatalf("top ten or earliest-record ordering incorrect %+v", top)
	}
}
