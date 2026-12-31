package main

import (
	"compress/gzip"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"allstack/internal/content"
	"allstack/internal/replay"
)

type app struct {
	releaseDir      string
	releaseKey      string
	ratingReviewers int
	db              *sql.DB
	courses         *content.Store
	github          *github
	replayer        replayRunner
	origins         map[string]bool
	limitMu         sync.Mutex
	limits          map[string]limitWindow
	trustProxy      bool
}

type limitWindow struct {
	until time.Time
	count int
}

type failure struct {
	status  int
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e failure) Error() string { return e.Message }

func bad(message string) error      { return failure{400, "INVALID_INPUT", message} }
func denied() error                 { return failure{403, "FORBIDDEN", "没有此操作的权限。"} }
func missing() error                { return failure{404, "NOT_FOUND", "没有找到对应记录。"} }
func conflict(message string) error { return failure{409, "CONFLICT", message} }
func unauthenticated() error {
	return failure{401, "AUTH_REQUIRED", "请登录或建立游客身份。"}
}
func databaseError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return missing()
	}
	return err
}

type endpoint func(http.ResponseWriter, *http.Request) error

func route(m *http.ServeMux, pattern string, handler endpoint) {
	m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		err := handler(w, r)
		if err == nil {
			return
		}
		var e failure
		if !errors.As(err, &e) {
			log.Printf("%s %s: %v", r.Method, pattern, err)
			e = failure{500, "INTERNAL_ERROR", "服务器暂时无法处理此请求。"}
		}
		_ = respond(w, e.status, e)
	})
}

// JSON errors use the same media type and character encoding as successful responses.
func respond(w http.ResponseWriter, status int, value any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(value)
}

func decode(w http.ResponseWriter, r *http.Request, value any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		var max *http.MaxBytesError
		if errors.As(err, &max) {
			return failure{413, "PAYLOAD_TOO_LARGE", "请求内容超过限制。"}
		}
		return bad("请求格式不正确。")
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return bad("请求必须只包含一个 JSON 对象。")
	}
	return nil
}

type actorEndpoint func(http.ResponseWriter, *http.Request, user) error

func (a *app) secured(handler actorEndpoint) endpoint {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := a.session(r.Context(), bearer(r))
		if err != nil {
			return err
		}
		return handler(w, r, u)
	}
}

func (a *app) admin(handler actorEndpoint) endpoint {
	return a.secured(func(w http.ResponseWriter, r *http.Request, u user) error {
		if u.Role != "admin" {
			return denied()
		}
		return handler(w, r, u)
	})
}

func (a *app) clientIP(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if a.trustProxy && net.ParseIP(ip).IsLoopback() {
		if forwarded := net.ParseIP(r.Header.Get("X-Real-IP")); forwarded != nil {
			ip = forwarded.String()
		}
	}
	return ip
}

