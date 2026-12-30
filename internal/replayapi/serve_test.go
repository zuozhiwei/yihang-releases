package replayapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestHasJavaMatchesSourceSelection(t *testing.T) {
	for name, want := range map[string]bool{
		"Main.java":                            true,
		"src/main/java/com/books/Catalog.java": true,
		"backend/Main.java":                    true,
		"backend/src/main/java/Hello.java":     true,
		"backend/src/test/java/Main.java":      false,
		"docs/Main.java":                       false,
		"backend/target/Main.class":            false,
		"server.mjs":                           false,
	} {
		files := map[string][]byte{name: nil}
		_, sources := javaSources(files)
		if HasJava(files) != want || (len(sources) > 0) != want {
			t.Errorf("source detection %q: got %v, %v; want %v", name, HasJava(files), sources, want)
		}
	}
}

func write(t *testing.T, root, name, contents string) {
	t.Helper()
	filename := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestJavaEntryPoint(t *testing.T) {
	fixture := "../../examples/acceptance/replay/spring"
	if got, err := entryPoint(fixture, []string{"src/main/java/camp/catalog/CatalogApplication.java"}); err != nil || got != "camp.catalog.CatalogApplication" {
		t.Fatalf("Spring fixture entry: %q, %v", got, err)
	}
	root := t.TempDir()
	const src = "class Main { public static void main(String[] args) {} }"
	write(t, root, "Main.java", src)
	if got, err := entryPoint(root, []string{"Main.java"}); err != nil || got != "Main" {
		t.Fatalf("standalone entry: %q, %v", got, err)
	}
	write(t, root, "-version.java", src)
	write(t, root, "Other.java", src)
	write(t, root, "Book.java", "record Book(int id) {}")
	for _, s := range [][]string{{"-version.java"}, {"Main.java", "Other.java"}, {"Book.java"}} {
		if _, err := entryPoint(root, s); err == nil {
			t.Errorf("invalid entry %v accepted", s)
		}
	}
}

// Replace trusted image binaries with test doubles to verify launch arguments
// without executing any repository-supplied code or opening sockets on the host.
func binaries(t *testing.T, programs map[string]string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("test doubles require /bin/sh")
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	for name, body := range programs {
		err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nset -eu\n"+body+"\n"), 0700)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestServeJavaCompilesOnlyMainSources(t *testing.T) {
	binaries(t, map[string]string{
		"javac": `printf '%s\n' "$@" > compile.log`,
		"java": `printf '%s\n' "$@" > run.log
while [ "$1" != "-classpath" ]; do shift; done
classes=$(printf '%s' "$2" | cut -d: -f1)
test -f "$classes/app/application.properties"
test ! -e "$classes/app/Bad.class"
test ! -e "$classes/app/Bad.jar"`,
	})
	root := t.TempDir()
	dir := filepath.Join(root, "backend")
	src := "src/main/java/camp/Application.java"
	write(t, dir, src, "package camp; public class Application { public static void main(String... args) {} }")
	for _, name := range []string{"src/test/java/Main.java", "src/main/resources/app/application.properties", "src/main/resources/app/Bad.class", "src/main/resources/app/Bad.jar", "pom.xml", "mvnw", "build.gradle", "target/Bad.jar"} {
		write(t, dir, name, "ignored")
	}
	if err := Serve(t.Context(), "spring-catalog", root); err != nil {
		t.Fatal(err)
	}
	compile := strings.Fields(read(t, dir, "compile.log"))
	want := []string{"-proc:none", "-parameters", "UTF-8", "-classpath", spring, filepath.Join(dir, src)}
	for _, arg := range want {
		if !slices.Contains(compile, arg) {
			t.Errorf("missing %q in %v", arg, compile)
		}
	}
	run := strings.Fields(read(t, dir, "run.log"))
	for _, arg := range []string{"-Dserver.port=8080", "-Dserver.address=127.0.0.1", "camp.Application"} {
		if !slices.Contains(run, arg) {
			t.Errorf("missing %q in %v", arg, run)
		}
	}
	for _, arg := range slices.Concat(compile, run) {
		if strings.Contains(arg, "Bad") || strings.Contains(arg, "src/test") || strings.Contains(arg, "gradle") || strings.Contains(arg, "mvn") {
			t.Errorf("unexpected argument %q", arg)
		}
	}
}

func TestServeNodeFixedCommand(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "test-token")
	t.Setenv("NODE_OPTIONS", "--bad-option")
	binaries(t, map[string]string{"node": `printf '%s %s %s %s' "$HOST" "$PORT" "$*" "${GITHUB_TOKEN-}${NODE_OPTIONS-}" > node.log`})
	root := t.TempDir()
	write(t, root, "backend/server.js", "ignored")
	write(t, root, "package.json", `{"scripts":{"start":"unexpected"}}`)
	if err := Serve(t.Context(), "api", root); err != nil {
		t.Fatal(err)
	}
	if got := read(t, root, "backend/node.log"); got != "127.0.0.1 8080 server.js " {
		t.Errorf("unexpected environment or command %q", got)
	}
	cmd := node(t.Context(), root, map[string][]byte{"server.mjs": nil, "server.js": nil}, upstreamPort)
	if cmd.Dir != root || !slices.Equal(cmd.Args, []string{"node", "server.mjs"}) || !slices.Contains(cmd.Env, "PORT=8091") || cmd.Stdout != nil || cmd.Stderr != nil {
		t.Errorf("unexpected proxy upstream command %v", cmd)
	}
}

func TestServeNginxValidatesFirst(t *testing.T) {
	root := t.TempDir()
	binaries(t, map[string]string{"nginx": `printf '%s\n' "$*" >> nginx.log
while [ "$1" != "-c" ]; do shift; done
cat "$2" > config.log`, "node": `echo unexpected > node.log`})
	write(t, root, "nginx.conf", "server { listen 127.0.0.1:8080; root dist; }")
	write(t, root, "server.mjs", "ignored")
	if err := Serve(t.Context(), "nginx-proxy", root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "node.log")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("Nginx replay should never start a submitted Node backend")
	}
	log := strings.Split(strings.TrimSpace(read(t, root, "nginx.log")), "\n")
	if len(log) != 2 || log[0] != log[1]+" -t" {
		t.Fatalf("unexpected invocations: %v", log)
	}
	conf := read(t, root, "config.log")
	for _, part := range []string{"daemon off;", "pid ", "proxy_temp_path ", "include " + root + "/nginx.conf;"} {
		if !strings.Contains(conf, part) {
			t.Errorf("missing %q in %q", part, conf)
		}
	}
}

func TestServeRejectsIncompleteJobs(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", "{}")
	for _, task := range []string{"api", "nginx-proxy"} {
		if err := Serve(t.Context(), task, root); err == nil {
			t.Errorf("missing entry accepted for %s", task)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Serve(ctx, "api", root); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: %v", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink("package.json", filepath.Join(root, "server.js")); err != nil {
			t.Fatal(err)
		}
		if err := Serve(t.Context(), "api", root); err == nil || !strings.Contains(err.Error(), "常规文件") {
			t.Errorf("symlink: %v", err)
		}
	}
}
