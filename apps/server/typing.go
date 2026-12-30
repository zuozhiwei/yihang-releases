package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"time"
)

const (
	typingDuration    = time.Minute
	typingGrace       = 30 * time.Second
	typingMaxLetters  = 1200 // 240 WPM
	typingLeaderCount = 10
)

type typingWord struct {
	Word     string `json:"word"`
	Meaning  string `json:"meaning"`
	Kind     string `json:"kind,omitempty"`
	Position int    `json:"position,omitempty"`
}

//go:embed typing/cet4.txt
var typingCET4 string

//go:embed typing/ECDICT-LICENSE.txt
var typingLicense string

//go:embed typing/code.txt
var typingCode string

var typingDecks = map[string][]typingWord{
	"cet4": typingVocabulary(typingCET4),
	"code": typingVocabulary(typingCode),
}

func typingVocabulary(data string) []typingWord {
	var words []typingWord
	for line := range strings.Lines(data) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		word, meaning, ok := strings.Cut(line, "\t")
		if !ok {
			word, meaning, _ = strings.Cut(line, " ")
		}
		words = append(words, typingWord{Word: word, Meaning: meaning})
	}
	return words
}

// Punctuation and spaces in a dictionary headword are displayed, but only
// letters require keystrokes and contribute to WPM.
func typingLetter(r rune) bool {
	return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z'
}

func typingLetterCount(word string) int {
	n := 0
	for _, r := range word {
		if typingLetter(r) {
			n++
		}
	}
	return n
}

type typingRound struct {
	ID    string       `json:"id"`
	Words []typingWord `json:"words"`
}

type typingTotals struct {
	Correct int `json:"correct"`
	Errors  int `json:"errors"`
	Words   int `json:"words"`
}

type typingScore struct {
	typingTotals
	Name     string  `json:"name"`
	WPM      float64 `json:"wpm"`
	Accuracy float64 `json:"accuracy"`
	Points   int     `json:"points"`
	Rank     int     `json:"rank"`
	Mine     bool    `json:"mine"`
}

type typingBoard struct {
	Study   *typingStudy  `json:"study,omitempty"`
	Best    *typingScore  `json:"best,omitempty"`
	Leaders []typingScore `json:"leaders"`
}

type typingResult struct {
	typingBoard
	Score   typingScore `json:"score"`
	NewBest bool        `json:"newBest"`
}

func (a *app) typingRoutes(m *http.ServeMux) {
	route(m, "GET /api/typing/credits/ecdict", func(w http.ResponseWriter, r *http.Request) error {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, err := w.Write([]byte(typingLicense))
		return err
	})
	route(m, "GET /api/typing/{deck}", a.actorLimited("typing-board", 90, a.typingStandings))
	route(m, "POST /api/typing/{deck}/start", a.actorLimited("typing-start", 20, a.startTyping))
	route(m, "POST /api/typing/{deck}/finish", a.actorLimited("typing-finish", 30, a.finishTyping))
}

