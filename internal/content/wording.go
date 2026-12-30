package content

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
)

// Each wording release identifies its own previous stock catalog. Migration
// 5 also recognizes the older tutorials without platform blocks.
//
//go:embed migrations/005_wording.json
var priorWording []byte

//go:embed migrations/006_wording.json
var priorSteps []byte

// A teacher's published edit to any field except order and rewards protects
// the entire record. The order and rewards are always carried forward.
func wordingFingerprint(r Record) (string, error) {
	r = r.draft()
	r.Order, r.XP, r.TutorialXP = 0, 0, 0
	data, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

// Carry forward only text. In particular, a later seed cannot silently
// substitute a different quiz, assignment rule, or milestone association.
func withWording(group string, live, stock Record) Record {
	if len(live.Quiz) != len(stock.Quiz) || len(live.Milestones) != len(stock.Milestones) {
		return live
	}
	out := live
	out.Summary = stock.Summary
	if group != "stages" {
		out.Title, out.Markdown = stock.Title, stock.Markdown
	}
	if historyGroup(group) {
		out.Goal, out.AIScope, out.Contract = stock.Goal, stock.AIScope, stock.Contract
		out.Prerequisites, out.Requirements = stock.Prerequisites, stock.Requirements
		out.Deliverables, out.Standards, out.CommonErrors = stock.Deliverables, stock.Standards, stock.CommonErrors
		out.Quiz = slices.Clone(live.Quiz)
		for i, next := range stock.Quiz {
			q := &out.Quiz[i]
			if q.Type != next.Type || q.Snippet != next.Snippet || !slices.Equal(q.Options, next.Options) || !slices.Equal(q.Answers, next.Answers) {
				return live
			}
			q.Prompt, q.Hint, q.Explanation = next.Prompt, next.Hint, next.Explanation
		}
		out.Milestones = slices.Clone(live.Milestones)
		for i, next := range stock.Milestones {
			m := &out.Milestones[i]
			if !slices.Equal(m.TaskIDs, next.TaskIDs) {
				return live
			}
			m.Title, m.Description = next.Title, next.Description
		}
	}
	return out
}

func migrateWording(ctx context.Context, tx *sql.Tx) error {
	return refreshMaterials(ctx, tx, priorWording)
}

func migrateSteps(ctx context.Context, tx *sql.Tx) error {
	return refreshMaterials(ctx, tx, priorSteps)
}

// Each migration recognizes its own previous stock records, but updates
// to the migration 8 catalog. Pure text changes keep their work versions
// and immutable snapshots. Drafts and deletions are outside this query.
func refreshMaterials(ctx context.Context, tx *sql.Tx, fingerprints []byte) error {
	version, err := serverVersion(ctx, tx)
	if err != nil || version == 0 {
		return err
	}
	current, err := readPublished(ctx, tx, 0, version)
	if err != nil {
		return err
	}
	seed, err := readLegacySeed()
	if err != nil {
		return err
	}
	stock := overlay(seed, Batch{})
	var known map[string][]string
	if err := json.Unmarshal(fingerprints, &known); err != nil {
		return err
	}
	automated, err := automationFingerprints()
	if err != nil {
		return err
	}
	count := 0
	var archive, lesson Record
	for group, records := range current.Upserts {
		for _, live := range records {
			if automated[group+"/"+live.ID] != nil {
				continue
			}
			fresh, ok := stock[group][live.ID]
			if !ok {
				continue
			}
			hash, err := wordingFingerprint(live)
			if err != nil {
				return err
			}
			if !slices.Contains(known[group+"/"+live.ID], hash) {
				continue
			}
			updated := withWording(group, live, fresh)
			// Even migrations 5 and 6 read the migration 8 catalog. Hold these two
			// records back until both match so the new instructions cannot
			// be published with the old manual grading policy.
			switch {
			case group == "tasks" && live.ID == archiveTaskID:
				archive = updated
				continue
			case group == "courses" && live.ID == archiveCourseID:
				lesson = updated
				continue
			}
			if sameJSON(updated, live) {
				continue
			}
			payload, err := json.Marshal(updated)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE content_records SET payload=?, published_version=?
				WHERE kind=? AND id=? AND deleted=0`, string(payload), version+1, group, live.ID); err != nil {
				return err
			}
			count++
		}
	}
	if archive.ID != "" && lesson.ID != "" {
		n, err := publishArchive(ctx, tx, version+1, current, archive, lesson, stock["tasks"][archiveTaskID])
		if err != nil {
			return err
		}
		count += n
	}
	if count == 0 {
		return nil
	}
	return recordRelease(ctx, tx, version+1, count)
}
