package replay

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"allstack/internal/content"
	"allstack/internal/replayapi"
)

const (
	WebImage  = "allstack-replay-web:2"
	JavaImage = "allstack-replay-java:2"
)

// Docker accepts only course-owned image names and fixed entrypoints. Student
// bytes travel on stdin, never via a command line, host path or Docker build.
type Docker struct{ Binary string }

func Local() Docker {
	bin, err := exec.LookPath("docker")
	if err != nil {
		bin = "/usr/local/bin/docker"
	}
	if os.Getenv("ALLSTACK_REPLAY_DISABLED") == "1" {
		bin = ""
	}
	return Docker{Binary: bin}
}
func randomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

type limited struct {
	buf bytes.Buffer
	max int
}

func (l *limited) Write(p []byte) (int, error) {
	if len(p) > l.max-l.buf.Len() {
		return 0, errors.New("replay output limit exceeded")
	}
	return l.buf.Write(p)
}

type process struct {
	name string
	cmd  *exec.Cmd
	stop context.CancelFunc
	done chan struct{}
	err  error
}

func (d Docker) cleanup(p *process) {
	p.stop()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	// --rm covers normal exits. Explicit removal is also needed if a deadline
	// killed the client while the sandbox was still executing.
	_ = exec.CommandContext(ctx, d.Binary, "rm", "-f", "-v", p.name).Run()
	select {
	case <-p.done:
	case <-ctx.Done():
	}
}
func flags(name, net string) []string {
	return []string{"run", "--pull=never", "--rm", "--init", "--interactive", "--name", name, "--label", "cn.allstack.purpose=assignment-replay",
		"--user", "10001:10001", "--network", net, "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges:true",
		"--cpus=1.5", "--memory=1024m", "--memory-swap=1024m", "--pids-limit=192", "--shm-size=128m",
		"--ulimit", "core=0:0", "--ulimit", "nofile=1024:1024", "--log-driver=none",
		"--tmpfs", "/tmp:rw,nosuid,nodev,size=192m,mode=1777",
		"--tmpfs", "/work:rw,nosuid,nodev,size=128m,uid=10001,gid=10001,mode=0700"}
}
func (d Docker) start(ctx context.Context, network, image, mode string, job Job, out io.Writer) (*process, error) {
	if d.Binary == "" {
		return nil, errors.New("disabled")
	}
	input, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}
	name := "camp-check-" + randomID()
	args := append(flags(name, network), "--entrypoint", "/opt/replay", image, mode)
	child, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(child, d.Binary, args...)
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stdout = out
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	p := &process{name: name, cmd: cmd, stop: cancel, done: make(chan struct{})}
	go func() { p.err = cmd.Wait(); close(p.done) }()
	return p, nil
}
func (d Docker) run(ctx context.Context, network, image, mode string, job Job, limit int) ([]byte, error) {
	out := &limited{max: limit}
	p, err := d.start(ctx, network, image, mode, job, out)
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		d.cleanup(p)
		return nil, ctx.Err()
	case <-p.done:
		p.stop()
		if p.err != nil {
			d.cleanup(p)
		}
		return out.buf.Bytes(), p.err
	}
}
func exited(err error, n int) bool {
	var failed *exec.ExitError
	return errors.As(err, &failed) && failed.ExitCode() == n
}

func (d Docker) ready(ctx context.Context, p *process) bool {
	deadline, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	for {
		select {
		case <-deadline.Done():
			return false
		case <-p.done:
			return false
		case <-time.After(140 * time.Millisecond):
			data, err := exec.CommandContext(deadline, d.Binary, "inspect", "--type=container", "--format={{.State.Running}}", p.name).Output()
			if err == nil && strings.TrimSpace(string(data)) == "true" {
				return true
			}
		}
	}
}

func (d Docker) Run(ctx context.Context, task content.Record, files map[string][]byte) Outcome {
	job, err := Plan(task)
	if err != nil {
		return Reject(err.Error())
	}
	// MySQL exercises are checked against the learner's own database.
	if job.Driver == "mysql" {
		return Infrastructure()
	}
	if len(files) == 0 {
		return Reject("提交目录没有可运行的文件。")
	}
	ctx, cancel := context.WithTimeout(ctx, 155*time.Second)
	defer cancel()
	job.Files = files
	if job.Kind == "java" {
		return d.runJava(ctx, job)
	}
	network := "none"
	if job.Kind == "browser" && task.ID == "vue-catalog" {
		// An untrusted build can only provide static assets. The rules and the
		// browser that determines the result live in a separate checker container.
		buildCtx, stop := context.WithTimeout(ctx, 35*time.Second)
		raw, err := d.run(buildCtx, "none", WebImage, "vue", Job{Files: files}, 24<<20)
		stop()
		if exited(err, 22) {
			return Reject("Vue 源码构建失败。请检查 index.html、package.json 和入口引用的 Vue 组件。")
		}
		var assets map[string][]byte
		if err != nil || json.Unmarshal(raw, &assets) != nil || len(assets["index.html"]) == 0 {
			return Infrastructure()
		}
		job.Files = assets
	}
	var service *process
	checkCtx, stopChecking := context.WithCancel(ctx)
	defer stopChecking()
	if job.Kind == "http" {
		// Custom lessons using the Nginx checks need the same runtime as
		// the built-in assignment. Only the two offline jobs see this ID.
		if job.Driver == "nginx" {
			job.ID = "nginx-proxy"
		}
		image := WebImage
		input := Job{Files: files, ID: job.ID}
		if job.ID != "nginx-proxy" && replayapi.HasJava(files) {
			image = JavaImage
		}
		p, err := d.start(ctx, "none", image, "serve", input, nil)
		if err != nil {
			return Infrastructure()
		}
		defer d.cleanup(p)
		if !d.ready(ctx, p) {
			select {
			case <-p.done:
				if p.err == nil || exited(p.err, 21) {
					return Reject("服务源码无法启动，请核对项目入口和离线依赖。")
				}
			default:
			}
			return Infrastructure()
		}
		service = p
		// If the service fails after docker inspect, interrupt the dependent
		// checker too. Do not make a Java compilation error wait for a TCP timeout.
		go func() {
			select {
			case <-p.done:
				stopChecking()
			case <-checkCtx.Done():
			}
		}()
		network = "container:" + p.name
		job.Files = nil
		if job.ID == "nginx-proxy" {
			// Keep an independent copy of the submitted site in the checker.
			// Never execute scripts from it or give the service access to it.
			job.Files = make(map[string][]byte)
			for name, data := range files {
				if strings.HasPrefix(name, "dist/") {
					job.Files[name] = data
				}
			}
		}
	}
	raw, err := d.run(checkCtx, network, WebImage, "check", job, 48<<10)
	if ctx.Err() != nil {
		return Infrastructure()
	}
	if service != nil {
		select {
		case <-service.done:
			if service.err == nil || exited(service.err, 21) {
				return Reject("服务在复验完成前退出，请检查服务入口、编译和离线依赖。")
			}
			return Infrastructure()
		default:
		}
	}
	if err != nil {
		return Infrastructure()
	}
	var report Outcome
	if json.Unmarshal(raw, &report) != nil {
		return Infrastructure()
	}
	return Confirm(job, report)
}
