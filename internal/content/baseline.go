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

// Fingerprints of the old built-in data in both the original seed and the
// stage -> task -> course migration. Never identify a built-in by ID alone.
//
//go:embed migrations/003_baseline.json
var oldBaseline []byte

func migrateBaseline(ctx context.Context, tx *sql.Tx) error {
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
	live := overlay(current, Batch{})
	var fingerprints map[string][]string
	if err = json.Unmarshal(oldBaseline, &fingerprints); err != nil {
		return err
	}
	matches := func(group string, r Record) bool {
		data, err := json.Marshal(r.draft())
		return err == nil && slices.Contains(fingerprints[group+"/"+r.ID], fmt.Sprintf("%x", sha256.Sum256(data)))
	}
	updates := emptyBatch(version, version)
	for _, task := range seed.Upserts["tasks"] {
		// The ZIP rule and the lesson describing its files must agree. Avoid
		// upgrading the rule when the teacher replaced or removed that lesson.
		if task.ID == archiveTaskID && !matches("courses", live["courses"][archiveCourseID]) {
			continue
		}
		if matches("tasks", live["tasks"][task.ID]) {
			updates.Upserts["tasks"] = append(updates.Upserts["tasks"], task)
		}
	}
	for _, course := range seed.Upserts["courses"] {
		if !matches("tasks", live["tasks"][course.TaskID]) {
			continue
		}
		if old, found := live["courses"][course.ID]; found {
			if !matches("courses", old) {
				continue
			}
		} else {
			// Preserve removals, including a draft occupying a new ID.
			if course.ID != "first-github" && len(fingerprints["courses/"+course.ID]) == 0 {
				continue
			}
			var taken bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM content_records WHERE kind='courses' AND id=?
    UNION ALL SELECT 1 FROM content_drafts WHERE kind='courses' AND id=?)`, course.ID, course.ID).Scan(&taken); err != nil {
				return err
			}
			if taken {
				continue
			}
		}
		updates.Upserts["courses"] = append(updates.Upserts["courses"], course)
	}
	// publish works inside the migration transaction and never reads or clears the teacher's drafts.
	_, err = publish(ctx, tx, version, updates)
	return err
}
