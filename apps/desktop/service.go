package main

import (
	"allstack/internal/acceptance"
	"allstack/internal/content"
	"allstack/internal/database"
	"allstack/internal/localstore"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zalando/go-keyring"
)

type Desktop struct {
	updater       *clientUpdater
	release       int64
	quizMu        sync.Mutex
	offlineTasks  map[string]content.Record
	offlineMode   atomic.Bool
	progressMu    sync.Mutex
	root          string
	portableCache string
	serverMu      sync.Mutex
	servers       serverSettings
	cache         *content.Cache
	store         *localstore.Store
	catalog       *sql.DB
	cloud         *url.URL
	client        *http.Client
	runner        acceptance.Config
	choose        func(string) (string, error)
	openURL       func(string) error
	key           string
	token         string
	guest         bool
	profile       string
	sessionMu     sync.Mutex // serialize guest creation, sign-in and logout
	authMu        sync.Mutex // protect profile access and adoption by local operations
	syncMu        sync.Mutex
	checkMu       sync.Mutex
	cancel        context.CancelFunc
	checkDone     chan struct{}
}

func newDesktop(ctx context.Context, root, endpoint, runnerDir string) (*Desktop, error) {
	remote, err := serverURL(endpoint)
	if err != nil {
		return nil, err
	}
	directory, err := serverDirectory(root, remote.String())
	if err != nil {
		return nil, err
	}
	personal, err := database.Open(ctx, filepath.Join(directory, "personal.db"))
	if err != nil {
		return nil, err
	}
	store, err := localstore.New(ctx, personal)
	if err != nil {
		personal.Close()
		return nil, err
	}
	catalogPath := filepath.Join(directory, "content.db")
	catalog, err := database.Open(ctx, catalogPath)
	if err != nil {
		// A damaged public cache can be isolated without touching the personal database.
		if moveErr := os.Rename(catalogPath, catalogPath+".damaged-"+time.Now().UTC().Format("20060102T150405.000000000")); moveErr == nil {
			for _, suffix := range []string{"-wal", "-shm"} {
				_ = os.Remove(catalogPath + suffix)
			}
			catalog, err = database.Open(ctx, catalogPath)
		}
	}
	if err != nil {
		personal.Close()
		return nil, err
	}
	cache, err := content.NewCache(ctx, catalog)
	if err == nil {
		err = cache.SeedPreview(ctx, offlinePreview)
	}
	if err != nil {
		catalog.Close()
		personal.Close()
		return nil, err
	}
	d := &Desktop{root: root, servers: serverSettings{Current: remote.String(), Next: remote.String(), Default: remote.String()},
		cache: cache, store: store, catalog: catalog, cloud: remote, profile: "offline",
		client: &http.Client{Timeout: 22 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		runner: acceptance.Config{RunnerDir: runnerDir, NodePath: os.Getenv("ALLSTACK_NODE")},
		key:    fmt.Sprintf("%x", sha256.Sum256([]byte(directory+"\n"+remote.String())))}
	if token, err := keyring.Get("cn.allstack.apprentice", d.key); err == nil {
		session, err := store.Read(ctx, "device", "session")
		if err == nil {
			var state struct {
				Profile   string
				Guest     bool
				TokenHash string
			}
			// Old installations have no fingerprint. A partial save of a newer
			// session must never pair another learner's keyring token and profile.
			if json.Unmarshal(session, &state) == nil && state.Profile != "" &&
				(state.TokenHash == "" || state.TokenHash == sessionFingerprint(token)) {
				d.token, d.profile, d.guest = token, state.Profile, state.Guest
			}
		}
	}
	return d, nil
}

func loopback(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }

func (d *Desktop) close() {
	d.stopAndWait()
	_ = d.catalog.Close()
	_ = d.store.DB.Close()
}

type operation struct {
	TaskVersion int64            `json:"taskVersion"`
	Completed   bool             `json:"completed"`
	Action      string           `json:"action"`
	TaskID      string           `json:"taskId"`
	Key         string           `json:"key"`
	Value       json.RawMessage  `json:"value"`
	Method      string           `json:"method"`
	Path        string           `json:"path"`
	Input       acceptance.Input `json:"input"`
}

var safeKey = regexp.MustCompile(`^[a-zA-Z0-9_:/.-]{1,180}$`)

func (d *Desktop) Request(ctx context.Context, op operation) (any, error) {
	switch op.Action {
	case "feedbackStatus", "discardCrash", "sendFeedback":
		return d.feedbackAction(ctx, op)
	case "updateStatus", "checkUpdate", "installUpdate", "cancelUpdate":
		return d.updateAction(ctx, op.Action)
	case "offlineMe":
		return d.offlineMe(ctx)
	case "offlineQuiz":
		return d.offlineQuiz(ctx, op.Method, op.Path, op.Value)
	case "setOffline":
		return d.setOffline(ctx, op.Value)
	case "serverSettings", "setServer":
		return d.configureServer(op.Path, op.Action == "setServer")
	case "draftBackups":
		return d.store.DraftBackups(ctx, d.currentProfile())
	case "restoreDraft":
		var id int64
		if json.Unmarshal(op.Value, &id) != nil || id <= 0 {
			return nil, errors.New("无效的草稿备份编号")
		}
		return d.store.RestoreDraft(ctx, d.currentProfile(), id)
	case "taskSummaries":
		return d.taskSummaries(ctx)
	case "catalog":
		batch, err := d.cache.List(ctx)
		if batch.ToVersion == 0 && d.release > 0 {
			batch.ToVersion = d.release
		}
		return batch, err
	case "sync", "resetCatalog":
		return d.sync(ctx, op.Action == "resetCatalog")
	case "read", "save":
		if !safeKey.MatchString(op.Key) {
			return nil, errors.New("无效的本地记录键")
		}
		profile := d.currentProfile()
		if op.Action == "read" {
			return d.store.Read(ctx, profile, op.Key)
		}
		if len(op.Value) > 128<<10 {
			return nil, errors.New("草稿过大")
		}
		return true, d.store.Save(ctx, profile, op.Key, op.Value)
	case "progress":
		if !safeKey.MatchString(op.TaskID) || op.TaskVersion < 1 {
			return nil, errors.New("无法保存学习进度")
		}
		return true, d.store.RememberProgress(ctx, d.currentProfile(), localstore.Progress{TaskID: op.TaskID, TaskVersion: op.TaskVersion, Completed: op.Completed})
	case "sendProgress":
		return true, d.sendProgress(ctx)
	case "checks":
		return d.store.Checks(ctx, d.currentProfile(), op.TaskID)
	case "run":
		return d.runCheck(ctx, op.TaskID, op.Input)
	case "cancel":
		d.stopCheck()
		return true, nil
	case "choose":
		if d.choose == nil {
			return nil, errors.New("浏览器开发模式请手动输入绝对路径")
		}
		return d.choose(op.Key)
	case "git":
		return inspectGit(ctx, op.Input.ProjectDir)
	case "external":
		parsed, err := url.Parse(op.Path)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			return nil, errors.New("外链必须是 HTTPS 地址")
		}
		if d.openURL == nil {
			return nil, errors.New("请从浏览器打开链接")
		}
		return true, d.openURL(parsed.String())
	case "cloud":
		return d.requestCloud(ctx, op)
	case "logout":
		d.sessionMu.Lock()
		defer d.sessionMu.Unlock()
		d.authMu.Lock()
		defer d.authMu.Unlock()
		d.token, d.profile, d.guest = "", "offline", false
		if err := keyring.Delete("cn.allstack.apprentice", d.key); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return nil, err
		}
		return true, d.store.Save(ctx, "device", "session", json.RawMessage("null"))
	default:
		return nil, errors.New("未知桌面操作")
	}
}

