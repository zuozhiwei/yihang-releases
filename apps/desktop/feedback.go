package main

import (
	"allstack/internal/feedback"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"time"
)

const monitorArg = "--yihang-crash-monitor"
const maxNativeReports = 5

// Keep the original stack dump, arguments and panic text out of files and out
// of the webview. Only the monitor observes the pipe. It has no network code.
// The helper exits before normal shutdown so it cannot lock a Windows update.
func startCrashMonitor() func(error) {
	noop := func(error) {}
	exe, err := os.Executable()
	if err != nil {
		return noop
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return noop
	}
	cmd := exec.Command(exe, monitorArg)
	cmd.Stdin = reader
	err = cmd.Start()
	reader.Close()
	if err != nil {
		writer.Close()
		return noop
	}
	err = debug.SetCrashOutput(writer, debug.CrashOptions{})
	finish := func(why error) {
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		marker := "clean"
		if why != nil {
			marker = "startup"
		}
		_, _ = writer.WriteString(marker)
		writer.Close()
		_ = cmd.Wait()
	}
	if err != nil {
		finish(nil)
		return noop
	}
	return finish
}

func monitorRoot() string {
	if portable != nil {
		exe, err := os.Executable()
		if err != nil {
			return ""
		}
		return learningDir(filepath.Dir(exe), "数据")
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return env("ALLSTACK_LOCAL_DIR", learningDir(base, ""))
}

// Only compiler-emitted Go file locations following a goroutine header.
// Deliberately ignore the first line, function arguments and absolute paths.
var sourceLine = regexp.MustCompile(`^\t(?:.*[/\\])?([a-zA-Z0-9_]{1,64}\.go:[1-9][0-9]{0,6})(?:\s|$)`)

func readCrash(input io.Reader, platform, version string) *feedback.Report {
	data, err := io.ReadAll(io.LimitReader(input, 128<<10))
	if err != nil || string(data) == "clean" {
		return nil
	}
	_, _ = io.Copy(io.Discard, input)
	var id [16]byte
	if _, err = rand.Read(id[:]); err != nil {
		return nil
	}
	if platform == "" {
		platform = "desktop"
	}
	report := &feedback.Report{ID: hex.EncodeToString(id[:]), Platform: platform, Version: version, Area: "startup",
		Kind: "crash", Category: "exit", OccurredAt: time.Now().UTC().Format(time.RFC3339), Frames: []string{}}
	switch {
	case bytes.Equal(data, []byte("startup")):
		report.Category = "startup"
	case bytes.HasPrefix(data, []byte("panic:")):
		report.Category = "panic"
	case len(data) > 0:
		report.Category = "fatal"
	}
	stack := false
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.HasPrefix(line, "goroutine ") {
			if stack {
				break
			}
			stack = true
		}
		if !stack {
			continue
		}
		if match := sourceLine.FindStringSubmatch(line); match != nil {
			report.Frames = append(report.Frames, match[1])
			if len(report.Frames) == 8 {
				break
			}
		}
	}
	return report
}

func captureCrash(root string, input io.Reader) {
	report := readCrash(input, currentPlatform(), desktopVersion)
	if report == nil || report.Validate() != nil || root == "" {
		return
	}
	dir := filepath.Join(root, "diagnostics")
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	payload, err := json.Marshal(report)
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, report.ID+".json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	_, _ = f.Write(payload)
	_ = f.Close()
	_ = crashReports(root)
}

func crashReports(root string) []feedback.Report {
	reports := []feedback.Report{}
	dir := filepath.Join(root, "diagnostics")
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !feedback.ValidID.MatchString(id) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
			continue
		}
		data, err := os.ReadFile(path)
		var r feedback.Report
		if err != nil || json.Unmarshal(data, &r) != nil || r.Validate() != nil || r.Kind != "crash" || r.ID != id || r.Description != "" {
			continue
		}
		when, _ := time.Parse(time.RFC3339, r.OccurredAt)
		if time.Since(when) > 30*24*time.Hour {
			_ = os.Remove(path)
			continue
		}
		reports = append(reports, r)
	}
	sort.Slice(reports, func(i, j int) bool { return reports[i].OccurredAt > reports[j].OccurredAt })
	for len(reports) > maxNativeReports {
		last := len(reports) - 1
		_ = os.Remove(filepath.Join(dir, reports[last].ID+".json"))
		reports = reports[:last]
	}
	return reports
}

func (d *Desktop) feedbackAction(ctx context.Context, op operation) (any, error) {
	switch op.Action {
	case "feedbackStatus":
		platform := currentPlatform()
		if platform == "" {
			platform = "desktop"
		}
		return map[string]any{"reports": crashReports(d.root), "platform": platform}, nil
	case "discardCrash":
		if !feedback.ValidID.MatchString(op.Key) {
			return nil, errors.New("无效的报告编号。")
		}
		err := os.Remove(filepath.Join(d.root, "diagnostics", op.Key+".json"))
		if err != nil && !os.IsNotExist(err) {
			return nil, errors.New("无法清除本机报告。")
		}
		return true, nil
	case "sendFeedback":
		var report feedback.Report
		if err := json.Unmarshal(op.Value, &report); err != nil {
			return nil, errors.New("无法读取问题描述。")
		}
		if err := report.Validate(); err != nil {
			return nil, err
		}
		body, err := json.Marshal(report)
		if err != nil {
			return nil, err
		}
		// Anonymous even when a session is active. remote also honors offline mode.
		return d.remote(ctx, "POST", "/api/feedback", body, "")
	}
	return nil, errors.New("未知操作。")
}
