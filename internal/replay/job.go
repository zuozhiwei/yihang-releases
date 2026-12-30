// Package replay defines the narrow, detached protocol between the API and
// disposable offline containers. No path, command, DSN or token from the
// student's machine is part of a job.
package replay

import (
	"encoding/json"
	"errors"
	"fmt"

	"allstack/internal/content"
	"allstack/internal/javacheck"
)

const (
	Queued      = "queued"
	Running     = "running"
	Failed      = "failed"
	Passed      = "passed"
	Unavailable = "unavailable"
)

type Outcome struct {
	State   string `json:"state"`
	Mode    string `json:"mode,omitempty"`
	Message string `json:"message"`
	Cases   []Case `json:"cases,omitempty"`
}
type Case struct {
	ID     string `json:"caseId"`
	Status string `json:"status"`
}

type Job struct {
	ID        string
	Kind      string
	Driver    string
	Rule      json.RawMessage
	Files     map[string][]byte
	JavaProbe int `json:",omitempty"`
}
type Rule struct {
	ID     string `json:"caseId"`
	Type   string `json:"type"`
	Kind   string `json:"kind"`
	Driver string `json:"driver"`
}

func Dynamic(task content.Record) bool {
	var rules struct{ Cases []Rule }
	if len(task.Rule) == 0 {
		return false
	}
	if json.Unmarshal(task.Rule, &rules) != nil {
		return true
	}
	for _, r := range rules.Cases {
		if r.Type != "file" {
			return true
		}
	}
	return false
}

// File cases have already been checked by the API using immutable blobs.
// Refuse a combination we cannot replay rather than silently skipping cases.
func Plan(task content.Record) (Job, error) {
	var source, filtered struct {
		Cases []json.RawMessage `json:"cases"`
	}
	job := Job{ID: task.ID}
	if json.Unmarshal(task.Rule, &source) != nil {
		return job, errors.New("复验规则无法读取。")
	}
	for _, raw := range source.Cases {
		var c Rule
		if json.Unmarshal(raw, &c) != nil || c.ID == "" {
			return job, errors.New("复验用例不完整。")
		}
		switch c.Type {
		case "file":
			continue
		case "http", "browser":
			if c.Type == "http" && (c.Kind == "nginxHome" || c.Kind == "nginxProxy") {
				job.Driver = "nginx"
			}
		case "java":
			if err := javacheck.ValidateRules(task.Rule); err != nil {
				return job, err
			}
		case "database":
			if c.Driver == "" {
				c.Driver = "sqlite"
			}
			if (task.DatabaseDriver != "" && task.DatabaseDriver != c.Driver) || (job.Driver != "" && job.Driver != c.Driver) || (c.Driver != "sqlite" && c.Driver != "mysql") {
				return job, errors.New("数据库驱动与课程不符。")
			}
			job.Driver = c.Driver
		default:
			return job, errors.New("复验用例类型不受支持。")
		}
		if job.Kind != "" && job.Kind != c.Type {
			return job, errors.New("请把不同运行环境的验收拆成多个关卡。")
		}
		job.Kind = c.Type
		filtered.Cases = append(filtered.Cases, raw)
	}
	if len(filtered.Cases) == 0 || len(filtered.Cases) > 40 {
		return job, errors.New("没有可执行的复验用例。")
	}
	job.Rule, _ = json.Marshal(filtered)
	return job, nil
}

// Check exact coverage again outside the checker. Never accept an exit code,
// an empty response, a partial pass or an application log as a grade.
func Confirm(job Job, out Outcome) Outcome {
	if out.State != Passed && out.State != Failed && out.State != Unavailable {
		return Infrastructure()
	}
	if out.State != Passed {
		return out
	}
	var rules struct{ Cases []Rule }
	if json.Unmarshal(job.Rule, &rules) != nil || len(rules.Cases) == 0 || len(rules.Cases) != len(out.Cases) {
		return Infrastructure()
	}
	seen := map[string]bool{}
	for i, c := range rules.Cases {
		if c.ID == "" || seen[c.ID] || c.ID != out.Cases[i].ID || out.Cases[i].Status != "passed" {
			return Infrastructure()
		}
		seen[c.ID] = true
	}
	out.Message = fmt.Sprintf("已按固定提交在隔离环境重新运行，%d 项检查全部通过。", len(out.Cases))
	return out
}

func Infrastructure() Outcome {
	return Outcome{State: Unavailable, Message: "隔离复验暂时不可用，未计分。请稍后重试，或请管理员检查 Docker 和验收镜像。"}
}
func Reject(msg string) Outcome { return Outcome{State: Failed, Message: msg} }
