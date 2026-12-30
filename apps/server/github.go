package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const githubRoot = "https://github.com/"
const githubAPI = "https://api.github.com"

type github struct {
	client   *http.Client
	token    string
	clientID string
	mu       sync.Mutex
	cache    map[string]cachedVerification
}

type cachedVerification struct {
	value   verification
	expires time.Time
}

type verification struct {
	treeSHA        string // immutable tree for this exact commit and directory, never accepted from a client
	Repository     string `json:"repository"`
	RepositoryID   int64  `json:"repositoryId"`
	CommitSHA      string `json:"commitSha"`
	CommitMessage  string `json:"commitMessage"`
	PRURL          string `json:"prUrl,omitempty"`
	PRRepositoryID int64  `json:"prRepositoryId,omitempty"`
}

type githubRef struct {
	owner, repo, sha, pull string
}

var githubName = regexp.MustCompile("^[0-9A-Za-z_.-]{1,100}$")
var fullSHA = regexp.MustCompile("^[a-fA-F0-9]{40}$")
var pullNumber = regexp.MustCompile("^[1-9][0-9]{0,11}$")

func parseGitHub(raw, sha string) (githubRef, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return githubRef{}, bad("请填写公开 GitHub 仓库、提交或拉取请求的 HTTPS 链接。")
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), "/"), "/")
	if len(parts) != 2 && len(parts) != 4 {
		return githubRef{}, bad("GitHub 链接格式不正确。")
	}
	ref := githubRef{owner: parts[0], repo: strings.TrimSuffix(parts[1], ".git"), sha: strings.ToLower(sha)}
	for _, segment := range []string{ref.owner, ref.repo} {
		if !githubName.MatchString(segment) || segment == "." || segment == ".." {
			return githubRef{}, bad("GitHub 仓库名称不正确。")
		}
	}
	if ref.sha != "" && !fullSHA.MatchString(ref.sha) {
		return githubRef{}, bad("请填写完整的 40 位提交 SHA。")
	}
	if len(parts) == 4 {
		switch {
		case parts[2] == "commit" && fullSHA.MatchString(parts[3]):
			if ref.sha != "" && !strings.EqualFold(ref.sha, parts[3]) {
				return githubRef{}, bad("链接中的 SHA 与填写的 SHA 不一致。")
			}
			ref.sha = strings.ToLower(parts[3])
		case parts[2] == "pull" && pullNumber.MatchString(parts[3]):
			ref.pull = parts[3]
		default:
			return githubRef{}, bad("请使用完整提交链接或拉取请求链接。")
		}
	}
	return ref, nil
}

func normalizeDirectory(raw string) (string, error) {
	if raw == "" || raw == "." {
		return "", nil
	}
	if len(raw) > 512 || strings.Contains(raw, "\\") || strings.Contains(raw, ":") || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return "", bad("项目目录须使用仓库相对路径。")
	}
	raw = strings.TrimSuffix(raw, "/")
	parts := strings.Split(raw, "/")
	if len(parts) > 12 {
		return "", bad("项目目录层级超过限制。")
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") {
			return "", bad("项目目录须使用仓库相对路径。")
		}
	}
	return raw, nil
}

func (ref githubRef) name() string { return ref.owner + "/" + ref.repo }

func newGitHub(token, clientID string) *github {
	return &github{
		client: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }},
		token:  token, clientID: clientID, cache: make(map[string]cachedVerification),
	}
}

var verificationPending = failure{503, "GITHUB_VERIFICATION_PENDING", "GitHub 暂时无法核验，请稍后重试。"}

func (g *github) request(ctx context.Context, method, target, token string, form url.Values, response any) error {
	return g.requestLimit(ctx, method, target, token, form, response, 8<<20)
}

