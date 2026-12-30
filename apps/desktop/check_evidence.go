package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"allstack/internal/acceptance"
	"allstack/internal/content"
	"allstack/internal/replaydb"
	"allstack/internal/worktree"
)

// Bind a check to the directory at execution time, never to a later choice on
// the submission screen. A local HTML/SQLite file defaults to its containing
// directory. A running service has no such path and needs an explicit source.
func workDirectory(record content.Record, input acceptance.Input) (string, error) {
	kind := record.InputType
	if kind == "" {
		kind = record.Kind
	}
	dir := input.ProjectDir
	var file string
	switch {
	case kind == "web" && !strings.Contains(input.Target, "://"):
		file = input.Target
		if file != "" && !filepath.IsAbs(file) {
			if dir == "" || !filepath.IsLocal(file) {
				return "", errors.New("请选择作品目录内的网页文件。")
			}
			file = filepath.Join(dir, file)
		}
	case kind == "database" && record.DatabaseDriver != "mysql":
		file = input.DatabasePath
	}
	if file != "" {
		if !filepath.IsAbs(file) {
			return "", errors.New("请选择作品目录内的文件。")
		}
		if dir == "" {
			dir = filepath.Dir(file)
		}
		relative, err := filepath.Rel(dir, file)
		if err != nil || !filepath.IsLocal(relative) {
			return "", errors.New("检测文件必须位于所选作品目录内。")
		}
		parts := strings.Split(relative, string(filepath.Separator))
		for i, part := range parts {
			if worktree.Ignored(part, i < len(parts)-1) {
				return "", errors.New("当前文件位于不参与验收的目录，请选择作品源码。")
			}
		}
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("请先选择这次练习的文件夹，再运行验收。")
	}
	return filepath.Clean(dir), nil
}

func runBoundCheck(ctx context.Context, record content.Record, input acceptance.Input, cfg acceptance.Config) ([]acceptance.Result, string) {
	// Persist failures too. Otherwise an earlier success could remain usable.
	fail := func(err error) ([]acceptance.Result, string) {
		var rules struct {
			Cases []struct {
				ID string `json:"caseId"`
			} `json:"cases"`
		}
		_ = json.Unmarshal(record.Rule, &rules)
		results := make([]acceptance.Result, len(rules.Cases))
		status := acceptance.EnvironmentNotReady
		if ctx.Err() != nil {
			status = acceptance.Cancelled
			err = errors.New("验收已停止，请重新运行。")
		}
		for i, c := range rules.Cases {
			results[i] = acceptance.Result{CaseID: c.ID, Status: status, Message: err.Error()}
		}
		return results, ""
	}
	dir, err := workDirectory(record, input)
	if err != nil {
		return fail(err)
	}
	files, err := worktree.Scan(ctx, dir, worktree.BuildOutputs(record.ID)...)
	if err != nil {
		return fail(err)
	}
	before, err := files.Digest()
	if err != nil {
		return fail(err)
	}
	cfg.ProjectFiles = files
	input.ProjectDir = dir
	results := acceptance.Validate(ctx, record.Rule, input, cfg)
	student := replaydb.StudentMode(record.Rule) != ""
	if student {
		for i, r := range results {
			if r.CaseID != "loan-summary" || r.Status != acceptance.Passed {
				continue
			}
			probe, err := replaydb.StudentProbe(record.Rule, dir)
			if err != nil {
				results[i] = acceptance.Result{CaseID: r.CaseID, Status: acceptance.AssertionFailed, Message: err.Error()}
				break
			}
			if len(probe) == 0 {
				continue
			}
			checked := acceptance.Validate(ctx, probe, input, cfg)
			if len(checked) != 1 || checked[0].CaseID != r.CaseID {
				return fail(errors.New("无法核对 queries.sql 中的查询。"))
			}
			result := checked[0]
			result.DurationMS += r.DurationMS
			if result.Status == acceptance.Passed {
				result.Message = "练习库的借阅统计和 queries.sql 查询均已通过。"
			} else {
				result.Message = "queries.sql 未通过只读验收。" + result.Message
			}
			results[i] = result
			break
		}
	}
	for _, r := range results {
		if r.Status != acceptance.Passed {
			return results, ""
		}
	}
	after, err := worktree.Digest(ctx, dir, worktree.BuildOutputs(record.ID)...)
	if err != nil {
		return fail(err)
	}
	if before != after {
		return fail(errors.New("验收期间作品文件有变化，请保存所有文件后重新验收。"))
	}
	if student {
		before = replaydb.StudentDigest(before)
	}
	return results, before
}
