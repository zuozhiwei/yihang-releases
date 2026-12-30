package acceptance

import (
	"context"
	"encoding/json"
	"strings"

	"allstack/internal/worktree"
	"allstack/internal/zipcheck"
)

// CheckCommittedFiles runs only declarative file rules. It never writes,
// executes or serves student code, or follows URLs from the submission.
// A failed assertion and a transport failure are deliberately distinct.
func CheckCommittedFiles(ctx context.Context, raw json.RawMessage, files *worktree.Manifest, load func(worktree.Blob) ([]byte, error)) (Result, error) {
	var rules ruleSet
	if len(raw) > 256<<10 || json.Unmarshal(raw, &rules) != nil || len(rules.Cases) > 40 {
		return result("rules", RunnerError, "验收规则无效或超出大小限制"), nil
	}
	if err := zipcheck.ValidateRules(raw); err != nil {
		return result("rules", RunnerError, err.Error()), nil
	}
	for _, current := range rules.Cases {
		if current.Type != "file" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if current.Kind == "zip" {
			outcome, err := checkZIP(ctx, current, files, func(_ string, blob worktree.Blob) ([]byte, error) {
				return load(blob)
			})
			if err != nil || outcome.Status != Passed {
				return outcome, err
			}
			continue
		}
		name := current.Path
		if !validProjectPath(name) || current.Cleanup || current.TimeoutMS < 0 || current.TimeoutMS > 60000 {
			return result(current.ID, RunnerError, "文件规则无效，请联系老师检查规则"), nil
		}
		entry, exists := files.File(name)
		// Manifest directories exist only if they contain a submitted file.
		dir := files.HasDirectory(name)
		if !exists && !dir {
			message := "未找到 " + name
			if current.Kind == "directory" {
				message += "。请在目录中放入 .gitkeep 或实际资料"
			}
			return result(current.ID, AssertionFailed, message), nil
		}
		checked := checkFileStructure(current, dir, entry.Size)
		if checked.Status == Passed && needsFileContent(current) {
			data, err := load(entry)
			if err != nil {
				return Result{}, err
			}
			checked = checkFileContent(current, data)
		}
		if checked.Status != Passed {
			if !strings.HasPrefix(checked.Message, name) {
				checked.Message = name + "：" + checked.Message
			}
			return checked, nil
		}
	}
	return result("", Passed, "提交文件检查通过"), nil
}