func (g *github) requestLimit(ctx context.Context, method, target, token string, form url.Values, response any, maxBytes int64) error {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "allstack-apprentice/1")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if strings.HasPrefix(target, githubAPI+"/") {
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := g.client.Do(req)
	if err != nil {
		return verificationPending
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 429 || res.StatusCode == 301 || res.StatusCode == 302 || res.StatusCode >= 500 {
		return verificationPending
	}
	if res.StatusCode == 404 || res.StatusCode == 409 || res.StatusCode == 422 {
		return failure{422, "GITHUB_METADATA_INVALID", "无法核验公开仓库、提交或项目目录，请确认作品已推送。"}
	}
	if res.StatusCode != 200 {
		return verificationPending
	}
	decoder := json.NewDecoder(io.LimitReader(res.Body, maxBytes))
	if err := decoder.Decode(response); err != nil {
		return verificationPending
	}
	return nil
}

type githubRepo struct {
	ID       int64  `json:"id"`
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
}

func githubFullName(repo githubRepo) (string, error) {
	name, err := parseGitHub(githubRoot+repo.FullName, "")
	if err != nil || repo.ID == 0 || repo.Private {
		return "", failure{422, "GITHUB_PUBLIC_REPO_REQUIRED", "当前版本支持公开仓库。请检查实际存放源码的仓库。"}
	}
	return name.name(), nil
}

func (g *github) verify(ctx context.Context, ref githubRef, directory string) (verification, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	name, sha := ref.name(), ref.sha
	key := strings.ToLower(name) + "@" + sha + "/" + directory
	if ref.pull == "" {
		g.mu.Lock()
		cached := g.cache[key]
		g.mu.Unlock()
		if time.Now().Before(cached.expires) {
			return cached.value, nil
		}
	}
	result := verification{}
	var repo githubRepo
	if ref.pull != "" {
		var pr struct {
			Head struct {
				SHA  string     `json:"sha"`
				Repo githubRepo `json:"repo"`
			} `json:"head"`
			Base struct {
				Repo githubRepo `json:"repo"`
			} `json:"base"`
		}
		if err := g.request(ctx, "GET", githubAPI+"/repos/"+name+"/pulls/"+ref.pull, g.token, nil, &pr); err != nil {
			return result, err
		}
		if !fullSHA.MatchString(pr.Head.SHA) || pr.Base.Repo.ID == 0 {
			return result, verificationPending
		}
		if sha != "" && !strings.EqualFold(pr.Head.SHA, sha) {
			return result, conflict("拉取请求的源提交已经变化，请重新确认版本。")
		}
		result.PRURL = githubRoot + name + "/pull/" + ref.pull
		result.PRRepositoryID = pr.Base.Repo.ID
		repo = pr.Head.Repo
		name, sha = repo.FullName, strings.ToLower(pr.Head.SHA)
	} else {
		if err := g.request(ctx, "GET", githubAPI+"/repos/"+name, g.token, nil, &repo); err != nil {
			return result, err
		}
	}
	name, err := githubFullName(repo)
	if err != nil {
		return result, err
	}
	result.Repository = githubRoot + name
	result.RepositoryID = repo.ID
	result.CommitSHA = sha
	var commit struct {
		SHA     string `json:"sha"`
		Message string `json:"message"`
		Tree    struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := g.request(ctx, "GET", githubAPI+"/repos/"+name+"/git/commits/"+sha, g.token, nil, &commit); err != nil {
		return result, err
	}
	if !strings.EqualFold(commit.SHA, sha) || !fullSHA.MatchString(commit.Tree.SHA) {
		return result, verificationPending
	}
	result.CommitMessage = strings.SplitN(commit.Message, "\n", 2)[0]
	if len(result.CommitMessage) > 512 {
		result.CommitMessage = strings.ToValidUTF8(result.CommitMessage[:512], "")
	}
	tree := commit.Tree.SHA
	if directory != "" {
		for segment := range strings.SplitSeq(directory, "/") {
			var data struct {
				Truncated bool                                     `json:"truncated"`
				Tree      []struct{ Path, Mode, Type, SHA string } `json:"tree"`
			}
			if err := g.request(ctx, "GET", githubAPI+"/repos/"+name+"/git/trees/"+tree, g.token, nil, &data); err != nil {
				return result, err
			}
			tree = ""
			for _, entry := range data.Tree {
				if entry.Path == segment && entry.Type == "tree" && entry.Mode == "040000" && fullSHA.MatchString(entry.SHA) {
					tree = entry.SHA
					break
				}
			}
			if tree == "" {
				if data.Truncated {
					return result, verificationPending
				}
				return result, failure{422, "GITHUB_DIRECTORY_NOT_FOUND", "固定提交中没有该项目目录。"}
			}
		}
	}
	result.treeSHA = tree
	if ref.pull == "" {
		g.mu.Lock()
		if len(g.cache) >= 1024 {
			for item, entry := range g.cache {
				if time.Now().After(entry.expires) {
					delete(g.cache, item)
				}
			}
		}
		if len(g.cache) < 1024 {
			g.cache[key] = cachedVerification{result, time.Now().Add(15 * time.Minute)}
		}
		g.mu.Unlock()
	}
	return result, nil
}

func (a *app) startGitHub(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	if a.github.clientID == "" {
		return failure{503, "GITHUB_NOT_CONFIGURED", "GitHub 身份绑定未配置，公开链接提交仍可使用。"}
	}
	var githubCode struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int64  `json:"expires_in"`
		Interval        int64  `json:"interval"`
	}
	if err := a.github.request(r.Context(), "POST", githubRoot+"login/device/code", "", url.Values{"client_id": {a.github.clientID}}, &githubCode); err != nil {
		return err
	}
	if githubCode.DeviceCode == "" || githubCode.UserCode == "" || githubCode.VerificationURI != githubRoot+"login/device" || githubCode.ExpiresIn < 1 || githubCode.Interval < 1 {
		return verificationPending
	}
	id, err := identifier()
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	err = mutation(r.Context(), a.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM github_device WHERE user_id=? OR expires_at<=?", u.ID, now); err != nil {
			return err
		}
		_, err := tx.ExecContext(r.Context(), "INSERT INTO github_device VALUES(?,?,?,?,?,?)", id, u.ID, githubCode.DeviceCode, now+githubCode.ExpiresIn, now+githubCode.Interval, githubCode.Interval)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 201, map[string]any{"id": id, "userCode": githubCode.UserCode, "verificationUri": githubCode.VerificationURI, "expiresIn": githubCode.ExpiresIn, "interval": githubCode.Interval})
}

