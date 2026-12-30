package acceptance

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxRunnerOutput = 24 << 10

func checkBrowser(ctx context.Context, current rule, input Input, config Config) Result {
	if len(current.Steps) == 0 || len(current.Steps) > 40 {
		return result(current.ID, RunnerError, "网页验收步骤缺失或过多")
	}
	entry, node, message := runnerPaths(config)
	if message != "" {
		return result(current.ID, EnvironmentNotReady, message)
	}
	target, cleanup, message := browserTarget(current, input, config)
	if message != "" {
		return result(current.ID, EnvironmentNotReady, message)
	}
	defer cleanup()
	request, err := json.Marshal(struct {
		ID     string        `json:"caseId"`
		Target string        `json:"target"`
		Steps  []browserStep `json:"steps"`
	}{current.ID, target, current.Steps})
	if err != nil {
		return result(current.ID, RunnerError, "无法构造网页验收参数")
	}
	command := exec.Command(node, entry)
	command.Dir = filepath.Dir(entry)
	command.Env = runnerEnv(config.RunnerDir)
	if config.ReplayChromium != "" {
		command.Env = append(command.Env, "ALLSTACK_REPLAY_CHROMIUM="+config.ReplayChromium)
	}
	command.WaitDelay = time.Second
	configureProcess(command)
	stdin, err := command.StdinPipe()
	if err != nil {
		return result(current.ID, RunnerError, "无法创建执行器输入")
	}
	var stdout limitedBuffer
	stderr := &runnerStderr{}
	command.Stdout = &stdout
	command.Stderr = stderr
	if err := command.Start(); err != nil {
		return result(current.ID, EnvironmentNotReady, "无法启动 Node.js 执行器")
	}
	defer stdin.Close()
	finished := make(chan error, 1)
	go func() { finished <- command.Wait() }()
	written := make(chan error, 1)
	go func() {
		_, err := stdin.Write(append(request, '\n'))
		written <- err
	}()
	var finishedErr error
	select {
	case <-ctx.Done():
		stopRunner(command, stdin.Close, stderr, finished)
		return result(current.ID, Cancelled, "本次网页验收已取消")
	case finishedErr = <-finished:
	case err := <-written:
		if err != nil {
			stopRunner(command, stdin.Close, stderr, finished)
			return result(current.ID, RunnerError, "无法发送网页验收参数")
		}
		select {
		case <-ctx.Done():
			_, _ = stdin.Write([]byte("cancel\n"))
			stopRunner(command, stdin.Close, stderr, finished)
			return result(current.ID, Cancelled, "本次网页验收已取消")
		case finishedErr = <-finished:
		}
	}
	if finishedErr != nil || stdout.excess {
		return result(current.ID, RunnerError, "执行器未返回有效结果，请检查安装组件")
	}
	var outcome Result
	if json.Unmarshal(stdout.buffer.Bytes(), &outcome) != nil || outcome.CaseID != current.ID {
		return result(current.ID, RunnerError, "网页执行器结果格式错误")
	}
	switch outcome.Status {
	case Passed, AssertionFailed, EnvironmentNotReady, Timeout, RunnerError, Cancelled:
		return outcome
	default:
		return result(current.ID, RunnerError, "网页执行器状态无效")
	}
}

func runnerPaths(config Config) (string, string, string) {
	if config.RunnerDir == "" {
		return "", "", "尚未配置网页验收组件"
	}
	packageDir, err := filepath.Abs(config.RunnerDir)
	if err != nil {
		return "", "", "网页执行器目录无效"
	}
	entry := filepath.Join(packageDir, "dist", "runner.js")
	if info, err := os.Stat(entry); err != nil || !info.Mode().IsRegular() {
		return "", "", "网页验收组件未构建，请准备 Playwright 执行器"
	}
	node := config.NodePath
	if node == "" {
		name := "node"
		if runtime.GOOS == "windows" {
			name = "node.exe"
		}
		bundled := filepath.Join(packageDir, name)
		if info, err := os.Stat(bundled); err == nil && info.Mode().IsRegular() {
			node = bundled
		} else {
			node = name
		}
	}
	nodePath, err := exec.LookPath(node)
	if err != nil {
		return "", "", "未找到 Node.js 运行组件"
	}
	nodePath, err = filepath.Abs(nodePath)
	if err != nil {
		return "", "", "Node.js 运行组件路径无效"
	}
	return entry, nodePath, ""
}

