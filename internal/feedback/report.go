// Package feedback defines the only diagnostic fields accepted from the UI.
// No event has an account, installation ID, arbitrary logs or stack strings.
package feedback

import (
	"allstack/internal/desktopupdate"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type Report struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Version     string   `json:"version"`
	Platform    string   `json:"platform"`
	Area        string   `json:"area"`
	Category    string   `json:"category"`
	OccurredAt  string   `json:"occurredAt"`
	Frames      []string `json:"frames"`
	Description string   `json:"description"`
}

var ValidID = regexp.MustCompile(`^[0-9a-f]{32}$`)
var goFrame = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}\.go:[1-9][0-9]{0,6}$`)
var jsFrame = regexp.MustCompile(`^(?:index|web|app|chunk|vendor|feedback)(?:-[A-Za-z0-9_-]{5,20})?\.js:[1-9][0-9]{0,6}:[0-9]{1,9}$`)
var likelySecret = regexp.MustCompile(`(?i)(?:bearer\s+\S+|gh[pousr]_[A-Za-z0-9]{12,}|github_pat_|(?:token|passw(?:or)?d|api[_-]?key|密码|密钥)\s*[:=：]\s*\S+|-----BEGIN [A-Z ]*PRIVATE KEY|(?:[a-z]:\\users\\|/(?:home|users)/)[^/\\\s]+)`)

func (r Report) Validate() error {
	bad := errors.New("问题报告格式有误，请重新打开反馈窗口。")
	if !ValidID.MatchString(r.ID) || len(r.Version) > 64 || !desktopupdate.ValidVersion(r.Version) ||
		!slices.Contains([]string{"web", "macos-arm64", "macos-x64", "windows-x64", "windows-x64-portable", "desktop"}, r.Platform) ||
		!slices.Contains([]string{"startup", "signin", "map", "lesson", "practice", "typing", "projects", "jobs", "growth", "people", "questions", "settings", "messages", "review", "other"}, r.Area) ||
		len(r.Frames) > 8 || utf8.RuneCountInString(r.Description) > 1500 {
		return bad
	}
	if t, err := time.Parse(time.RFC3339, r.OccurredAt); err != nil || t.Year() < 2000 || t.Year() > 2100 {
		return bad
	}
	frame := jsFrame
	switch r.Kind {
	case "crash":
		if r.Platform == "web" || r.Area != "startup" || !slices.Contains([]string{"panic", "fatal", "exit", "startup"}, r.Category) {
			return bad
		}
		frame = goFrame
	case "ui":
		if !slices.Contains([]string{"TypeError", "ReferenceError", "RangeError", "SyntaxError", "Error", "PromiseRejection", "VueError", "URIError", "DOMException"}, r.Category) {
			return bad
		}
	case "manual":
		if len(r.Frames) != 0 || r.Category != "feedback" || strings.TrimSpace(r.Description) == "" {
			return errors.New("请写下遇到的问题。")
		}
	default:
		return bad
	}
	for _, f := range r.Frames {
		if !frame.MatchString(f) {
			return bad
		}
	}
	if likelySecret.MatchString(r.Description) {
		return errors.New("描述中可能包含密码、密钥或个人路径。请移除后再发送。")
	}
	return nil
}
