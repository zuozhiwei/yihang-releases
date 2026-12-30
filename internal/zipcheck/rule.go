// Package zipcheck validates the bounded, single-text-file ZIP exercise.
// The editor, local checker and pinned GitHub verifier share the same contract.
package zipcheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"

	"allstack/internal/worktree"
)

type Fields struct {
	Entry    string `json:"entry"`
	Restored string `json:"restored"`
	Text     string `json:"text"`
}

func validPath(name string) bool {
	if !worktree.SafePath(name) {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if worktree.Ignored(part, true) || strings.TrimSpace(part) == "" {
			return false
		}
	}
	return true
}

// ValidateRules is also called for direct JSON imports. Reject misspelled or
// inapplicable options instead of silently falling back to an existence check.
func ValidateRules(raw json.RawMessage) error {
	var set struct {
		Cases []map[string]json.RawMessage `json:"cases"`
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		return errors.New("无法解析文件验收规则")
	}
	for _, fields := range set.Cases {
		var kind string
		if json.Unmarshal(fields["kind"], &kind) != nil {
			kind = ""
		}
		if !strings.EqualFold(kind, "zip") && fields["entry"] == nil && fields["restored"] == nil && fields["text"] == nil {
			continue
		}
		for key := range fields {
			switch key {
			case "caseId", "type", "kind", "path", "entry", "restored", "text", "timeoutMs":
			default:
				return fmt.Errorf("ZIP 规则不支持字段 %q", key)
			}
		}
		var typ, archive string
		var z Fields
		if kind != "zip" || json.Unmarshal(fields["type"], &typ) != nil || typ != "file" {
			return errors.New("entry、restored 和 text 只用于 type 为 file、kind 为 zip 的规则")
		}
		if json.Unmarshal(fields["path"], &archive) != nil || !validPath(archive) || !strings.EqualFold(path.Ext(archive), ".zip") {
			return errors.New("path 应是作品目录里的 .zip 文件路径")
		}
		if json.Unmarshal(fields["entry"], &z.Entry) != nil || !validPath(z.Entry) || strings.Contains(z.Entry, "/") || worktree.Ignored(z.Entry, false) || z.Entry == "__MACOSX" {
			return errors.New("entry 应是压缩包根目录的一个普通文件名")
		}
		if json.Unmarshal(fields["restored"], &z.Restored) != nil || !validPath(z.Restored) || !validPath(z.Restored+"/"+z.Entry) ||
			strings.HasPrefix(archive+"/", z.Restored+"/") || strings.HasPrefix(z.Restored+"/", archive+"/") {
			return errors.New("restored 应是独立的解压文件夹，不能和压缩包路径重叠")
		}
		if json.Unmarshal(fields["text"], &z.Text) != nil || strings.TrimSpace(z.Text) == "" || strings.ContainsAny(z.Text, "\r\n") || len(z.Text) > 4096 {
			return errors.New("text 应是一行非空文字，UTF-8 长度不超过 4096 字节")
		}
		if value, ok := fields["timeoutMs"]; ok {
			var ms *int
			if json.Unmarshal(value, &ms) != nil || ms == nil || *ms < 0 || *ms > 60000 {
				return errors.New("ZIP 用例的 timeoutMs 应为 0 到 60000 的整数")
			}
		}
	}
	return nil
}
