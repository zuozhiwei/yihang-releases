package acceptance

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"allstack/internal/javacheck"
)

var costRule = json.RawMessage(`{"cases":[{"caseId":"java-cost","type":"java","timeoutMs":30000}]}`)

func requireJDK(t *testing.T) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tools := javaTools{cwd: dir, home: javaHome(t.Context())}
	if tools.home == "" || !tools.version21(t.Context()) {
		if os.Getenv("ALLSTACK_SMOKE_JAVA") == "1" {
			t.Fatal("JDK 21 sandbox unavailable")
		}
		t.Skip("requires JDK 21")
	}
}

func TestJavaCostFileSelection(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Main.class", "main.java"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("stub"), 0600); err != nil {
			t.Fatal(err)
		}
		r := Validate(t.Context(), costRule, Input{ProjectDir: dir}, Config{})
		if len(r) != 1 || r[0].Status != AssertionFailed || !strings.Contains(r[0].Message, "Main.java") {
			t.Fatalf("%+v", r)
		}
	}
}

func TestJavaCostLocal(t *testing.T) {
	requireJDK(t)
	dir := t.TempDir()
	src, err := os.ReadFile("../../examples/acceptance/replay/java-cost/Main.java")
	if err != nil {
		t.Fatal(err)
	}
	// Neither inherited VM options nor an old binary should reach the run.
	t.Setenv("_JAVA_OPTIONS", "-XbadOption")
	old := filepath.Join(dir, "Main.class")
	if err := os.WriteFile(old, []byte("stale"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, source string
		want         Status
		hint         string
	}{
		{"correct", string(src), Passed, ""},
		{"compile", "public class Main {", AssertionFailed, "编译失败"},
		{"overflow", strings.Replace(string(src), "* 2L", "* 2", 1), AssertionFailed, "4294967280"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, "Main.java"), []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			r := Validate(t.Context(), costRule, Input{ProjectDir: dir}, Config{})
			if len(r) != 1 || r[0].Status != tc.want || !strings.Contains(r[0].Message, tc.hint) {
				t.Fatalf("%+v", r)
			}
			if b, err := os.ReadFile(old); err != nil || string(b) != "stale" {
				t.Fatal("overwrote class file")
			}
		})
	}
}

func TestJavaCostIsolation(t *testing.T) {
	requireJDK(t)
	sentinel := filepath.Join(t.TempDir(), "sentinel")
	if err := os.WriteFile(sentinel, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	probe := fmt.Sprintf(`import java.nio.file.*;
public class Main {
    public static void main(String[] args) throws Exception {
        int blocked = 0;
        try { Files.readString(Path.of(%q)); } catch (SecurityException e) {blocked++;}
        try { Files.writeString(Path.of(%q), "changed"); } catch (SecurityException e) {blocked++;}
        try { new ProcessBuilder("nonexistent-test-executable").start(); } catch (SecurityException e) {blocked++;}
        try { new java.net.Socket("127.0.0.1", %d).close(); } catch (SecurityException e) {blocked++;}
        try { System.getenv("HOME"); } catch (SecurityException e) {blocked++;}
        System.out.println(blocked);
    }
}`, sentinel, sentinel, listener.Addr().(*net.TCPAddr).Port)
	got := RunJavaCost(t.Context(), []byte(probe), 41)
	if got.State != javacheck.Complete || len(got.Lines) != len(javacheck.Arguments(41)) {
		t.Fatalf("%+v", got)
	}
	for _, value := range got.Lines {
		if strings.TrimSpace(value) != "5" {
			t.Fatalf("sandbox did not block all attempts: %q", value)
		}
	}
	if b, err := os.ReadFile(sentinel); err != nil || string(b) != "unchanged" {
		t.Fatal("wrote external file")
	}
}

func TestJavaCostLimits(t *testing.T) {
	requireJDK(t)
	for statement, want := range map[string]string{
		"while(true) {}":                        javacheck.Deadline,
		`System.out.println("x".repeat(9999));`: javacheck.TooLong,
	} {
		src := []byte("public class Main {public static void main(String[] a){" + statement + "}}")
		if got := RunJavaCost(t.Context(), src, 42); got.State != want {
			t.Errorf("got %s want %s", got.State, want)
		}
	}
}
