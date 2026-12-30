package content

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	_ "embed"
	"io"
	"slices"
)

// Freeze the last catalog used by migrations 3–8. In particular they must
// never move first-github to a parent that does not exist until migration 9.
//
//go:embed migrations/008_catalog.json.gz
var legacyCatalog []byte

func readLegacySeed() (Batch, error) {
	reader, err := gzip.NewReader(bytes.NewReader(legacyCatalog))
	if err != nil {
		return Batch{}, err
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		return Batch{}, err
	}
	return parseRecords(data)
}

// Compare the published route with its old built-in version. Carry over
// teacher rewards, but do not overwrite custom lesson text or reorder a
// modified route. The two introductory stages share a moving lesson.
func migrateLearningPath(ctx context.Context, tx *sql.Tx) error {
	version, err := serverVersion(ctx, tx)
	if err != nil || version == 0 {
		return err
	}
	current, err := readPublished(ctx, tx, 0, version)
	if err != nil {
		return err
	}
	before, err := readLegacySeed()
	if err != nil {
		return err
	}
	seed, err := readSeed()
	if err != nil {
		return err
	}
	live, old := overlay(current, Batch{}), overlay(before, Batch{})
	changes := emptyBatch(version, version)
	// A newly introduced ID may already be reserved by a teacher or belong
	// to an unpublished record. Both work kinds share one ID namespace.
	reserved := map[string]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT kind,id FROM content_records UNION SELECT kind,id FROM content_drafts`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, id string
		if err := rows.Scan(&kind, &id); err != nil {
			return err
		}
		reserved[kind+"/"+id] = true
		if kind == "projects" {
			reserved["tasks/"+id] = true
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, stages := range [][]string{{"computer", "web"}, {"java"}, {"data"}, {"vue"}, {"spring"}, {"system"}, {"deploy"}} {
		if !stockRoute(stages, old, live) {
			continue
		}
		add := emptyBatch(version, version)
		compatible := true
		for _, group := range []string{"tasks", "courses"} {
			for _, next := range seed.Upserts[group] {
				if !slices.Contains(stages, next.StageID) {
					continue
				}
				if _, wasStock := old[group][next.ID]; wasStock {
					prior := live[group][next.ID]
					next.XP, next.TutorialXP = prior.XP, prior.TutorialXP
				} else if reserved[group+"/"+next.ID] {
					compatible = false
					break
				}
				add.Upserts[group] = append(add.Upserts[group], next)
			}
		}
		if !compatible {
			continue
		}
		for group, records := range add.Upserts {
			changes.Upserts[group] = append(changes.Upserts[group], records...)
		}
		for _, next := range seed.Upserts["stages"] {
			if slices.Contains(stages, next.ID) && sameJSON(live["stages"][next.ID], old["stages"][next.ID]) {
				changes.Upserts["stages"] = append(changes.Upserts["stages"], next)
			}
		}
	}
	for _, next := range seed.Upserts["projects"] {
		previous, exists := live["projects"][next.ID]
		original, wasStock := old["projects"][next.ID]
		if exists && wasStock && sameJSON(previous.draft(), original) {
			changes.Upserts["projects"] = append(changes.Upserts["projects"], next)
		}
	}
	_, err = publish(ctx, tx, version, changes)
	return err
}

func stockRoute(stages []string, old, live catalogGraph) bool {
	for _, group := range []string{"tasks", "courses"} {
		for id, original := range old[group] {
			if !slices.Contains(stages, original.StageID) {
				continue
			}
			now := live[group][id].draft()
			original.XP, original.TutorialXP = now.XP, now.TutorialXP
			if !sameJSON(original, now) {
				return false
			}
		}
		for id, current := range live[group] {
			if slices.Contains(stages, current.StageID) && old[group][id].StageID != current.StageID {
				return false
			}
		}
	}
	return true
}
