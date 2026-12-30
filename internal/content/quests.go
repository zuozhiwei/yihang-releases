package content

import (
	"context"
	"database/sql"
)

// Upgrade each stock route as a unit. Never resurrect a removed lesson, steal
// a reserved ID or mix unpublished teacher changes into the live release.
func migrateQuests(ctx context.Context, tx *sql.Tx) error {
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
	live, stock := overlay(current, Batch{}), overlay(seed, Batch{})
	updates := emptyBatch(version, version)
	for _, stage := range []string{"computer", "web"} {
		anchors := []string{"file-workspace", "archive-exercise"}
		if stage == "web" {
			anchors = []string{"html-profile", "css-layout", "js-form"}
		}
		var tasks, courses []Record
		compatible := true
		for i, id := range anchors {
			task, guide := live["tasks"][id], stock["tasks"][id]
			if task.StageID != stage || task.Kind != guide.Kind || (task.Order != i+1 && task.Order != guide.Order) {
				compatible = false
				break
			}
			var pending bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM content_drafts WHERE kind='tasks' AND id=?)", id).Scan(&pending); err != nil {
				return err
			}
			if pending {
				compatible = false
				break
			}
			task.Order = guide.Order
			tasks = append(tasks, task)
		}
		if !compatible {
			continue
		}
		for _, task := range current.Upserts["tasks"] {
			if task.StageID == stage && (stock["tasks"][task.ID].StageID != stage || task.Kind == "micro") {
				compatible = false
			}
		}
		if !compatible {
			continue
		}
		for _, task := range seed.Upserts["tasks"] {
			if task.StageID != stage || task.Kind != "micro" {
				continue
			}
			course := stock["courses"][task.ID+"-lesson"]
			var taken bool
			if err := tx.QueryRowContext(ctx, `WITH occupied AS (
      SELECT kind,id FROM content_records UNION ALL SELECT kind,id FROM content_drafts
    ) SELECT EXISTS(SELECT 1 FROM occupied WHERE
       (kind IN ('tasks','projects') AND id=?) OR (kind='courses' AND id=?))`, task.ID, course.ID).Scan(&taken); err != nil {
				return err
			}
			if taken || course.TaskID != task.ID {
				compatible = false
				break
			}
			tasks = append(tasks, task)
			courses = append(courses, course)
		}
		if compatible && len(courses) > 0 {
			updates.Upserts["tasks"] = append(updates.Upserts["tasks"], tasks...)
			updates.Upserts["courses"] = append(updates.Upserts["courses"], courses...)
		}
	}
	_, err = publish(ctx, tx, version, updates)
	return err
}