func (d *Desktop) sendProgress(ctx context.Context) error {
	d.progressMu.Lock()
	defer d.progressMu.Unlock()
	if d.offlineMode.Load() {
		return errOfflineMode
	}
	d.authMu.Lock()
	profile, token := d.profile, d.token
	d.authMu.Unlock()
	if token == "" {
		return errors.New("尚未联网，学习进度将在登录或同步后发送")
	}
	if err := d.sendLocalRecords(ctx, profile, token); err != nil {
		return err
	}
	items, err := d.store.PendingProgress(ctx, profile)
	if err != nil {
		return err
	}
	for _, item := range items {
		raw, err := json.Marshal(map[string]any{"taskVersion": item.TaskVersion, "completed": item.Completed})
		if err != nil {
			return err
		}
		if _, err := d.remote(ctx, "POST", "/api/progress/"+url.PathEscape(item.TaskID), raw, token); err != nil {
			var remote remoteError
			if errors.As(err, &remote) && (remote.Code == "INVALID_INPUT" || remote.Code == "NOT_FOUND" || remote.Code == "CONFLICT") {
				if err := d.store.ArchiveProgress(ctx, profile, item); err != nil {
					return err
				}
				continue
			}
			return err
		}
		if err := d.store.SentProgress(ctx, profile, item); err != nil {
			return err
		}
	}
	return d.syncQuiz(ctx)
}

