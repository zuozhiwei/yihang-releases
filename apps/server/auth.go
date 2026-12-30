package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type user struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	Role         string `json:"role"`
	XP           int    `json:"xp"`
	GitHubStatus string `json:"githubStatus"`
	GitHubLogin  string `json:"githubLogin,omitempty"`
}

type credentials struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	GuestToken string `json:"guestToken,omitempty"`
}

type loginResult struct {
	Token string `json:"token"`
	User  user   `json:"user"`
}

var usernamePattern = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._@+-]{2,79}$")

func validateCredentials(c credentials) error {
	if !usernamePattern.MatchString(c.Username) {
		return bad("用户名需为 3 至 80 位，以英文字母或数字开头，可包含 . _ @ + -。")
	}
	if len(c.Password) < 12 || len(c.Password) > 256 {
		return bad("密码需为 12 至 256 字节。英文字母和数字各占 1 字节，常用汉字通常占 3 字节。")
	}
	return nil
}

func passwordHash(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, 600000, 32)
	if err != nil {
		return "", err
	}
	return "pbkdf2-sha256-600000:" + hex.EncodeToString(salt) + ":" + hex.EncodeToString(key), nil
}

func matchesPassword(password, hash string) bool {
	parts := strings.Split(hash, ":")
	if len(parts) != 3 || parts[0] != "pbkdf2-sha256-600000" {
		parts = []string{"pbkdf2-sha256-600000", strings.Repeat("00", 16), strings.Repeat("00", 32)}
	}
	salt, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	expected, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, 600000, 32)
	return err == nil && hash != "" && subtle.ConstantTimeCompare(key, expected) == 1
}

func bearer(r *http.Request) string {
	prefix, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(prefix, "Bearer") {
		return ""
	}
	return token
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (a *app) loadUser(ctx context.Context, q arQuery, id string) (user, error) {
	var u user
	err := q.QueryRowContext(ctx, `
		SELECT id,COALESCE(username,''),role,COALESCE(github_login,''),
		COALESCE((SELECT sum(amount) FROM xp_ledger WHERE user_id=users.id),0)
		FROM users WHERE id=? AND merged_into IS NULL`, id).
		Scan(&u.ID, &u.Username, &u.Role, &u.GitHubLogin, &u.XP)
	if u.Username == "" {
		u.Username = "游客"
	}
	switch {
	case u.GitHubLogin != "":
		u.GitHubStatus = "verified"
	case a.github.clientID != "":
		u.GitHubStatus = "unverified"
	default:
		u.GitHubStatus = "not_configured"
	}
	return u, err
}

func sessionUser(ctx context.Context, q arQuery, token string) (string, error) {
	if len(token) != 64 {
		return "", unauthenticated()
	}
	var id string
	err := q.QueryRowContext(ctx, `
		SELECT s.user_id FROM sessions s JOIN users u ON s.user_id=u.id
		WHERE token_hash=? AND expires_at>? AND u.merged_into IS NULL`, tokenHash(token), time.Now().Unix()).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", unauthenticated()
	}
	return id, err
}

func (a *app) session(ctx context.Context, token string) (user, error) {
	id, err := sessionUser(ctx, a.db, token)
	if err != nil {
		return user{}, err
	}
	u, err := a.loadUser(ctx, a.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return user{}, unauthenticated()
	}
	return u, err
}

func issue(ctx context.Context, tx *sql.Tx, id, role string) (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	token := hex.EncodeToString(value)
	lifetime := 30 * 24 * time.Hour
	if role == "guest" {
		lifetime = 365 * 24 * time.Hour
	}
	now := time.Now()
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=? AND expires_at<=?", id, now.Unix()); err != nil {
		return "", err
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO sessions VALUES(?,?,?)", tokenHash(token), id, now.Add(lifetime).Unix())
	return token, err
}