func runnerEnv(packageDir string) []string {
	names := []string{"PATH", "HOME", "USERPROFILE", "SystemRoot", "WINDIR", "LOCALAPPDATA", "APPDATA", "TEMP",
		"TMP", "TMPDIR", "LANG", "LC_ALL", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR"}
	env := make([]string, 0, len(names))
	for _, name := range names {
		if value, exists := os.LookupEnv(name); exists {
			env = append(env, name+"="+value)
		}
	}
	if path, ok := os.LookupEnv("PLAYWRIGHT_BROWSERS_PATH"); ok {
		env = append(env, "PLAYWRIGHT_BROWSERS_PATH="+path)
	} else if bundled := filepath.Join(packageDir, "node_modules", "playwright-core", ".local-browsers"); directoryExists(bundled) {
		env = append(env, "PLAYWRIGHT_BROWSERS_PATH=0")
		// Playwright probes the physical CPU even under Rosetta. Select the
		// bundled Intel browser when running the Intel app on Apple silicon.
		if runtime.GOOS == "darwin" && runtime.GOARCH == "amd64" {
			env = append(env, "PLAYWRIGHT_HOST_PLATFORM_OVERRIDE=mac14")
		}
	}
	return env
}

func directoryExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func stopRunner(command *exec.Cmd, closeInput func() error, stderr *runnerStderr, finished <-chan error) {
	_ = closeInput()
	timer := time.NewTimer(8 * time.Second) // Browser launch itself can take up to 6 seconds.
	defer timer.Stop()
	select {
	case <-finished:
		return
	case <-timer.C:
		stderr.mu.Lock()
		browserPID := stderr.browserPID
		stderr.mu.Unlock()
		killProcessTree(command.Process, browserPID)
		<-finished
	}
}

type limitedBuffer struct {
	buffer bytes.Buffer
	excess bool
}

func (buffer *limitedBuffer) Write(data []byte) (int, error) {
	left := maxRunnerOutput - buffer.buffer.Len()
	if len(data) > left {
		buffer.excess = true
	}
	buffer.buffer.Write(data[:min(left, len(data))])
	return len(data), nil
}

type runnerStderr struct {
	mu         sync.Mutex
	pending    string
	browserPID int
}

func (stderr *runnerStderr) Write(data []byte) (int, error) {
	stderr.mu.Lock()
	defer stderr.mu.Unlock()
	if stderr.browserPID > 0 {
		return len(data), nil
	}
	if len(stderr.pending)+len(data) > 512 {
		stderr.pending = ""
		return len(data), nil
	}
	stderr.pending += string(data)
	for {
		line, tail, complete := strings.Cut(stderr.pending, "\n")
		if !complete {
			break
		}
		stderr.pending = tail
		if number, ok := strings.CutPrefix(line, "chromium:"); ok {
			stderr.browserPID, _ = strconv.Atoi(number)
		}
	}
	return len(data), nil
}

func browserTarget(current rule, input Input, config Config) (string, func(), string) {
	noCleanup := func() {}
	// The static card and form exercises are replayed from the submitted
	// directory's index.html. Do not let a dev server or another HTML file
	// provide passing local evidence for a different entry point.
	indexOnly := false
	for _, step := range current.Steps {
		if step.Action == "responsiveCards" || step.Action == "submitProbe" {
			indexOnly = true
			break
		}
	}
	const selectIndex = "请选择作品目录第一层的 index.html 文件，学习器会从这个文件打开网页"
	if strings.Contains(input.Target, "://") {
		if indexOnly {
			return "", noCleanup, selectIndex
		}
		target, err := targetURL(input.Target, current.Remote && input.AllowRemote)
		if err != nil {
			return "", noCleanup, err.Error()
		}
		return target.String(), noCleanup, ""
	}
	file := input.Target
	project := input.ProjectDir
	if file == "" {
		file = "index.html"
	}
	if project == "" {
		if !filepath.IsAbs(file) {
			return "", noCleanup, "请选择本地网页文件或填写项目地址"
		}
		project, file = filepath.Dir(file), filepath.Base(file)
	} else if filepath.IsAbs(file) {
		file, _ = filepath.Rel(project, file)
	}
	file = filepath.ToSlash(file)
	if indexOnly {
		if file != "index.html" {
			return "", noCleanup, selectIndex
		}
		if config.ProjectFiles != nil {
			if _, ok := config.ProjectFiles.File(file); !ok {
				return "", noCleanup, selectIndex
			}
		}
	}
	extension := strings.ToLower(filepath.Ext(file))
	if !validProjectPath(file) || (extension != ".html" && extension != ".htm") {
		return "", noCleanup, "请选择项目目录内的 HTML 文件"
	}
	root, err := os.OpenRoot(project)
	if err != nil {
		return "", noCleanup, "无法打开所选网页目录"
	}
	info, err := root.Stat(filepath.FromSlash(file))
	if err != nil || !info.Mode().IsRegular() {
		root.Close()
		return "", noCleanup, "无法打开所选网页文件"
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		root.Close()
		return "", noCleanup, "无法启动临时网页预览"
	}
	server := &http.Server{
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		ErrorLog:          log.New(io.Discard, "", 0),
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if config.ReplayBooks && request.URL.Path == "/api/books" {
				serveReplayBooks(writer, request)
				return
			}
			serveProjectFile(writer, request, root, file)
		}),
	}
	go func() { _ = server.Serve(listener) }()
	return "http://" + listener.Addr().String() + "/", func() {
		server.Close()
		root.Close()
	}, ""
}

func serveReplayBooks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if strings.Contains("数据库入门", r.URL.Query().Get("keyword")) {
		_, _ = io.WriteString(w, `{"items":[{"id":1,"title":"数据库入门"}]}`)
	} else {
		_, _ = io.WriteString(w, `{"items":[]}`)
	}
}

func serveProjectFile(writer http.ResponseWriter, request *http.Request, root *os.Root, index string) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		writer.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	path := strings.TrimPrefix(request.URL.Path, "/")
	if path == "" {
		path = index
	} else if folder := filepath.ToSlash(filepath.Dir(index)); folder != "." {
		path = folder + "/" + path
	}
	for _, segment := range strings.Split(path, "/") {
		if strings.HasPrefix(segment, ".") {
			http.NotFound(writer, request)
			return
		}
	}
	if !validProjectPath(path) {
		http.NotFound(writer, request)
		return
	}
	info, err := root.Stat(filepath.FromSlash(path))
	if err != nil || !info.Mode().IsRegular() || info.Size() > 20<<20 {
		http.NotFound(writer, request)
		return
	}
	file, err := openProjectFile(root, filepath.FromSlash(path))
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 20<<20 {
		http.NotFound(writer, request)
		return
	}
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(writer, request, info.Name(), info.ModTime(), file)
}