func (a *app) startTyping(w http.ResponseWriter, r *http.Request, u user) error {
	deck := r.PathValue("deck")
	if typingDecks[deck] == nil {
		return missing()
	}
	var options struct {
		Study bool `json:"study"`
	}
	if err := decode(w, r, &options); err != nil {
		return err
	}
	id, err := identifier()
	if err != nil {
		return err
	}
	ctx := r.Context()
	var words []typingWord
	err = mutation(ctx, a.db, func(tx *sql.Tx) error {
		now := time.Now()
		var queue any
		if deck == "cet4" {
			study, err := readTypingStudy(ctx, tx, u.ID, now)
			if err != nil {
				return err
			}
			words = study.plan()
			keys := make([]string, len(words))
			for i, item := range words {
				keys[i] = item.Word
			}
			raw, err := json.Marshal(keys)
			if err != nil {
				return err
			}
			queue = string(raw)
		} else {
			words = slices.Clone(typingDecks[deck])
			rand.Shuffle(len(words), func(i, j int) { words[i], words[j] = words[j], words[i] })
		}
		lengths := make([]byte, len(words))
		for i, item := range words {
			lengths[i] = byte(typingLetterCount(item.Word))
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM typing_rounds WHERE started_ms<?`,
			now.Add(-typingDuration-typingGrace).UnixMilli()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO typing_rounds(user_id,id,deck,started_ms,lengths,study_words)
   VALUES(?,?,?,?,?,?) ON CONFLICT(user_id) DO UPDATE SET id=excluded.id,
   deck=excluded.deck,started_ms=excluded.started_ms,lengths=excluded.lengths,study_words=excluded.study_words`,
			u.ID, id, deck, now.UnixMilli(), lengths, queue)
		return err
	})
	if err != nil {
		return err
	}
	// Clients built before the ordered deck cannot enter punctuation. Keep
	// the original spelling in their definition and in the server queue.
	if deck == "cet4" && !options.Study {
		for i, item := range words {
			letters := strings.Map(func(r rune) rune {
				if typingLetter(r) {
					return r
				}
				return -1
			}, item.Word)
			if letters != item.Word {
				words[i].Word = letters
				words[i].Meaning = item.Word + " · " + item.Meaning
			}
		}
	}
	return respond(w, http.StatusCreated, typingRound{id, words})
}

// Check that completed words and correct letters describe the same prefix.
// These counters allow basic consistency checks, not proof of human input.
func (t typingTotals) valid(lengths []byte) bool {
	if t.Correct < 0 || t.Errors < 0 || t.Correct > typingMaxLetters || t.Errors > typingMaxLetters-t.Correct || t.Words < 0 || t.Words >= len(lengths) {
		return false
	}
	letters := 0
	for _, n := range lengths[:t.Words] {
		letters += int(n)
	}
	return letters <= t.Correct && t.Correct < letters+int(lengths[t.Words])
}

// At equal speed fewer mistakes always means better accuracy. For exact
// ties keep the earliest record, including when claiming a guest account.
const bestTypingConflict = ` ON CONFLICT(user_id,deck) DO UPDATE SET
 correct=excluded.correct,errors=excluded.errors,words=excluded.words,achieved_ms=excluded.achieved_ms
 WHERE excluded.correct>typing_best.correct OR
 (excluded.correct=typing_best.correct AND
 (excluded.errors,excluded.achieved_ms)<(typing_best.errors,typing_best.achieved_ms))`

const mergeTypingBest = `INSERT INTO typing_best(user_id,deck,correct,errors,words,achieved_ms)
 SELECT ?,deck,correct,errors,words,achieved_ms FROM typing_best WHERE user_id=?` + bestTypingConflict

func (a *app) finishTyping(w http.ResponseWriter, r *http.Request, u user) error {
	now := time.Now()
	deck := r.PathValue("deck")
	if typingDecks[deck] == nil {
		return missing()
	}
	var input struct {
		ID      string `json:"id"`
		Correct *int   `json:"correct"`
		Errors  *int   `json:"errors"`
		Words   *int   `json:"words"`
		Missed  []int  `json:"missed,omitempty"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if len(input.ID) != 32 || input.Correct == nil || input.Errors == nil || input.Words == nil {
		return bad("请提交完整的打字成绩。")
	}
	totals := typingTotals{*input.Correct, *input.Errors, *input.Words}
	result := typingResult{Score: totals.score(u.ID, u.Username, true, 0)}
	ctx := r.Context()
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		// Consume once. Invalid submissions roll back and never alter the record.
		var started int64
		var lengths []byte
		var queue sql.NullString
		err := tx.QueryRowContext(ctx, `DELETE FROM typing_rounds WHERE user_id=? AND deck=? AND id=?
   AND EXISTS (SELECT 1 FROM users WHERE id=typing_rounds.user_id AND merged_into IS NULL)
   RETURNING started_ms,lengths,study_words`, u.ID, deck, input.ID).Scan(&started, &lengths, &queue)
		if errors.Is(err, sql.ErrNoRows) {
			return conflict("本局已结束或失效，请重新开始。")
		}
		if err != nil {
			return err
		}
		elapsed := now.Sub(time.UnixMilli(started))
		if elapsed < typingDuration {
			return conflict("打字计时还未结束。")
		}
		if elapsed > typingDuration+typingGrace {
			return conflict("提交超时，请重新开始一局。")
		}
		if !totals.valid(lengths) {
			return bad("打字统计与本局词序或时长不符。")
		}
		if queue.Valid && deck == "cet4" {
			if err := saveTypingReviews(ctx, tx, u.ID, queue.String, started, now.UnixMilli(), totals, input.Missed); err != nil {
				return err
			}
		} else if len(input.Missed) > 0 {
			return bad("本局不支持提交错词位置。")
		}
		if totals.Correct > 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO typing_best(user_id,deck,correct,errors,words,achieved_ms)
    VALUES(?,?,?,?,?,?)`+bestTypingConflict, u.ID, deck, totals.Correct, totals.Errors, totals.Words, now.UnixMilli())
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			result.NewBest = n > 0
		}
		result.typingBoard, err = readTypingBoard(ctx, tx, u.ID, deck)
		if err == nil && result.Best != nil && result.Best.typingTotals == totals {
			result.Score.Rank = result.Best.Rank
		}
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, http.StatusOK, result)
}