func (a *app) pollGitHub(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	if a.github.clientID == "" {
		return failure{503, "GITHUB_NOT_CONFIGURED", "GitHub 身份绑定未配置。"}
	}
	ctx := r.Context()
	id := r.PathValue("id")
	var code string
	var interval, expiresAt, nextPoll int64
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, "SELECT device_code,expires_at,next_poll,interval_seconds FROM github_device WHERE id=? AND user_id=?", id, u.ID).
			Scan(&code, &expiresAt, &nextPoll, &interval)
		if err != nil {
			return databaseError(err)
		}
		now := time.Now().Unix()
		if expiresAt <= now {
			return failure{410, "DEVICE_EXPIRED", "授权码已过期，请重新发起授权。"}
		}
		if nextPoll > now {
			w.Header().Set("Retry-After", strconv.FormatInt(nextPoll-now, 10))
			return failure{429, "DEVICE_WAIT", "请等待 GitHub 授权结果。"}
		}
		_, err = tx.ExecContext(ctx, "UPDATE github_device SET next_poll=? WHERE id=?", now+interval, id)
		return err
	})
	if err != nil {
		return err
	}
	var token struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := a.github.request(ctx, "POST", githubRoot+"login/oauth/access_token", "", url.Values{
		"client_id": {a.github.clientID}, "device_code": {code}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"},
	}, &token); err != nil {
		return err
	}
	switch token.Error {
	case "":
	case "slow_down":
		interval += 5
		if _, err := a.db.ExecContext(ctx, "UPDATE github_device SET interval_seconds=?,next_poll=? WHERE id=?", interval, time.Now().Unix()+interval, id); err != nil {
			return err
		}
		fallthrough
	case "authorization_pending":
		return respond(w, 202, map[string]any{"status": "pending", "interval": interval})
	case "expired_token", "access_denied":
		return failure{410, "DEVICE_EXPIRED", "授权已取消或过期，请重新发起。"}
	default:
		return verificationPending
	}
	if token.AccessToken == "" {
		return verificationPending
	}
	var identity struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	}
	// The OAuth token is used once to read the verified account and is never stored.
	if err := a.github.request(ctx, "GET", githubAPI+"/user", token.AccessToken, nil, &identity); err != nil {
		return err
	}
	if identity.ID <= 0 || identity.Login == "" {
		return verificationPending
	}
	err = mutation(ctx, a.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM github_device WHERE id=? AND user_id=?", id, u.ID)
		if err != nil {
			return err
		}
		applied, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if applied != 1 {
			return conflict("授权请求已被替换。")
		}
		if _, err = tx.ExecContext(ctx, "UPDATE users SET github_id=?,github_login=? WHERE id=?", identity.ID, identity.Login, u.ID); err != nil {
			if unique(err) {
				return conflict("该 GitHub 身份已与其他账户绑定。")
			}
			return err
		}
		return audited(ctx, tx, u, "github.bind", u.ID, strconv.FormatInt(identity.ID, 10))
	})
	if err != nil {
		return err
	}
	return respond(w, 200, map[string]string{"status": "verified", "githubLogin": identity.Login})
}

func isVerificationPending(err error) bool { return errors.Is(err, verificationPending) }