func (a *app) consume(w http.ResponseWriter, key string, maximum int) error {
	now := time.Now()
	a.limitMu.Lock()
	defer a.limitMu.Unlock()
	if _, exists := a.limits[key]; !exists && len(a.limits) >= 8192 {
		for k, entry := range a.limits {
			if !entry.until.After(now) {
				delete(a.limits, k)
			}
		}
		if len(a.limits) >= 8192 {
			w.Header().Set("Retry-After", "60")
			return failure{429, "RATE_LIMITED", "请求太频繁，请在一分钟后重试。"}
		}
	}
	entry := a.limits[key]
	if !entry.until.After(now) {
		entry = limitWindow{until: now.Add(time.Minute)}
	}
	entry.count++
	a.limits[key] = entry
	if entry.count > maximum {
		wait := int((entry.until.Sub(now) + time.Second - 1) / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		return failure{429, "RATE_LIMITED", fmt.Sprintf("请求太频繁，请在 %d 秒后重试。", wait)}
	}
	return nil
}

func (a *app) limited(bucket string, maximum int, handler endpoint) endpoint {
	return func(w http.ResponseWriter, r *http.Request) error {
		if err := a.consume(w, bucket+":"+a.clientIP(r), maximum); err != nil {
			return err
		}
		return handler(w, r)
	}
}

// Classrooms frequently share an outgoing IP. Once authenticated, assign each
// learner their own quota across sessions, including merged accounts.
func (a *app) actorLimited(bucket string, maximum int, handler actorEndpoint) endpoint {
	return a.secured(func(w http.ResponseWriter, r *http.Request, actor user) error {
		if err := a.consume(w, bucket+":user:"+actor.ID, maximum); err != nil {
			return err
		}
		return handler(w, r, actor)
	})
}

func (a *app) routes() http.Handler {
	m := http.NewServeMux()
	a.releaseRoutes(m)
	a.feedbackRoutes(m)
	a.questionRoutes(m)
	a.homeRoutes(m)
	a.studentRoutes(m)
	a.jobRoutes(m)
	a.typingRoutes(m)
	route(m, "GET /api/micro/{id}", a.secured(a.microState))
	route(m, "POST /api/micro/{id}/answer", a.actorLimited("micro", 240, a.microAnswer))
	studentSite(m)
	route(m, "GET /healthz", func(w http.ResponseWriter, r *http.Request) error {
		if err := a.db.PingContext(r.Context()); err != nil {
			return err
		}
		return respond(w, 200, map[string]string{"status": "ok"})
	})
	route(m, "GET /api/content/sync", func(w http.ResponseWriter, r *http.Request) error { return a.syncContent(w, r, false) })
	route(m, "GET /api/admin/content/sync", a.admin(func(w http.ResponseWriter, r *http.Request, _ user) error { return a.syncContent(w, r, true) }))
	route(m, "POST /api/auth/guest", a.limited("guest", 120, a.guest))
	route(m, "POST /api/auth/register", a.limited("register", 120, a.register))
	route(m, "POST /api/auth/login", a.limited("login", 180, a.login))
	route(m, "POST /api/auth/merge", a.actorLimited("credentials", 20, a.merge))
	route(m, "PATCH /api/me/credentials", a.actorLimited("account-change", 6, a.changeCredentials))
	route(m, "POST /api/auth/logout", a.secured(a.logout))
	route(m, "GET /api/me", a.secured(a.me))
	route(m, "GET /api/growth/{id}", a.secured(a.growth))
	route(m, "GET /api/admin/growth", a.admin(a.growthList))
	route(m, "GET /api/admin/users/{id}/replays", a.admin(a.adminReplays))
	route(m, "POST /api/progress/{id}", a.secured(a.markProgress))
	route(m, "GET /api/repositories/{scope}/{id}", a.secured(a.getRepository))
	route(m, "PUT /api/repositories/{scope}/{id}", a.secured(a.putRepository))
	route(m, "POST /api/submissions", a.actorLimited("submissions", 24, a.submit))
	route(m, "GET /api/submissions", a.secured(a.listSubmissions))
	route(m, "GET /api/submissions/{id}", a.secured(a.submissionDetail))
	route(m, "POST /api/submissions/{id}/verify", a.actorLimited("submissions", 24, a.retryVerification))
	route(m, "POST /api/submissions/{id}/review", a.secured(a.review))
	route(m, "GET /api/reviews", a.secured(a.listReviews))
	route(m, "GET /api/submissions/{id}/comments", a.secured(a.comments))
	route(m, "POST /api/submissions/{id}/comments", a.actorLimited("comments", 30, a.comment))
	route(m, "GET /api/mentors", a.secured(a.mentors))
	route(m, "GET /api/mentors/graduations", a.secured(a.graduations))
	route(m, "GET /api/mentors/candidates", a.actorLimited("mentor-search", 90, a.mentorCandidates))
	route(m, "POST /api/mentors", a.actorLimited("social", 24, a.requestMentor))
	route(m, "PATCH /api/mentors/{id}", a.secured(a.updateMentor))
	route(m, "GET /api/organizations", a.secured(a.organizations))
	route(m, "POST /api/organizations", a.secured(a.createOrganization))
	route(m, "POST /api/organizations/join", a.actorLimited("social", 24, a.joinOrganization))
	route(m, "GET /api/organizations/{id}", a.secured(a.organizationDetail))
	route(m, "PUT /api/organizations/{id}/assignments/{taskId}", a.secured(a.assignTask))
	route(m, "PUT /api/organizations/{id}/members/{userId}", a.secured(a.editMember))
	route(m, "GET /api/notifications", a.secured(a.notifications))
	route(m, "PATCH /api/notifications/{id}", a.secured(a.notificationRead))
	route(m, "POST /api/github/device", a.actorLimited("github", 30, a.startGitHub))
	route(m, "POST /api/github/device/{id}", a.actorLimited("github", 30, a.pollGitHub))
	route(m, "POST /api/ratings", a.secured(a.newRating))
	route(m, "GET /api/ratings", a.secured(a.listRatings))
	route(m, "GET /api/ratings/{id}", a.secured(a.ratingDetail))
	route(m, "POST /api/ratings/{id}/score", a.secured(a.scoreRating))
	route(m, "GET /api/admin/drafts", a.admin(a.drafts))
	route(m, "PUT /api/admin/drafts/{group}/{id}", a.admin(a.saveDraft))
	route(m, "DELETE /api/admin/drafts/{group}/{id}", a.admin(a.removeDraft))
	route(m, "POST /api/admin/publish", a.admin(a.publish))
	route(m, "POST /api/admin/content/import", a.admin(a.importContent))
	route(m, "DELETE /api/admin/draft-changes/{group}/{id}", a.admin(a.discardDraft))
	route(m, "GET /api/admin/project-choices", a.admin(a.projectChoices))
	route(m, "GET /api/admin/overview", a.admin(a.overview))
	route(m, "GET /api/admin/users", a.admin(a.users))
	route(m, "PUT /api/admin/users/{id}/role", a.admin(a.editRole))
	route(m, "GET /api/admin/review-tasks", a.admin(a.reviewTasks))
	route(m, "PUT /api/admin/review-fallback", a.admin(a.editReviewFallback))
	route(m, "PUT /api/admin/users/{id}/review-tasks", a.admin(a.editReviewTasks))
	route(m, "PUT /api/admin/users/{id}/qualifications", a.admin(a.editQualifications))
	route(m, "POST /api/admin/users/{id}/xp", a.admin(a.adjustXP))
	route(m, "POST /api/admin/ratings/{id}/assign", a.admin(a.assignRating))
	route(m, "POST /api/admin/ratings/{id}/resolve", a.admin(a.resolveRating))
	route(m, "POST /api/admin/ratings/{id}/revoke", a.admin(a.revokeRating))
	route(m, "GET /api/admin/audit", a.admin(a.audit))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			w.Header().Set("Vary", "Origin")
			if a.origins[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		m.ServeHTTP(w, r)
	})
}