func (a *app) bootstrap(ctx context.Context, username, password string) error {
	if username == "" && password == "" {
		return nil
	}
	c := credentials{Username: username, Password: password}
	if err := validateCredentials(c); err != nil {
		return err
	}
	id, err := identifier()
	if err != nil {
		return err
	}
	hash, err := passwordHash(password)
	if err != nil {
		return err
	}
	return mutation(ctx, a.db, func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE role='admin')").Scan(&exists); err != nil {
			return err
		}
		if exists {
			return nil
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO users(id,username,password_hash,role) VALUES(?,?,?,'admin')", id, username, hash)
		if unique(err) {
			return conflict("初始化用户名已存在，无法直接提权。")
		}
		return err
	})
}

func (a *app) guest(w http.ResponseWriter, r *http.Request) error {
	if r.ContentLength != 0 {
		var body struct{}
		if err := decode(w, r, &body); err != nil {
			return err
		}
	}
	id, err := identifier()
	if err != nil {
		return err
	}
	result := loginResult{}
	err = mutation(r.Context(), a.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), "INSERT INTO users(id,role) VALUES(?,'guest')", id); err != nil {
			return err
		}
		result.Token, err = issue(r.Context(), tx, id, "guest")
		if err != nil {
			return err
		}
		result.User, err = a.loadUser(r.Context(), tx, id)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 201, result)
}

func (a *app) register(w http.ResponseWriter, r *http.Request) error {
	var c credentials
	if err := decode(w, r, &c); err != nil {
		return err
	}
	if err := validateCredentials(c); err != nil {
		return err
	}
	if err := a.consume(w, "credentials:"+a.clientIP(r)+":"+strings.ToLower(c.Username), 20); err != nil {
		return err
	}
	id, err := identifier()
	if err != nil {
		return err
	}
	hash, err := passwordHash(c.Password)
	if err != nil {
		return err
	}
	ctx := r.Context()
	result := loginResult{}
	err = mutation(ctx, a.db, func(tx *sql.Tx) error {
		if err := checkPreviousName(ctx, tx, c.Username, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO users(id,username,password_hash) VALUES(?,?,?)", id, c.Username, hash); err != nil {
			if unique(err) {
				return conflict("用户名已被使用。")
			}
			return err
		}
		if c.GuestToken != "" {
			if err := mergeGuest(ctx, tx, id, c.GuestToken); err != nil {
				return err
			}
		}
		result.Token, err = issue(ctx, tx, id, "student")
		if err != nil {
			return err
		}
		result.User, err = a.loadUser(ctx, tx, id)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 201, result)
}

func (a *app) login(w http.ResponseWriter, r *http.Request) error {
	var c credentials
	if err := decode(w, r, &c); err != nil {
		return err
	}
	invalid := failure{http.StatusUnauthorized, "INVALID_CREDENTIALS", "用户名或密码不正确。"}
	if err := validateCredentials(c); err != nil {
		return invalid
	}
	if err := a.consume(w, "credentials:"+a.clientIP(r)+":"+strings.ToLower(c.Username), 20); err != nil {
		return err
	}
	ctx := r.Context()
	var id, hash, role string
	err := a.db.QueryRowContext(ctx, "SELECT id,password_hash,role FROM users WHERE username=?", c.Username).Scan(&id, &hash, &role)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !matchesPassword(c.Password, hash) {
		return invalid
	}
	result := loginResult{}
	err = mutation(ctx, a.db, func(tx *sql.Tx) error {
		// A password or username change may have committed during verification.
		var current bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE id=? AND username=? AND password_hash=?)", id, c.Username, hash).Scan(&current); err != nil {
			return err
		}
		if !current {
			return invalid
		}
		if c.GuestToken != "" {
			if err := mergeGuest(ctx, tx, id, c.GuestToken); err != nil {
				return err
			}
		}
		result.Token, err = issue(ctx, tx, id, role)
		if err != nil {
			return err
		}
		result.User, err = a.loadUser(ctx, tx, id)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, result)
}

