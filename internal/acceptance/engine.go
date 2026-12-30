// Package acceptance runs bounded, declarative checks against a learner-selected project.
package acceptance

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"time"

	"allstack/internal/javacheck"
	"allstack/internal/worktree"
	"allstack/internal/zipcheck"
)

type Status string

const (
	Passed              Status = "passed"
	AssertionFailed     Status = "assertion_failed"
	EnvironmentNotReady Status = "environment_not_ready"
	Timeout             Status = "timeout"
	RunnerError         Status = "runner_error"
	Cancelled           Status = "cancelled"
)

type Input struct {
	ProjectDir   string `json:"projectDir"`
	Target       string `json:"target"`
	DatabasePath string `json:"databasePath"`
	DatabaseDSN  string `json:"databaseDSN"`
	AllowRemote  bool   `json:"allowRemote"`
}

type Config struct {
	// Reuse the exact tree the desktop is binding to this check.
	ProjectFiles *worktree.Manifest `json:"-"`
	RunnerDir    string
	NodePath     string
	// Portable releases unpack the browser once per machine, outside the
	// individual case timeout and only when a browser case is reached.
	PrepareRunner func(context.Context) (string, error) `json:"-"`
	// Set by the isolated checker only. Desktop runs always use the bundled
	// Playwright browser with its own native sandbox.
	ReplayChromium string `json:"-"`
	// Only the isolated checker receives the expected upstream marker.
	ReplayNginxProbe string `json:"-"`
	// The checker supplies a same-origin books API for the Vue exercise.
	ReplayBooks bool `json:"-"`
}

type Result struct {
	CaseID     string `json:"caseId"`
	Status     Status `json:"status"`
	Message    string `json:"message"`
	Expected   any    `json:"expected"`
	Actual     any    `json:"actual"`
	DurationMS int64  `json:"durationMs"`
	Details    string `json:"details"`
}

type assertion struct {
	Path   string          `json:"path"`
	Equals json.RawMessage `json:"equals"`
	Count  *int            `json:"count"`
}

