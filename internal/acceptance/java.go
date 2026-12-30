package acceptance

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"allstack/internal/javacheck"
	"allstack/internal/worktree"
)

func checkJava(ctx context.Context, c rule, dir string, files *worktree.Manifest) Result {
	if dir == "" {
		return result(c.ID, EnvironmentNotReady, "请先选择自己编写的 Java 费用计算器所在的文件夹")
	}
	if files == nil {
		var err error
		files, err = worktree.Scan(ctx, dir)
		if err != nil {
			return result(c.ID, AssertionFailed, err.Error())
		}
	}
	blob, ok := files.File(javacheck.Source)
	if !ok || blob.Size <= 0 || blob.Size > javacheck.MaxBytes {
		return result(c.ID, AssertionFailed, javacheck.Grade(0, javacheck.Transcript{State: javacheck.Missing}))
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return result(c.ID, EnvironmentNotReady, "无法打开作品目录")
	}
	defer root.Close()
	f, err := openProjectFile(root, javacheck.Source)
	if err != nil {
		return result(c.ID, AssertionFailed, "无法打开 Main.java，请确认它是普通文件")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != blob.Size {
		return result(c.ID, AssertionFailed, "Main.java 已变化，请保存后重新验收")
	}
	src, err := io.ReadAll(io.LimitReader(f, blob.Size+1))
	if err != nil || worktree.BlobID(src) != blob.SHA {
		return result(c.ID, AssertionFailed, "Main.java 已变化，请保存后重新验收")
	}

	probe, err := javacheck.Probe()
	if err != nil {
		return result(c.ID, RunnerError, "无法生成本次测试数据，请重试")
	}
	record := RunJavaCost(ctx, src, probe)
	if msg := javacheck.Grade(probe, record); msg != "" {
		status := AssertionFailed
		switch record.State {
		case javacheck.Unavailable:
			status = EnvironmentNotReady
		case javacheck.Deadline:
			status = Timeout
		}
		return result(c.ID, status, msg)
	}
	return result(c.ID, Passed, "Main.java 已重新编译。免费天数、超期费用、大整数和错误输入提示都通过了检查。")
}

// RunJavaCost is used only by the desktop on an explicitly chosen directory
// and by the non-root, offline replay image. Never call this on the API host.
// Copy only the selected source bytes. No class files, build files, options or
// environment variables from the project may be used.
func RunJavaCost(ctx context.Context, src []byte, probe int) javacheck.Transcript {
	cases := javacheck.Arguments(probe)
	out := javacheck.Transcript{State: javacheck.Unavailable}
	if len(cases) == 0 {
		return out
	}
	if len(src) == 0 || len(src) > javacheck.MaxBytes || !utf8.Valid(src) {
		out.State = javacheck.Missing
		return out
	}
	tmp, err := os.MkdirTemp("", "camp-java-")
	if err != nil {
		return out
	}
	defer os.RemoveAll(tmp)
	cwd, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		return out
	}
	if os.WriteFile(filepath.Join(cwd, javacheck.Source), src, 0600) != nil ||
		os.Mkdir(filepath.Join(cwd, "classes"), 0700) != nil ||
		os.WriteFile(filepath.Join(cwd, "empty.policy"), []byte("grant {};\n"), 0600) != nil {
		return out
	}

	j := javaTools{cwd: cwd, home: javaHome(ctx)}
	if j.home == "" || !j.version21(ctx) {
		return out
	}
	_, _, state := j.invoke(ctx, 10*time.Second, "javac",
		"-J-Xmx128m", "-J-XX:ActiveProcessorCount=1", "-J-XX:+UseSerialGC", "-J-XX:+DisableAttachMechanism", "-J-XX:-UsePerfData",
		"-J-Djava.io.tmpdir=.", "-proc:none", "--release", "21", "--limit-modules", "java.base", "-encoding", "UTF-8",
		"-classpath", "classes", "-sourcepath", "classes", "-d", "classes", javacheck.Source)
	if state != "" {
		if state == javacheck.Runtime {
			state = javacheck.Compile
		}
		out.State = state
		return out
	}
	if info, err := os.Stat(filepath.Join(cwd, "classes", "Main.class")); err != nil || !info.Mode().IsRegular() {
		out.State = javacheck.Compile
		return out
	}
	// JDK 21 is pinned because newer releases can remove the security
	// manager. A second '=' replaces the default policy with an empty grant.
	base := []string{"-Xmx48m", "-Xss512k", "-XX:ActiveProcessorCount=1", "-XX:+UseSerialGC",
		"-XX:MaxMetaspaceSize=64m", "-XX:MaxDirectMemorySize=16m", "-XX:+DisableAttachMechanism", "-XX:-UsePerfData",
		"--limit-modules", "java.base", "-Djava.security.manager", "-Djava.security.policy==file:empty.policy",
		"-Djava.io.tmpdir=.", "-Duser.language=en", "-Duser.country=US",
		"-Dfile.encoding=UTF-8", "-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8", "-cp", "classes", "Main"}
	for _, args := range cases {
		stdout, stderr, state := j.invoke(ctx, 2*time.Second, "java", append(base, args...)...)
		if state != "" {
			out.State = state
			return out
		}
		const warning = "WARNING: A command line option has enabled the Security Manager\nWARNING: The Security Manager is deprecated and will be removed in a future release\n"
		diagnostics, ok := strings.CutPrefix(strings.ReplaceAll(stderr, "\r\n", "\n"), warning)
		if !ok {
			return out
		}
		if diagnostics != "" && stdout != "" {
			out.State = javacheck.Runtime
			return out
		}
		if len(stdout)+len(diagnostics) > javacheck.MaxOutput {
			out.State = javacheck.TooLong
			return out
		}
		out.Lines = append(out.Lines, stdout+diagnostics)
	}
	out.State = javacheck.Complete
	return out
}

