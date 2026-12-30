package content

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"slices"
)

//go:embed migrations/008_automated.json
var beforeAutomation []byte

// Earlier releases may jump straight to the migration 8 catalog. Keep assessment rules
// and all stock lessons of a task together, even on those upgrade paths.
func automationFingerprints() (map[string][]string, error) {
	var known map[string][]string
	for _, batch := range [][]byte{beforeAutomation, priorSteps, priorWording} {
		var m map[string][]string
		if err := json.Unmarshal(batch, &m); err != nil {
			return nil, err
		}
		if known == nil {
			known = m
			continue
		}
		for id, version := range m {
			if _, ok := known[id]; ok {
				known[id] = append(known[id], version...)
			}
		}
	}
	return known, nil
}

func migrateAutomated(ctx context.Context, tx *sql.Tx) error {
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
	known, err := automationFingerprints()
	if err != nil {
		return err
	}
	live := overlay(current, Batch{})
	changes := emptyBatch(version, version)
	stockRecord := func(group string, next Record) (Record, bool, error) {
		old, ok := live[group][next.ID]
		if !ok {
			return Record{}, false, nil
		}
		fp, err := wordingFingerprint(old)
		if err != nil {
			return Record{}, false, err
		}
		if !slices.Contains(known[group+"/"+next.ID], fp) && !sameJSON(old.draft(), next.draft()) {
			return Record{}, false, nil
		}
		next.Order, next.XP, next.TutorialXP = old.Order, old.XP, old.TutorialXP
		return next, true, nil
	}
	for _, task := range seed.Upserts["tasks"] {
		if known["tasks/"+task.ID] == nil {
			continue
		}
		next, ok, err := stockRecord("tasks", task)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		var lessons []Record
		for _, course := range seed.Upserts["courses"] {
			if course.TaskID != task.ID {
				continue
			}
			c, match, err := stockRecord("courses", course)
			if err != nil {
				return err
			}
			if !match {
				ok = false
				break
			}
			lessons = append(lessons, c)
		}
		if !ok {
			continue
		}
		changes.Upserts["tasks"] = append(changes.Upserts["tasks"], next)
		changes.Upserts["courses"] = append(changes.Upserts["courses"], lessons...)
	}
	_, err = publish(ctx, tx, version, changes)
	return err
}