func (a *app) syncContent(w http.ResponseWriter, r *http.Request, teacher bool) error {
	var since int64
	if raw := r.URL.Query().Get("sinceVersion"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value < 0 {
			return bad("同步版本不正确。")
		}
		since = value
	}
	batch, err := a.courses.Sync(r.Context(), since)
	if errors.Is(err, content.ErrVersion) {
		return failure{409, "CONTENT_RESYNC_REQUIRED", "课程版本无法继续同步，请重新获取公共课程。"}
	}
	if err != nil {
		return err
	}
	if !teacher {
		batch = batch.Public()
	} else {
		w.Header().Set("Cache-Control", "private, no-store")
	}
	w.Header().Add("Vary", "Accept-Encoding")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Encoding", "gzip")
		w.WriteHeader(200)
		writer := gzip.NewWriter(w)
		defer writer.Close()
		return json.NewEncoder(writer).Encode(batch)
	}
	return respond(w, 200, batch)
}

func (a *app) drafts(w http.ResponseWriter, r *http.Request, _ user) error {
	value, err := a.courses.Drafts(r.Context())
	if err != nil {
		return err
	}
	return respond(w, 200, value)
}

func (a *app) saveDraft(w http.ResponseWriter, r *http.Request, _ user) error {
	var record content.Record
	if err := decode(w, r, &record); err != nil {
		return err
	}
	if record.ID != "" && record.ID != r.PathValue("id") {
		return bad("记录 ID 与地址不一致。")
	}
	record.ID = r.PathValue("id")
	if replay.Dynamic(record) {
		if _, err := replay.Plan(record); err != nil {
			return bad(err.Error())
		}
	}
	if err := a.courses.SaveDraft(r.Context(), r.PathValue("group"), record); err != nil {
		return bad(err.Error())
	}
	return respond(w, 200, record)
}

func (a *app) removeDraft(w http.ResponseWriter, r *http.Request, _ user) error {
	if err := a.courses.RemoveDraft(r.Context(), r.PathValue("group"), r.PathValue("id")); err != nil {
		return bad(err.Error())
	}
	w.WriteHeader(204)
	return nil
}

func (a *app) publish(w http.ResponseWriter, r *http.Request, u user) error {
	ctx := r.Context()
	value, err := a.courses.PublishWith(ctx, func(tx *sql.Tx, batch content.Batch) error {
		for _, group := range []string{"tasks", "projects"} {
			for _, task := range batch.Upserts[group] {
				if replay.Dynamic(task) {
					if _, err := replay.Plan(task); err != nil {
						return bad(task.Title + " · " + err.Error())
					}
				}
			}
		}
		if err := refreshMentoring(ctx, tx, ""); err != nil {
			return err
		}
		return audited(ctx, tx, u, "content.publish", strconv.FormatInt(batch.ToVersion, 10), "")
	})
	if err != nil {
		return bad(err.Error())
	}
	return respond(w, 200, value)
}

func pagination(r *http.Request) (limit, offset int) {
	limit, _ = strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ = strconv.Atoi(r.URL.Query().Get("offset"))
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	if offset < 0 {
		offset = 0
	}
	return
}

func writeList(w http.ResponseWriter, items any) error {
	return respond(w, 200, map[string]any{"items": items})
}

func identifier() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func mutation(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

type arQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func audited(ctx context.Context, tx *sql.Tx, u user, action, target, detail string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO audit(actor_id,action,target,detail) VALUES(?,?,?,?)", u.ID, action, target, detail)
	return err
}

func unique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func validateLength(value string, limit int, label string) error {
	if len(value) > limit {
		return bad(fmt.Sprintf("%s超过长度限制。", label))
	}
	return nil
}
