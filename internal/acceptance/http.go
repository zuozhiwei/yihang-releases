package acceptance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const maxHTTPBytes = 1 << 20

var templateVariable = regexp.MustCompile(`\$\{([a-zA-Z][a-zA-Z0-9_]*)\}`)

type httpState struct {
	nginxProbe string
	transport  *http.Transport
	client     *http.Client
	variables  map[string]string
	created    map[string]bool
	probed     map[string]bool
}

func newHTTPState(runID string) *httpState {
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	transport := &http.Transport{
		DialContext:         dialer.DialContext,
		TLSHandshakeTimeout: 4 * time.Second,
		MaxIdleConns:        4,
		IdleConnTimeout:     15 * time.Second,
	}
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Transport: transport, Jar: jar, CheckRedirect: func(request *http.Request, previous []*http.Request) error {
		if len(previous) >= 5 || !sameOrigin(request.URL, previous[0].URL) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	return &httpState{
		transport: transport, client: client, variables: map[string]string{"runId": runID},
		created: make(map[string]bool), probed: make(map[string]bool),
	}
}

func (state *httpState) close() {
	state.transport.CloseIdleConnections()
}

func sameOrigin(first, second *url.URL) bool {
	return first.Scheme == second.Scheme && strings.EqualFold(first.Host, second.Host)
}

func targetURL(raw string, remote bool) (*url.URL, error) {
	target, err := url.Parse(raw)
	if err != nil || target == nil || (target.Scheme != "http" && target.Scheme != "https") ||
		target.Hostname() == "" || target.User != nil || target.Fragment != "" {
		return nil, errors.New("请输入有效的 HTTP 或 HTTPS 地址，地址中不能包含账号或片段")
	}
	host := target.Hostname()
	addr := net.ParseIP(host)
	if remote || strings.EqualFold(host, "localhost") || addr.IsLoopback() {
		return target, nil
	}
	return nil, errors.New("本关需要 localhost 或回环地址")
}

func (state *httpState) expand(value string, encode func(string) string) (string, error) {
	var missing string
	expanded := templateVariable.ReplaceAllStringFunc(value, func(token string) string {
		name := templateVariable.FindStringSubmatch(token)[1]
		replacement, ok := state.variables[name]
		if !ok {
			missing = name
			return token
		}
		return encode(replacement)
	})
	if missing != "" || strings.Contains(expanded, "${") {
		return "", errors.New("无法解析验收变量")
	}
	return expanded, nil
}

func unchanged(value string) string { return value }

func (state *httpState) check(ctx context.Context, current rule, input Input) Result {
	base, err := targetURL(input.Target, input.AllowRemote && current.Remote)
	if err != nil {
		return result(current.ID, EnvironmentNotReady, err.Error())
	}

	method := strings.ToUpper(current.Method)
	if method == "" {
		method = http.MethodGet
	}
	if current.Kind != "" {
		requiredPath := map[string]string{"nginxHome": "/", "nginxProxy": "/api/health"}[current.Kind]
		if requiredPath == "" || current.Path != requiredPath || method != http.MethodGet ||
			(current.Status != 0 && current.Status != http.StatusOK) || len(current.Body) > 0 ||
			current.Kind == "nginxHome" && (len(current.Assert) > 0 || len(current.Capture) > 0) {
			return result(current.ID, RunnerError, "Nginx 用例应直接用 GET 检查 / 的网页或 /api/health 的 JSON")
		}
	}
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return result(current.ID, RunnerError, "验收规则使用了不支持的 HTTP 方法")
	}
	if current.Cleanup {
		if method != http.MethodDelete || !templateVariable.MatchString(current.Path) {
			return result(current.ID, RunnerError, "清理规则必须通过 DELETE 路径引用本次创建的资源")
		}
		for _, variable := range templateVariable.FindAllStringSubmatch(current.Path, -1) {
			if !state.created[variable[1]] {
				return result(current.ID, Passed, "未创建对应测试资源，无需清理")
			}
		}
	}
	path, err := state.expand(current.Path, url.PathEscape)
	if err != nil {
		return result(current.ID, RunnerError, "请求路径引用了无法解析的变量")
	}
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\\?#") {
		return result(current.ID, RunnerError, "请求路径必须以单个 / 开始，查询参数请单独配置")
	}
	relative, err := url.Parse(path)
	if err != nil || relative.Host != "" {
		return result(current.ID, RunnerError, "验收规则的请求路径无效")
	}
	for _, part := range strings.Split(relative.Path, "/") {
		if part == "." || part == ".." {
			return result(current.ID, RunnerError, "请求路径不能包含点目录")
		}
	}
	target := base.ResolveReference(relative)
	query := target.Query()
	if len(current.Query) != 0 {
		value, err := decodeValue(current.Query)
		pairs, ok := value.(map[string]any)
		if err != nil || !ok {
			return result(current.ID, RunnerError, "HTTP 查询参数必须为对象")
		}
		for name, value := range pairs {
			var valueText string
			switch typed := value.(type) {
			case string:
				valueText, err = state.expand(typed, unchanged)
			case json.Number, bool:
				valueText = fmt.Sprint(typed)
			default:
				return result(current.ID, RunnerError, "HTTP 查询参数须为字符串、数字或布尔值")
			}
			if err != nil {
				return result(current.ID, RunnerError, "查询参数引用了无法解析的变量")
			}
			query.Set(name, valueText)
		}
	}
	target.RawQuery = query.Encode()
	req, err := state.request(ctx, current, method, target)
	if err != nil {
		return result(current.ID, RunnerError, err.Error())
	}
	host := base.Host
	if base.Port() == "" {
		port := "80"
		if base.Scheme == "https" {
			port = "443"
		}
		host = net.JoinHostPort(base.Hostname(), port)
	}
	if !state.probed[host] {
		dialer := &net.Dialer{Timeout: 2 * time.Second}
		conn, err := dialer.DialContext(ctx, "tcp", host)
		if err != nil {
			return result(current.ID, EnvironmentNotReady, "暂时无法验收，请先启动项目并确认地址")
		}
		conn.Close()
		state.probed[host] = true
	}

	client := state.client
	if current.Kind != "" {
		// The exercise requires both paths and the static files to work directly.
		client = &http.Client{Transport: state.transport, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}
	}
	resp, err := client.Do(req)
	if err != nil {
		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() {
			return result(current.ID, Timeout, "HTTP 请求已超时")
		}
		return result(current.ID, EnvironmentNotReady, "无法访问验收服务，请检查运行状态和协议")
	}
	defer resp.Body.Close()
	expected := current.Status
	if expected == 0 {
		expected = http.StatusOK
	}
	if resp.StatusCode != expected {
		return mismatch(current.ID, "接口状态码不符", expected, resp.StatusCode)
	}
	switch current.Kind {
	case "nginxHome":
		return nginxHome(ctx, current.ID, input.ProjectDir, client, resp)
	case "nginxProxy":
		if !singleHeader(resp, "X-Allstack-Upstream", "127.0.0.1:8091") {
			return result(current.ID, AssertionFailed, "未确认代理地址，请在 /api/ 的 location 里用 $upstream_addr 返回 X-Allstack-Upstream 响应头")
		}
		if state.nginxProbe != "" && !singleHeader(resp, "X-Allstack-Probe", state.nginxProbe) {
			return result(current.ID, AssertionFailed, "响应缺少本次复验的后端标记，请把 /api/health 请求原样转给后端")
		}
	}
	if current.Kind != "nginxProxy" && len(current.Assert) == 0 && len(current.Capture) == 0 {
		return result(current.ID, Passed, "HTTP 状态码检查通过")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxHTTPBytes+1))
	if err != nil || len(data) > maxHTTPBytes {
		return result(current.ID, AssertionFailed, "无法读取接口响应，或响应超出 1 MB")
	}
	value, err := decodeValue(data)
	if err != nil {
		return mismatch(current.ID, "接口响应不是有效的 JSON", "JSON", "格式错误")
	}
	if current.Kind == "nginxProxy" {
		if status, ok := inspect(value, "status"); !ok || status != "ok" {
			return result(current.ID, AssertionFailed, "请确认健康接口返回的 status 为 ok")
		}
	}
	if outcome := state.capture(current, method, resp.StatusCode, value); outcome.Status != Passed {
		return outcome
	}
	return assertJSON(current.ID, current.Assert, value, func(text string) (string, error) {
		return state.expand(text, unchanged)
	})
}

