package replayapi

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const spring = "/opt/spring/*"

var (
	mainMethod  = regexp.MustCompile(`\b(?:public\s+static|static\s+public)\s+void\s+main\s*\(`)
	packageName = regexp.MustCompile(`(?m)^\s*package\s+([\pL\pN_$.]+)\s*;`)
	className   = regexp.MustCompile(`^[\pL_$][\pL\pN_$]*$`)
)

func javaSources(files map[string][]byte) (string, []string) {
	for _, dir := range []string{"", "backend/"} {
		var sources []string
		for name := range files {
			if strings.HasPrefix(name, dir+"src/main/java/") && strings.HasSuffix(name, ".java") {
				sources = append(sources, name)
			}
		}
		if len(sources) > 0 {
			slices.Sort(sources)
			return dir, sources
		}
		if _, ok := files[dir+"Main.java"]; ok {
			return dir, []string{dir + "Main.java"}
		}
	}
	return "", nil
}

func entryPoint(root string, sources []string) (string, error) {
	var main string
	for _, filename := range sources {
		data, err := os.ReadFile(filepath.Join(root, filename))
		if err != nil {
			return "", err
		}
		if !mainMethod.Match(data) {
			continue
		}
		name := strings.TrimSuffix(path.Base(filename), ".java")
		if !className.MatchString(name) || main != "" {
			return "", errors.New("请只保留一个有效的 Java 主类")
		}
		main = name
		if m := packageName.FindSubmatch(data); m != nil {
			main = string(m[1]) + "." + main
		}
	}
	if main == "" {
		return "", errors.New("Java 项目缺少 public static void main 入口")
	}
	return main, nil
}

// Keep checked-in binaries out of the classpath, including binaries under
// src/main/resources. The only dependencies are the image's pinned libraries.
func copyResources(root, dir, classes string, files map[string][]byte) error {
	for name := range files {
		rel, ok := strings.CutPrefix(name, dir+"src/main/resources/")
		if !ok {
			continue
		}
		switch strings.ToLower(path.Ext(rel)) {
		case ".jar", ".class":
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return err
		}
		out := filepath.Join(classes, rel)
		if err := os.MkdirAll(filepath.Dir(out), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(out, data, 0600); err != nil {
			return err
		}
	}
	return nil
}

func serveJava(ctx context.Context, root string, files map[string][]byte) error {
	dir, sources := javaSources(files)
	main, err := entryPoint(root, sources)
	if err != nil {
		return err
	}
	classes, err := os.MkdirTemp("", "classes-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(classes)
	cwd := filepath.Join(root, dir)
	args := []string{"-J-Xmx160m", "-J-XX:ActiveProcessorCount=2", "-J-XX:+UseSerialGC", "-proc:none", "-encoding", "UTF-8", "-parameters", "-classpath", spring, "-d", classes}
	for _, name := range sources {
		args = append(args, filepath.Join(root, name))
	}
	if err := command(ctx, cwd, port, "javac", args...).Run(); err != nil {
		return err
	}
	if err := copyResources(root, dir, classes, files); err != nil {
		return err
	}
	return command(ctx, cwd, port, "java",
		"-Xmx192m", "-XX:ActiveProcessorCount=2", "-XX:+UseSerialGC",
		"-Dfile.encoding=UTF-8", "-Dserver.address=127.0.0.1", "-Dserver.port="+port,
		"-classpath", classes+":"+spring, main).Run()
}