func (d *Desktop) currentProfile() string {
	d.authMu.Lock()
	defer d.authMu.Unlock()
	return d.profile
}

func (d *Desktop) sync(ctx context.Context, reset bool) (any, error) {
	d.syncMu.Lock()
	defer d.syncMu.Unlock()
	version, err := d.cache.Version(ctx)
	if err != nil || version < 0 {
		reset = true
	}
	if reset {
		version = 0
	}
	response, err := d.remote(ctx, "GET", fmt.Sprintf("/api/content/sync?sinceVersion=%d", version), nil, "")
	if err != nil {
		return nil, err
	}
	var batch content.Batch
	if err := json.Unmarshal(response, &batch); err != nil {
		return nil, err
	}
	if reset {
		err = d.cache.Replace(ctx, batch)
	} else {
		err = d.cache.Apply(ctx, batch)
	}
	if err != nil {
		return nil, err
	}
	return d.cache.List(ctx)
}

func (d *Desktop) runCheck(ctx context.Context, taskID string, input acceptance.Input) (any, error) {
	batch, err := d.cache.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, group := range []string{"tasks", "projects"} {
		for _, record := range batch.Upserts[group] {
			if record.ID != taskID {
				continue
			}
			if len(checkIDs(record.Rule)) == 0 {
				return nil, errors.New("本关采用人工验收")
			}
			d.checkMu.Lock()
			if d.cancel != nil {
				d.checkMu.Unlock()
				return nil, errors.New("已有验收运行中")
			}
			checkCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			d.cancel = cancel
			d.checkDone = make(chan struct{})
			d.checkMu.Unlock()
			defer func() {
				cancel()
				d.checkMu.Lock()
				close(d.checkDone)
				d.cancel, d.checkDone = nil, nil
				d.checkMu.Unlock()
			}()
			profile := d.currentProfile()
			results, digest := runBoundCheck(checkCtx, record, input, d.runner)
			raw, err := json.Marshal(results)
			if err != nil {
				return nil, err
			}
			saveCtx, saveCancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer saveCancel()
			if err := d.store.RecordCheck(saveCtx, profile, record.ID, record.TaskVersion, record.RuleVersion, raw, digest); err != nil {
				return nil, err
			}
			if record.Evaluation == "local" {
				if err := d.rememberPass(saveCtx, profile, record, raw, digest); err != nil {
					return nil, err
				}
			}
			return results, nil
		}
	}
	return nil, errors.New("当前课程中找不到这项任务")
}

func (d *Desktop) stopCheck() {
	d.cancelCheck()
}