func (state *httpState) request(ctx context.Context, current rule, method string, target *url.URL) (*http.Request, error) {
	var body io.Reader
	if len(current.Body) != 0 {
		value, err := decodeValue(current.Body)
		if err != nil {
			return nil, errors.New("HTTP 请求体不是有效的 JSON")
		}
		value, err = expandJSON(value, func(text string) (string, error) {
			return state.expand(text, unchanged)
		})
		if err != nil {
			return nil, errors.New("请求体引用了无法解析的变量")
		}
		data, err := json.Marshal(value)
		if err != nil {
			return nil, errors.New("无法编码 HTTP 请求体")
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return nil, errors.New("无法构造 HTTP 请求")
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, template := range current.Headers {
		switch http.CanonicalHeaderKey(name) {
		case "Host", "Content-Length", "Proxy-Authorization", "Transfer-Encoding", "Connection", "Upgrade":
			return nil, errors.New("规则包含不支持的 HTTP 请求头")
		}
		value, err := state.expand(template, unchanged)
		if err != nil {
			return nil, errors.New("请求头引用了无法解析的变量")
		}
		request.Header.Set(name, value)
	}
	return request, nil
}

func (state *httpState) capture(current rule, method string, code int, value any) Result {
	var failure *Result
	for name, field := range current.Capture {
		if !templateVariable.MatchString("${"+name+"}") || name == "runId" || strings.ContainsAny(name, "${}") {
			return result(current.ID, RunnerError, "提取变量名无效")
		}
		if _, exists := state.variables[name]; exists {
			return result(current.ID, RunnerError, "不能覆盖已提取的验收变量")
		}
		actual, exists := inspect(value, field)
		switch typed := actual.(type) {
		case string:
			if len(typed) > 2000 || strings.ContainsAny(typed, "\r\n") {
				outcome := mismatch(current.ID, "动态值无效或过长", field, nil)
				failure = &outcome
				continue
			}
			state.variables[name] = typed
		case json.Number, bool:
			state.variables[name] = fmt.Sprint(typed)
		default:
			if !exists || actual == nil {
				outcome := mismatch(current.ID, "未找到需要提取的动态字段", field, nil)
				failure = &outcome
			} else {
				outcome := mismatch(current.ID, "动态字段必须为字符串、数字或布尔值", field, nil)
				failure = &outcome
			}
			continue
		}
		state.created[name] = method == http.MethodPost && code == http.StatusCreated && state.variables[name] != ""
	}
	if failure != nil {
		return *failure
	}
	return result(current.ID, Passed, "动态值检查通过")
}