type rule struct {
	zipcheck.Fields
	ID        string            `json:"caseId"`
	Type      string            `json:"type"`
	Path      string            `json:"path"`
	Kind      string            `json:"kind"`
	Extension string            `json:"extension"`
	Contains  string            `json:"contains"`
	Match     string            `json:"match"`
	FirstLine string            `json:"firstLine"`
	HTML      []string          `json:"html"`
	NonEmpty  bool              `json:"nonEmpty"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	Query     json.RawMessage   `json:"query"`
	Body      json.RawMessage   `json:"body"`
	Status    int               `json:"statusCode"`
	Assert    []assertion       `json:"assert"`
	Capture   map[string]string `json:"capture"`
	Cleanup   bool              `json:"cleanup"`
	Driver    string            `json:"driver"`
	Steps     []browserStep     `json:"steps"`
	Remote    bool              `json:"allowRemote"`
	TimeoutMS int               `json:"timeoutMs"`
}

type ruleSet struct {
	Cases []rule `json:"cases"`
}

type browserStep struct {
	Action          string          `json:"action"`
	Path            string          `json:"path,omitempty"`
	Selector        string          `json:"selector,omitempty"`
	Value           string          `json:"value,omitempty"`
	LoadingSelector string          `json:"loadingSelector,omitempty"`
	LoadingText     string          `json:"loadingText,omitempty"`
	Assert          json.RawMessage `json:"assert,omitempty"`
	Field           string          `json:"field,omitempty"`
	ResultSelector  string          `json:"resultSelector,omitempty"`
}

// Validate snapshots the task rules before execution. Only built-in checkers may choose executable names and arguments.
func Validate(ctx context.Context, rawRules json.RawMessage, input Input, config Config) []Result {
	if len(bytes.TrimSpace(rawRules)) == 0 {
		return []Result{}
	}
	var rules ruleSet
	if len(rawRules) > 256<<10 || json.Unmarshal(rawRules, &rules) != nil || len(rules.Cases) > 40 {
		return []Result{result("rules", RunnerError, "验收规则无效或超出大小限制")}
	}
	if err := javacheck.ValidateRules(rawRules); err != nil {
		return []Result{result("rules", RunnerError, err.Error())}
	}
	if err := zipcheck.ValidateRules(rawRules); err != nil {
		return []Result{result("rules", RunnerError, err.Error())}
	}
	seen := make(map[string]bool)
	for _, current := range rules.Cases {
		if current.ID == "" || seen[current.ID] {
			return []Result{result("rules", RunnerError, "每个验收用例必须有唯一的 caseId")}
		}
		seen[current.ID] = true
	}

	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var runID [16]byte
	if _, err := rand.Read(runID[:]); err != nil {
		return []Result{result("rules", RunnerError, "无法生成本次验收编号")}
	}
	state := newHTTPState(hex.EncodeToString(runID[:]))
	state.nginxProbe = config.ReplayNginxProbe
	defer state.close()
	results := make([]Result, 0, len(rules.Cases))
	var prepareErr error
	for _, current := range rules.Cases {
		if current.Cleanup {
			continue
		}
		if current.Type == "browser" && ctx.Err() == nil {
			if config.PrepareRunner != nil {
				config.RunnerDir, prepareErr = config.PrepareRunner(ctx)
				config.PrepareRunner = nil
			}
			if prepareErr != nil && ctx.Err() == nil {
				results = append(results, result(current.ID, EnvironmentNotReady, prepareErr.Error()))
				continue
			}
		}
		results = append(results, runRule(ctx, current, input, config, state))
	}
	// Clean up only resources created by this run, even after a failed assertion or cancellation.
	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cleanupCancel()
	for _, current := range rules.Cases {
		if current.Cleanup {
			results = append(results, runRule(cleanupCtx, current, input, config, state))
		}
	}
	return results
}

func runRule(ctx context.Context, current rule, input Input, config Config, state *httpState) Result {
	start := time.Now()
	if current.TimeoutMS < 0 || current.TimeoutMS > 60_000 {
		return result(current.ID, RunnerError, "单个用例的超时必须在 0 至 60000 毫秒之间")
	}
	duration := 15 * time.Second
	if current.TimeoutMS > 0 {
		duration = time.Duration(current.TimeoutMS) * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(ctx, duration)
	defer cancel()
	outcome := result(current.ID, RunnerError, "未知验收类型")
	if current.Cleanup && current.Type != "http" {
		return result(current.ID, RunnerError, "仅 HTTP 用例支持清理操作")
	}
	if ctx.Err() == nil {
		switch current.Type {
		case "file":
			if current.Kind == "zip" {
				outcome = checkLocalZIP(ctx, current, input.ProjectDir, config.ProjectFiles)
			} else {
				outcome = checkFile(current, input.ProjectDir, config.ProjectFiles)
			}
		case "java":
			outcome = checkJava(ctx, current, input.ProjectDir, config.ProjectFiles)
		case "http":
			outcome = state.check(ctx, current, input)
		case "database":
			outcome = checkDatabase(ctx, current, input)
		case "browser":
			outcome = checkBrowser(ctx, current, input, config)
		}
	}
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		outcome = result(current.ID, Cancelled, "本次验收已取消")
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		outcome = result(current.ID, Timeout, "本次验收超过时间限制")
	}
	outcome.CaseID = current.ID
	outcome.DurationMS = time.Since(start).Milliseconds()
	return outcome
}

func result(id string, status Status, message string) Result {
	return Result{CaseID: id, Status: status, Message: message}
}

func mismatch(id, message string, expected, actual any) Result {
	return Result{CaseID: id, Status: AssertionFailed, Message: message, Expected: expected, Actual: actual}
}

func inspect(root any, path string) (any, bool) {
	if path == "" || path == "$" {
		return root, true
	}
	path = strings.TrimPrefix(path, "$.")
	for _, segment := range strings.Split(path, ".") {
		switch value := root.(type) {
		case map[string]any:
			var exists bool
			root, exists = value[segment]
			if !exists {
				return nil, false
			}
		case []any:
			i, err := strconv.Atoi(segment)
			if err != nil || i < 0 || i >= len(value) {
				return nil, false
			}
			root = value[i]
		default:
			return nil, false
		}
	}
	return root, true
}

func decodeValue(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, errors.New("JSON 必须恰好包含一个值")
	}
	return value, nil
}

func assertJSON(id string, assertions []assertion, value any, expand func(string) (string, error)) Result {
	for _, check := range assertions {
		actual, exists := inspect(value, check.Path)
		label := fmt.Sprintf("字段 %q", check.Path)
		switch {
		case check.Count != nil && check.Equals != nil, check.Count == nil && check.Equals == nil:
			return result(id, RunnerError, label+"须指定 equals 或 count")
		case check.Count != nil:
			if *check.Count < 0 {
				return result(id, RunnerError, label+"的 count 不能为负数")
			}
			items, ok := actual.([]any)
			if !ok {
				return mismatch(id, label+"应为集合", *check.Count, safeValue(actual))
			}
			if len(items) != *check.Count {
				return mismatch(id, label+"的集合数量不符", *check.Count, len(items))
			}
		default:
			expected, err := decodeValue(check.Equals)
			if err != nil {
				return result(id, RunnerError, label+"的预期值无效")
			}
			if expand != nil {
				expected, err = expandJSON(expected, expand)
				if err != nil {
					return result(id, RunnerError, label+"引用了无法解析的变量")
				}
			}
			if !exists || !reflect.DeepEqual(actual, expected) {
				return mismatch(id, label+"的值不符", safeValue(expected), safeValue(actual))
			}
		}
	}
	return result(id, Passed, "本地检查通过")
}

func safeValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return fmt.Sprintf("对象（%d 个字段）", len(typed))
	case []any:
		return fmt.Sprintf("集合（%d 个条目）", len(typed))
	case string:
		symbols := []rune(typed)
		if len(symbols) > 180 {
			return string(symbols[:180]) + "…"
		}
	}
	return value
}

func expandJSON(value any, expand func(string) (string, error)) (any, error) {
	switch typed := value.(type) {
	case string:
		return expand(typed)
	case []any:
		for index, child := range typed {
			next, err := expandJSON(child, expand)
			if err != nil {
				return nil, err
			}
			typed[index] = next
		}
	case map[string]any:
		for key, child := range typed {
			next, err := expandJSON(child, expand)
			if err != nil {
				return nil, err
			}
			typed[key] = next
		}
	}
	return value, nil
}
