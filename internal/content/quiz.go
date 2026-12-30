package content

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

type MicroQuestion struct {
	Type        string   `json:"type"`
	Prompt      string   `json:"prompt"`
	Snippet     string   `json:"snippet,omitempty"`
	Options     []string `json:"options,omitempty"`
	Answers     []string `json:"answers,omitempty"`
	Hint        string   `json:"hint,omitempty"`
	Explanation string   `json:"explanation,omitempty"`
}

// Public creates a student snapshot. Never modify the editor or grading copy.
func (b Batch) Public() Batch {
	b.Upserts = maps.Clone(b.Upserts)
	if tasks, ok := b.Upserts["tasks"]; ok {
		tasks = slices.Clone(tasks)
		b.Upserts["tasks"] = tasks
		for i, r := range tasks {
			tasks[i].Quiz = slices.Clone(r.Quiz)
			for j := range tasks[i].Quiz {
				q := &tasks[i].Quiz[j]
				q.Answers = nil
				q.Hint, q.Explanation = "", ""
			}
		}
	}
	return b
}

func (r Record) validateQuiz(group string, public bool) error {
	if group != "tasks" || r.Kind != "micro" || r.Evaluation != "micro" || len(r.Quiz) < 1 || len(r.Quiz) > 6 ||
		r.TutorialXP != 0 || len(r.Rule) > 0 || len(r.Rubric) > 0 || len(r.Skills) > 0 || r.Directory != "" || len(r.Deliverables) > 0 {
		return fmt.Errorf("%w：即时练习须有 1 至 6 道题，不能配置作品验收、评级或阅读奖励", ErrBadRecord)
	}
	valid := func(v string, limit int) bool {
		return strings.TrimSpace(v) != "" && utf8.RuneCountInString(v) <= limit
	}
	unique := func(values []string) bool {
		seen := map[string]bool{}
		for _, raw := range values {
			v := strings.TrimSpace(raw)
			if !valid(raw, 200) || seen[v] {
				return false
			}
			seen[v] = true
		}
		return true
	}
	for i, q := range r.Quiz {
		fail := func(reason string) error {
			return fmt.Errorf("%w：%s 的第 %d 题%s", ErrBadRecord, r.ID, i+1, reason)
		}
		if !valid(q.Prompt, 300) || utf8.RuneCountInString(q.Snippet) > 1000 {
			return fail("需要题干（最多 300 字），示例最多 1000 字")
		}
		switch q.Type {
		case "choice":
			if len(q.Options) < 2 || len(q.Options) > 5 || !unique(q.Options) {
				return fail("需要 2 至 5 个不同的选项，每项最多 200 字")
			}
			if !public && (len(q.Answers) != 1 || !q.HasOption(q.Answers[0])) {
				return fail("请选择一个有效的正确选项")
			}
		case "fill":
			if len(q.Options) > 0 {
				return fail("是填空题，不能配置选项")
			}
		default:
			return fail("题型无效")
		}
		if !public && (len(q.Answers) < 1 || len(q.Answers) > 6 || !unique(q.Answers) || !valid(q.Hint, 300) || !valid(q.Explanation, 500)) {
			return fail("需要 1 至 6 个不同的答案（各最多 200 字）、提示（最多 300 字）和解析（最多 500 字）")
		}
	}
	return nil
}
func (q MicroQuestion) HasOption(input string) bool {
	return slices.ContainsFunc(q.Options, func(v string) bool { return strings.TrimSpace(input) == strings.TrimSpace(v) })
}
func (q MicroQuestion) Correct(input string) bool {
	return slices.ContainsFunc(q.Answers, func(v string) bool { return strings.TrimSpace(input) == strings.TrimSpace(v) })
}