func (a *app) logout(w http.ResponseWriter, r *http.Request, _ user) error {
	_, err := a.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE token_hash=?", tokenHash(bearer(r)))
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (a *app) merge(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	var payload struct {
		GuestToken string `json:"guestToken"`
	}
	if err := decode(w, r, &payload); err != nil {
		return err
	}
	ctx := r.Context()
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		return mergeGuest(ctx, tx, u.ID, payload.GuestToken)
	})
	if err != nil {
		return err
	}
	return a.me(w, r, u)
}

func mergeGuest(ctx context.Context, tx *sql.Tx, target, guestToken string) error {
	if len(guestToken) != 64 {
		return bad("游客凭证无效。")
	}
	var guestID, claimed string
	err := tx.QueryRowContext(ctx, `
		SELECT u.id,COALESCE(u.merged_into,'') FROM sessions s JOIN users u ON u.id=s.user_id
		WHERE s.token_hash=? AND s.expires_at>? AND u.role='guest'`,
		tokenHash(guestToken), time.Now().Unix()).Scan(&guestID, &claimed)
	if errors.Is(err, sql.ErrNoRows) {
		return failure{400, "GUEST_SESSION_EXPIRED", "游客凭证无效或已过期。"}
	}
	if err != nil {
		return err
	}
	if claimed == target {
		return nil
	}
	if claimed != "" {
		return conflict("此游客已归属其他账号。")
	}
	var selfReviewed bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM reviews r JOIN submissions s ON s.id=r.submission_id
		WHERE s.user_id=? AND r.reviewer_id=?)`, guestID, target).Scan(&selfReviewed); err != nil {
		return err
	}
	if selfReviewed {
		return conflict("目标账号曾评审游客的作品，请由平台处理身份冲突。")
	}

	// Duplicate credit remains in the source ledger for auditing. Once claimed,
	// that ledger is inaccessible as a current account and cannot be claimed again.
	queries := []string{
		mergeTypingBest,
		mergeTypingReviews,
		`INSERT INTO micro_answers(user_id,task_id,task_version,question_index,solved,needs_retry,updated_at)
    SELECT ?,task_id,task_version,question_index,solved,needs_retry,updated_at FROM micro_answers WHERE user_id=?
    ON CONFLICT(user_id,task_id,task_version,question_index) DO UPDATE SET
    solved=max(solved,excluded.solved),
    needs_retry=CASE WHEN excluded.updated_at>updated_at THEN excluded.needs_retry ELSE needs_retry END,
    updated_at=max(updated_at,excluded.updated_at)`,
		"UPDATE OR IGNORE xp_ledger SET user_id=? WHERE user_id=?",
		`INSERT INTO completions(user_id,task_id,task_version,completed_at)
    SELECT ?,task_id,task_version,completed_at FROM completions WHERE user_id=?
    ON CONFLICT(user_id,task_id,task_version) DO UPDATE SET completed_at=min(completed_at,excluded.completed_at)`,
		`INSERT INTO progress(user_id,task_id,task_version,updated_at,tutorial_completed_at)
		SELECT ?,task_id,task_version,updated_at,tutorial_completed_at FROM progress WHERE user_id=?
		ON CONFLICT(user_id,task_id) DO UPDATE SET
		task_version=max(excluded.task_version,progress.task_version),
		updated_at=max(excluded.updated_at,progress.updated_at),
		tutorial_completed_at=COALESCE(min(excluded.tutorial_completed_at,progress.tutorial_completed_at),
		 progress.tutorial_completed_at,excluded.tutorial_completed_at)`,
		// Preserve the selected course when several rows were saved in the same millisecond.
		`INSERT INTO lesson_reading(user_id,task_id,task_version,course_id,completed,updated_at)
		SELECT ?,task_id,task_version,course_id,completed,updated_at FROM lesson_reading
		WHERE user_id=? ORDER BY updated_at,rowid
		ON CONFLICT(user_id,task_id,task_version,course_id) DO UPDATE SET
		completed=max(lesson_reading.completed,excluded.completed),
		updated_at=max(lesson_reading.updated_at,excluded.updated_at),
		rowid=CASE WHEN excluded.updated_at>=lesson_reading.updated_at THEN excluded.rowid ELSE lesson_reading.rowid END`,
		`INSERT INTO learning_checks(user_id,task_id,report,updated_at)
         SELECT ?,task_id,report,updated_at FROM learning_checks WHERE user_id=?
         ON CONFLICT(user_id,task_id) DO UPDATE SET report=excluded.report,updated_at=excluded.updated_at
         WHERE excluded.updated_at>learning_checks.updated_at`,
		"UPDATE OR IGNORE repositories SET user_id=? WHERE user_id=?",
		"UPDATE submissions SET user_id=? WHERE user_id=?",
		"UPDATE notifications SET user_id=? WHERE user_id=?",
		"UPDATE users SET merged_into=? WHERE id=? AND merged_into IS NULL",
	}
	for _, query := range queries {
		if _, err := tx.ExecContext(ctx, query, target, guestID); err != nil {
			return err
		}
	}
	if err := refreshMentoring(ctx, tx, target); err != nil {
		return err
	}
	return audited(ctx, tx, user{ID: target}, "guest.claim", guestID, "")
}

type taskCompletion struct {
	TaskID      string `json:"taskId"`
	TaskVersion int64  `json:"taskVersion"`
	CompletedAt string `json:"completedAt"`
}

type taskProgress struct {
	TaskID              string  `json:"taskId"`
	TaskVersion         int64   `json:"taskVersion"`
	UpdatedAt           string  `json:"updatedAt"`
	TutorialCompletedAt *string `json:"tutorialCompletedAt"`
}

type ability struct {
	Dimension     string `json:"dimension"`
	Level         *int   `json:"level"`
	RoundID       string `json:"roundId,omitempty"`
	EarnedAt      string `json:"earnedAt,omitempty"`
	RubricVersion int64  `json:"rubricVersion,omitempty"`
	SubmissionID  string `json:"submissionId,omitempty"`
	Evidence      string `json:"evidence,omitempty"`
}

var dimensions = []string{"frontend", "backend", "database", "deployment", "testing", "design", "communication", "coordination"}

func (a *app) me(w http.ResponseWriter, r *http.Request, actor user) error {
	ctx := r.Context()
	result := struct {
		user
		Practice   practiceStats    `json:"practice"`
		Completion []taskCompletion `json:"completion"`
		Progress   []taskProgress   `json:"progress"`
		Abilities  []ability        `json:"abilities"`
	}{Completion: []taskCompletion{}, Progress: []taskProgress{}, Abilities: []ability{}}
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		var err error
		if result.user, err = a.loadUser(ctx, tx, actor.ID); err != nil {
			return err
		}
		result.Completion, err = readRows(ctx, tx, `
			SELECT task_id,task_version,completed_at FROM completions WHERE user_id=? ORDER BY completed_at DESC`,
			func(rows *sql.Rows) (taskCompletion, error) {
				var v taskCompletion
				e := rows.Scan(&v.TaskID, &v.TaskVersion, &v.CompletedAt)
				return v, e
			}, actor.ID)
		if err != nil {
			return err
		}
		result.Progress, err = readRows(ctx, tx, `
			SELECT task_id,task_version,updated_at,tutorial_completed_at FROM progress WHERE user_id=? ORDER BY updated_at DESC`,
			func(rows *sql.Rows) (taskProgress, error) {
				var v taskProgress
				e := rows.Scan(&v.TaskID, &v.TaskVersion, &v.UpdatedAt, &v.TutorialCompletedAt)
				return v, e
			}, actor.ID)
		if err != nil {
			return err
		}
		if result.Practice, err = practice(ctx, tx, actor.ID, time.Now()); err != nil {
			return err
		}
		result.Abilities, err = effectiveAbilities(ctx, tx, actor.ID)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, result)
}

// Shared by the learning client and growth profiles. Only effective,
// non-revoked ratings qualify, and an unassessed dimension stays null.
func effectiveAbilities(ctx context.Context, q arQuery, id string) ([]ability, error) {
	items := make([]ability, 0, len(dimensions))
	for _, dimension := range dimensions {
		v := ability{Dimension: dimension}
		err := q.QueryRowContext(ctx, `
				SELECT a.level,a.round_id,a.earned_at,s.rubric_version,s.id,a.evidence
				FROM abilities a JOIN rating_rounds rr ON rr.id=a.round_id JOIN submissions s ON s.id=rr.submission_id
				WHERE s.user_id=? AND rr.status='effective' AND a.dimension=? AND a.revoked_at IS NULL AND a.level IS NOT NULL
				ORDER BY a.level DESC,a.earned_at DESC,rr.id DESC LIMIT 1`, id, dimension).
			Scan(&v.Level, &v.RoundID, &v.EarnedAt, &v.RubricVersion, &v.SubmissionID, &v.Evidence)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		items = append(items, v)
	}
	return items, nil
}

type rowsQuery interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readRows[T any](ctx context.Context, q rowsQuery, query string, scan func(*sql.Rows) (T, error), args ...any) ([]T, error) {
	items := make([]T, 0)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		value, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, value)
	}
	return items, rows.Err()
}

func checkPreviousName(ctx context.Context, tx *sql.Tx, name, id string) error {
	var taken bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM previous_usernames WHERE username=? AND user_id<>?)", name, id).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return conflict("用户名已被使用。")
	}
	return nil
}

func (a *app) changeCredentials(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	var input struct {
		CurrentPassword string  `json:"currentPassword"`
		Username        *string `json:"username"`
		NewPassword     *string `json:"newPassword"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	if (input.Username == nil) == (input.NewPassword == nil) {
		return bad("请单独修改用户名或密码。")
	}
	if len(input.CurrentPassword) < 12 || len(input.CurrentPassword) > 256 {
		return bad("当前密码不正确。")
	}
	ctx := r.Context()
	var oldHash string
	if err := a.db.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=?", u.ID).Scan(&oldHash); err != nil {
		return err
	}
	if !matchesPassword(input.CurrentPassword, oldHash) {
		return bad("当前密码不正确。")
	}
	next := credentials{Username: u.Username, Password: input.CurrentPassword}
	if input.Username != nil {
		next.Username = *input.Username
	}
	if input.NewPassword != nil {
		next.Password = *input.NewPassword
	}
	if err := validateCredentials(next); err != nil {
		return err
	}
	hash := oldHash
	if input.NewPassword != nil {
		if next.Password == input.CurrentPassword {
			return bad("新密码不能与当前密码相同。")
		}
		var err error
		hash, err = passwordHash(next.Password)
		if err != nil {
			return err
		}
	} else if next.Username == u.Username {
		return bad("请输入新的用户名。")
	}
	token := bearer(r)
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		id, err := sessionUser(ctx, tx, token)
		if err != nil {
			return err
		}
		if id != u.ID {
			return unauthenticated()
		}
		if input.Username != nil {
			if err := checkPreviousName(ctx, tx, next.Username, u.ID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO previous_usernames(username,user_id) VALUES(?,?) ON CONFLICT(username) DO NOTHING", u.Username, u.ID); err != nil {
				return err
			}
		}
		result, err := tx.ExecContext(ctx, "UPDATE users SET username=?,password_hash=? WHERE id=? AND password_hash=? AND username COLLATE BINARY=?", next.Username, hash, u.ID, oldHash, u.Username)
		if unique(err) {
			return conflict("用户名已被使用。")
		}
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return conflict("账号信息已更新，请刷新后重试。")
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=? AND token_hash<>?", u.ID, tokenHash(token))
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, map[string]string{"username": next.Username})
}