type javaTools struct{ cwd, home string }

func javaHome(ctx context.Context) string {
	home := os.Getenv("JAVA_HOME")
	if runtime.GOOS == "darwin" {
		cmd := exec.CommandContext(ctx, "/usr/libexec/java_home", "-F", "-v", "21")
		cmd.Env = []string{"PATH=/usr/bin:/bin"}
		if data, err := cmd.Output(); err == nil {
			home = strings.TrimSpace(string(data))
		}
	}
	if home == "" {
		javac, err := exec.LookPath("javac")
		if err != nil || !filepath.IsAbs(javac) {
			return ""
		}
		javac, err = filepath.EvalSymlinks(javac)
		if err != nil {
			return ""
		}
		home = filepath.Dir(filepath.Dir(javac))
	}
	if !filepath.IsAbs(home) {
		return ""
	}
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		return ""
	}
	return home
}

var jdk21 = regexp.MustCompile(`(?m)^(javac |(?:openjdk|java) version ")21(?:[." +\r\n]|$)`)

func (j javaTools) version21(ctx context.Context) bool {
	for _, tool := range []string{"java", "javac"} {
		stdout, stderr, state := j.invoke(ctx, 4*time.Second, tool, "-version")
		if state != "" || !jdk21.MatchString(stdout+stderr) {
			return false
		}
	}
	return true
}

// The JDK policy applies on every platform. On macOS also restrict both
// compiler and JVM at the OS boundary. Parameters are never profile text.
const javaProfile = `(version 1)
(allow default)
(deny network*)
(deny process-fork)
(deny file-write*)
(deny file-read-data (subpath "/Users") (subpath "/Volumes") (subpath "/private/var/folders") (subpath "/private/tmp"))
(allow file-read-data (subpath (param "WORK")) (subpath (param "JDK")))
(allow file-write* (subpath (param "WORK")) (literal "/dev/null"))`

func (j javaTools) invoke(ctx context.Context, limit time.Duration, tool string, args ...string) (string, string, string) {
	timed, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	bin := filepath.Join(j.home, "bin", tool)
	env := []string{"HOME=" + j.cwd, "TMPDIR=" + j.cwd, "LC_ALL=C"}
	switch runtime.GOOS {
	case "darwin":
		args = append([]string{"-D", "JDK=" + j.home, "-D", "WORK=" + j.cwd, "-p", javaProfile, bin}, args...)
		bin = "/usr/bin/sandbox-exec"
	case "windows":
		bin += ".exe"
		env = append(env, "SystemRoot="+os.Getenv("SystemRoot"), "TEMP="+j.cwd, "TMP="+j.cwd, "USERPROFILE="+j.cwd)
	}
	cmd := exec.CommandContext(timed, bin, args...)
	cmd.Dir = j.cwd
	cmd.Env = env
	configureProcess(cmd)
	cmd.Cancel = func() error { killProcessTree(cmd.Process, 0); return nil }
	cmd.WaitDelay = 500 * time.Millisecond
	var stdout, stderr javaBuffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	switch {
	case timed.Err() != nil:
		return "", "", javacheck.Deadline
	case stdout.full || stderr.full:
		return "", "", javacheck.TooLong
	case cmd.ProcessState == nil:
		return "", "", javacheck.Unavailable
	case err != nil:
		return "", "", javacheck.Runtime
	}
	return stdout.buf.String(), stderr.buf.String(), ""
}

type javaBuffer struct {
	buf  bytes.Buffer
	full bool
}

func (b *javaBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > 4096 {
		b.full = true
		return 0, io.ErrShortWrite
	}
	return b.buf.Write(p)
}
