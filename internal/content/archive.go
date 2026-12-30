package content

import (
	"context"
	"database/sql"
	_ "embed"
)

const (
	archiveTaskID   = "archive-exercise"
	archiveCourseID = "archive-exercise-lesson"
)

//go:embed migrations/007_archive.json
var priorArchive []byte

func migrateArchive(ctx context.Context, tx *sql.Tx) error {
	return refreshMaterials(ctx, tx, priorArchive)
}

// Use the regular publication path for the new assessment. The prior task
// and rule versions stay available to reviews, and the new snapshot includes
// the updated lesson as well as any other materials added by the teacher.
func publishArchive(ctx context.Context, tx *sql.Tx, version int64, current Batch, task, lesson, stock Record) (int, error) {
	if task.Evaluation != "manual" || stock.Evaluation != "auto" || lesson.TaskID != task.ID {
		return 0, nil
	}
	task.Rule, task.Evaluation = stock.Rule, stock.Evaluation
	next := overlay(current, Batch{})
	next["courses"][lesson.ID] = lesson
	tutorials := next.tutorials()[task.ID]
	_, changed, err := publishRecord(ctx, tx, "courses", lesson, version, false, nil)
	if err != nil {
		return 0, err
	}
	if _, _, err := publishRecord(ctx, tx, "tasks", task, version, changed, tutorials); err != nil {
		return 0, err
	}
	if changed {
		return 2, nil
	}
	return 1, nil
}