func (d *Desktop) cancelCheck() <-chan struct{} {
	d.checkMu.Lock()
	defer d.checkMu.Unlock()
	if d.cancel != nil {
		d.cancel()
	}
	return d.checkDone
}

func (d *Desktop) stopAndWait() {
	d.updater.shutdown()
	done := d.cancelCheck()
	if done == nil {
		return
	}
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
}

type remoteError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e remoteError) Error() string { return e.Message }

func (d *Desktop) remote(ctx context.Context, method, path string, body json.RawMessage, token string) (json.RawMessage, error) {
	if d.offlineMode.Load() {
		return nil, errOfflineMode
	}
	relative, err := url.ParseRequestURI(path)
	if err != nil || !strings.HasPrefix(relative.Path, "/api/") || strings.Contains(relative.Path, "..") {
		return nil, errors.New("无效的云端接口路径")
	}
	endpoint := *d.cloud
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + relative.Path
	endpoint.RawQuery = relative.RawQuery
	request, err := http.NewRequestWithContext(ctx, method, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if len(body) > 0 {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := d.client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errDisconnected
	}
	defer response.Body.Close()
	const limit = 24 << 20
	payload, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || len(payload) > limit {
		return nil, errors.New("读取云端响应失败")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		apiError := remoteError{Message: fmt.Sprintf("云端返回 HTTP %d", response.StatusCode)}
		_ = json.Unmarshal(payload, &apiError)
		return nil, apiError
	}
	if len(payload) == 0 {
		return json.RawMessage("null"), nil
	}
	if !json.Valid(payload) {
		return nil, errors.New("云端响应格式有误")
	}
	return json.RawMessage(payload), nil
}

func sessionFingerprint(token string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(token)))
}

type authResponse struct {
	Token string `json:"token"`
	User  struct {
		ID   string `json:"id"`
		Role string `json:"role"`
	} `json:"user"`
}

func (d *Desktop) setSession(ctx context.Context, raw json.RawMessage, adopt bool) error {
	var state authResponse
	if err := json.Unmarshal(raw, &state); err != nil {
		return err
	}
	if state.Token == "" || state.User.ID == "" || state.User.ID == "offline" || state.User.ID == "device" {
		return errors.New("云端返回的会话不完整")
	}
	if adopt {
		if err := d.store.Adopt(ctx, d.profile, state.User.ID); err != nil {
			return err
		}
	}
	d.token, d.profile, d.guest = state.Token, state.User.ID, state.User.Role == "guest"
	saved, _ := json.Marshal(map[string]any{"profile": d.profile, "guest": d.guest, "tokenHash": sessionFingerprint(d.token)})
	if err := d.store.Save(ctx, "device", "session", saved); err != nil {
		return err
	}
	if err := keyring.Set("cn.allstack.apprentice", d.key, state.Token); err != nil {
		return errors.New("系统凭据库不可用，会话仅在本次运行有效")
	}
	return nil
}

