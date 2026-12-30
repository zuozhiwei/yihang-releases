package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"allstack/internal/content"
	"allstack/internal/localstore"
	"allstack/internal/worktree"
)

// An offline pass can be replayed only for the rule set it actually ran.
// Never put paths, message text, logs or the learner's files in this journal.
type localReport struct {
	WorktreeDigest string `json:"worktreeDigest"`
	TaskVersion    int64  `json:"taskVersion"`
	RuleVersion    int64  `json:"ruleVersion"`
	Status         string `json:"status"`
	Results        []struct {
		CaseID string `json:"caseId"`
		Status string `json:"status"`
	} `json:"results"`
}

type savedPass struct {
	Report localReport `json:"report"`
	Rule   string      `json:"rule"`
	Dirty  bool        `json:"dirty"`
}

type readProgress struct {
	TaskVersion int64    `json:"taskVersion"`
	CourseID    string   `json:"courseId"`
	Read        []string `json:"read"`
	Dirty       bool     `json:"dirty,omitempty"`
}

type localRecord struct {
	ID, Key, Raw string
	Version      int64
	Pass         *localReport
	Reading      *readProgress
	Dirty        bool
}

func (d *Desktop) rememberPass(ctx context.Context, profile string, task content.Record, raw json.RawMessage, digest string) error {
	check := localstore.Check{TaskVersion: task.TaskVersion, RuleVersion: task.RuleVersion, Result: raw}
	if !worktree.ValidDigest(digest) || !allPassed(task, &check) {
		return nil
	}
	pass := savedPass{Dirty: true, Rule: fmt.Sprintf("%x", sha256.Sum256(task.Rule)), Report: localReport{
		WorktreeDigest: digest, TaskVersion: task.TaskVersion, RuleVersion: task.RuleVersion, Status: "passed",
	}}
	if err := json.Unmarshal(raw, &pass.Report.Results); err != nil {
		return err
	}
	saved, err := json.Marshal(pass)
	if err != nil {
		return err
	}
	return d.store.Save(ctx, profile, "@pass/"+task.ID, saved)
}

func (d *Desktop) confirmPass(ctx context.Context, profile, id string, request json.RawMessage) error {
	var report localReport
	if err := json.Unmarshal(request, &report); err != nil {
		return err
	}
	if report.Status != "passed" || report.WorktreeDigest == "" {
		return nil
	}
	_, err := d.store.DB.ExecContext(ctx, `UPDATE settings SET value=json_set(value,'$.dirty',json('false'))
		WHERE profile=? AND key=? AND json_extract(value,'$.report.worktreeDigest')=?
		AND json_extract(value,'$.report.taskVersion')=? AND json_extract(value,'$.report.ruleVersion')=?`,
		profile, "@pass/"+id, report.WorktreeDigest, report.TaskVersion, report.RuleVersion)
	return err
}

func (d *Desktop) localRecords(ctx context.Context, profile string, batch content.Batch) ([]localRecord, error) {
	tasks := map[string]content.Record{}
	for _, task := range batch.Upserts["tasks"] {
		tasks[task.ID] = task
	}
	rows, err := d.store.DB.QueryContext(ctx, `SELECT key,value FROM settings WHERE profile=? AND
		(key GLOB '@pass/*' OR key GLOB 'reading/*') ORDER BY key`, profile)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []localRecord
	for rows.Next() {
		var item localRecord
		if err := rows.Scan(&item.Key, &item.Raw); err != nil {
			return nil, err
		}
		kind, id, _ := strings.Cut(item.Key, "/")
		task, ok := tasks[id]
		if !ok {
			continue
		}
		item.ID, item.Version = id, task.TaskVersion
		if kind == "@pass" {
			var p savedPass
			if err := json.Unmarshal([]byte(item.Raw), &p); err != nil {
				return nil, err
			}
			if task.Evaluation != "local" || p.Report.TaskVersion != task.TaskVersion || p.Report.RuleVersion != task.RuleVersion || p.Rule != fmt.Sprintf("%x", sha256.Sum256(task.Rule)) {
				continue
			}
			item.Pass, item.Dirty = &p.Report, p.Dirty
		} else {
			var r readProgress
			if json.Unmarshal([]byte(item.Raw), &r) != nil || r.TaskVersion != task.TaskVersion || r.CourseID == "" {
				continue
			}
			item.Reading, item.Dirty = &r, r.Dirty
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (d *Desktop) sendLocalRecords(ctx context.Context, profile, token string) error {
	batch, err := d.cache.List(ctx)
	if err != nil || batch.ToVersion == 0 {
		return err
	}
	records, err := d.localRecords(ctx, profile, batch)
	if err != nil {
		return err
	}
	lessons := map[string]int{}
	for _, c := range batch.Upserts["courses"] {
		lessons[c.TaskID]++
	}
	for _, item := range records {
		if !item.Dirty {
			continue
		}
		if profile != d.currentProfile() {
			return errors.New("账号已切换，请重新同步")
		}
		if item.Pass != nil {
			raw, err := json.Marshal(item.Pass)
			if err != nil {
				return err
			}
			if _, err = d.remote(ctx, "PUT", "/api/me/checks/"+item.ID, raw, token); err != nil {
				return err
			}
			if err = d.confirmPass(ctx, profile, item.ID, raw); err != nil {
				return err
			}
			continue
		}
		// Send reading before tutorial completion. The server merges the
		// sections the student already read on a different device.
		item.Reading.Dirty = false
		request, err := json.Marshal(item.Reading)
		if err != nil {
			return err
		}
		raw, err := d.remote(ctx, "PUT", "/api/me/reading/"+item.ID, request, token)
		if err != nil {
			return err
		}
		var confirmed readProgress
		if err = json.Unmarshal(raw, &confirmed); err != nil {
			return err
		}
		if confirmed.TaskVersion != item.Version {
			return content.ErrVersion
		}
		if n := lessons[item.ID]; n > 0 && len(confirmed.Read) == n {
			if err = d.store.RememberProgress(ctx, profile, localstore.Progress{TaskID: item.ID, TaskVersion: item.Version, Completed: true}); err != nil {
				return err
			}
		}
		if _, err = d.store.DB.ExecContext(ctx, "UPDATE settings SET value=? WHERE profile=? AND key=? AND value=?", string(raw), profile, item.Key, item.Raw); err != nil {
			return err
		}
	}
	return nil
}