func (t typingTotals) score(id, name string, mine bool, rank int) typingScore {
	if name == "" {
		name = "游客"
	}
	// Do not expose email-like login names on the shared board.
	if strings.Contains(name, "@") {
		name = "同学 " + tokenHash(id)[:5]
	}
	score := typingScore{typingTotals: t, Name: name, Mine: mine, Rank: rank,
		WPM: float64(t.Correct) / 5, Points: t.Correct + 5*t.Words}
	if n := t.Correct + t.Errors; n > 0 {
		score.Accuracy = float64((1000*t.Correct+n/2)/n) / 10
	}
	return score
}

func (a *app) typingStandings(w http.ResponseWriter, r *http.Request, u user) error {
	deck := r.PathValue("deck")
	if typingDecks[deck] == nil {
		return missing()
	}
	board, err := readTypingBoard(r.Context(), a.db, u.ID, deck)
	if err != nil {
		return err
	}
	return respond(w, http.StatusOK, board)
}

func readTypingBoard(ctx context.Context, q rowsQuery, viewer, deck string) (typingBoard, error) {
	// Keep the viewer's personal record even outside the top ten. Guests,
	// mentors and administrators can practise without occupying student ranks.
	scores, err := readRows(ctx, q, `WITH ranked AS (
    SELECT b.user_id,coalesce(u.username,''),b.correct,b.errors,b.words,
     CASE WHEN u.role='student' THEN row_number() OVER (
       PARTITION BY u.role ORDER BY b.correct DESC,b.errors,b.achieved_ms,b.user_id
     ) ELSE 0 END AS position
    FROM typing_best b JOIN users u ON u.id=b.user_id
    WHERE b.deck=? AND u.merged_into IS NULL AND (u.role='student' OR b.user_id=?)
   )
   SELECT * FROM ranked WHERE position<=? OR user_id=? ORDER BY position`,
		func(row *sql.Rows) (typingScore, error) {
			var id, name string
			var totals typingTotals
			var rank int
			err := row.Scan(&id, &name, &totals.Correct, &totals.Errors, &totals.Words, &rank)
			return totals.score(id, name, id == viewer, rank), err
		}, deck, viewer, typingLeaderCount, viewer)
	if err != nil {
		return typingBoard{}, err
	}
	board := typingBoard{Leaders: []typingScore{}}
	for _, s := range scores {
		if s.Mine {
			board.Best = &s
		}
		if s.Rank > 0 && s.Rank <= typingLeaderCount {
			board.Leaders = append(board.Leaders, s)
		}
	}
	if deck == "cet4" {
		study, err := readTypingStudy(ctx, q, viewer, time.Now())
		if err != nil {
			return typingBoard{}, err
		}
		board.Study = &study.typingStudy
	}
	return board, nil
}