func (d *Desktop) cloudCall(ctx context.Context, method, path string, value json.RawMessage) (any, error) {
	if method != "GET" && method != "POST" && method != "PUT" && method != "PATCH" && method != "DELETE" {
		return nil, errors.New("无效请求方法")
	}
	authChange := method == "POST" && (path == "/api/auth/login" || path == "/api/auth/register" || path == "/api/auth/guest")
	if authChange {
		d.sessionMu.Lock()
		defer d.sessionMu.Unlock()
		d.authMu.Lock()
		defer d.authMu.Unlock()
		original := value
		claimGuest := d.guest && path != "/api/auth/guest"
		if claimGuest {
			var input map[string]any
			if err := json.Unmarshal(value, &input); err != nil || input == nil {
				return nil, errors.New("账号信息不完整")
			}
			input["guestToken"] = d.token
			value, _ = json.Marshal(input)
		}
		raw, err := d.remote(ctx, method, path, value, "")
		var remote remoteError
		expiredGuest := claimGuest && errors.As(err, &remote) && remote.Code == "GUEST_SESSION_EXPIRED"
		if expiredGuest {
			// Retry only a definitive expiry response. A timeout, invalid password
			// or ownership conflict must not silently create another account.
			raw, err = d.remote(ctx, method, path, original, "")
		}
		if err != nil {
			return nil, err
		}
		// Session credentials stay in Go. The WebView receives only the account.
		if err := d.setSession(ctx, raw, d.guest || d.profile == "offline"); err != nil {
			return nil, err
		}
		var response struct {
			User json.RawMessage `json:"user"`
		}
		if err := json.Unmarshal(raw, &response); err != nil {
			return nil, err
		}
		if expiredGuest {
			var user map[string]any
			if err := json.Unmarshal(response.User, &user); err != nil {
				return nil, err
			}
			user["expiredGuest"] = true
			return user, nil
		}
		return response.User, nil
	}
	token, profile, err := d.cloudSession(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := d.remote(ctx, method, path, value, token)
	if err != nil {
		return nil, err
	}
	if err := d.rememberCloud(ctx, profile, method, path, value, raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func (d *Desktop) cloudSession(ctx context.Context) (string, string, error) {
	d.sessionMu.Lock()
	defer d.sessionMu.Unlock()
	// Keep the offline profile available while the first automatic connection
	// is pending. The local records are adopted only after a successful reply.
	if d.token == "" {
		raw, err := d.remote(ctx, "POST", "/api/auth/guest", json.RawMessage("{}"), "")
		if err != nil {
			return "", "", err
		}
		d.authMu.Lock()
		defer d.authMu.Unlock()
		if d.offlineMode.Load() {
			return "", "", errOfflineMode
		}
		if err := d.setSession(ctx, raw, true); err != nil {
			return "", "", err
		}
	}
	return d.token, d.profile, nil
}

type gitState struct {
	Repository string `json:"repository"`
	SHA        string `json:"sha"`
	Dirty      bool   `json:"dirty"`
	Unpushed   bool   `json:"unpushed"`
	Tracking   bool   `json:"tracking"`
	Directory  string `json:"directory"`
}

func inspectGit(ctx context.Context, directory string) (gitState, error) {
	if !filepath.IsAbs(directory) {
		return gitState{}, errors.New("请选择 Git 工程的绝对路径")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return gitState{}, errors.New("未安装 Git。可以填写公开提交链接，或先安装 Git。")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, git, append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-C", directory}, args...)...)
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	// Git resolves aliases such as /var and /private/var on macOS.
	// Ask it for the relative path instead of mixing canonical and UI paths.
	prefix, err := run("rev-parse", "--show-prefix")
	if err != nil {
		return gitState{}, errors.New("所选目录不在 Git 仓库中")
	}
	sha, err := run("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return gitState{}, errors.New("仓库尚未创建提交")
	}
	origin, _ := run("remote", "get-url", "origin")
	if rest, ok := strings.CutPrefix(origin, "git@github.com:"); ok {
		origin = "https://github.com/" + rest
	}
	if rest, ok := strings.CutPrefix(origin, "ssh://git@github.com/"); ok {
		origin = "https://github.com/" + rest
	}
	parsed, _ := url.Parse(origin)
	if parsed != nil && parsed.Scheme == "https" && strings.EqualFold(parsed.Host, "github.com") {
		origin = "https://github.com" + strings.TrimSuffix(parsed.Path, ".git")
	} else {
		origin = ""
	}
	status, err := run("status", "--porcelain=v1", "--", ".")
	if err != nil {
		return gitState{}, errors.New("无法读取 Git 工作区状态")
	}
	ahead, trackingErr := run("rev-list", "--count", "@{upstream}..HEAD")
	relative := strings.TrimSuffix(prefix, "/")
	return gitState{Repository: origin, SHA: sha, Dirty: status != "", Unpushed: trackingErr == nil && ahead != "0", Tracking: trackingErr == nil, Directory: filepath.ToSlash(relative)}, nil
}
