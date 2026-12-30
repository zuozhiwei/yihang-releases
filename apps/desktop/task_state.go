package main

import (
	"context"
	"encoding/json"

	"allstack/internal/acceptance"
	"allstack/internal/content"
	"allstack/internal/localstore"
	"allstack/internal/worktree"
)

type taskSummary struct {
	TaskID      string        `json:"taskId"`
	Seen        bool          `json:"seen"`
	Pending     bool          `json:"pending"`
	LatestCheck *checkSummary `json:"latestCheck,omitempty"`
}

type checkSummary struct {
	TaskVersion int64  `json:"taskVersion"`
	RuleVersion int64  `json:"ruleVersion"`
	Passed      bool   `json:"passed"`
	CreatedAt   string `json:"createdAt"`
}

type localDraft struct {
	Seen             bool    `json:"seen"`
	Pending          bool    `json:"pending"`
	CheckedDirectory *string `json:"checkedDirectory"`
	CheckedTarget    *string `json:"checkedTarget"`
	ProjectDir       string  `json:"projectDir"`
	DatabasePath     string  `json:"databasePath"`
	Target           string  `json:"target"`
}

func (draft localDraft) targetMatches(record content.Record) bool {
	if draft.CheckedDirectory != nil && *draft.CheckedDirectory != draft.ProjectDir {
		return false
	}
	if draft.CheckedTarget == nil {
		return true
	}
	input := record.InputType
	if input == "" {
		input = record.Kind
	}
	switch input {
	case "file":
		return *draft.CheckedTarget == draft.ProjectDir
	case "database":
		return *draft.CheckedTarget == draft.DatabasePath
	case "web", "http":
		return *draft.CheckedTarget == draft.Target
	default:
		return false
	}
}

func checkIDs(raw json.RawMessage) map[string]bool {
	var rules struct {
		Cases []struct {
			CaseID string `json:"caseId"`
		} `json:"cases"`
	}
	if json.Unmarshal(raw, &rules) != nil {
		return nil
	}
	required := make(map[string]bool, len(rules.Cases))
	for _, rule := range rules.Cases {
		if rule.CaseID == "" || required[rule.CaseID] {
			return nil
		}
		required[rule.CaseID] = true
	}
	return required
}

func allPassed(record content.Record, check *localstore.Check) bool {
	if check.TaskVersion != record.TaskVersion || check.RuleVersion != record.RuleVersion {
		return false
	}
	required := checkIDs(record.Rule)
	var results []struct {
		CaseID string            `json:"caseId"`
		Status acceptance.Status `json:"status"`
	}
	if len(required) == 0 || json.Unmarshal(check.Result, &results) != nil || len(results) != len(required) {
		return false
	}
	for _, result := range results {
		if result.Status != acceptance.Passed || !required[result.CaseID] {
			return false
		}
		delete(required, result.CaseID)
	}
	return len(required) == 0
}

func (d *Desktop) taskSummaries(ctx context.Context) ([]taskSummary, error) {
	states, err := d.store.TaskStates(ctx, d.currentProfile())
	if err != nil {
		return nil, err
	}
	catalog, err := d.cache.List(ctx)
	if err != nil {
		return nil, err
	}
	records := make(map[string]content.Record)
	for _, group := range []string{"tasks", "projects"} {
		for _, record := range catalog.Upserts[group] {
			records[record.ID] = record
		}
	}
	items := make([]taskSummary, 0, len(states))
	for _, state := range states {
		var draft localDraft
		if err := json.Unmarshal(state.Draft, &draft); err != nil {
			return nil, err
		}
		item := taskSummary{TaskID: state.TaskID, Seen: draft.Seen, Pending: draft.Pending}
		record, found := records[item.TaskID]
		if check := state.Latest; check != nil && found && draft.targetMatches(record) {
			// A legacy successful check remains readable, but is not ready for submission.
			if allPassed(record, check) && !worktree.ValidDigest(check.WorktreeDigest) {
				items = append(items, item)
				continue
			}
			item.LatestCheck = &checkSummary{TaskVersion: check.TaskVersion, RuleVersion: check.RuleVersion, CreatedAt: check.CreatedAt, Passed: allPassed(record, check)}
		}
		items = append(items, item)
	}
	return items, nil
}
