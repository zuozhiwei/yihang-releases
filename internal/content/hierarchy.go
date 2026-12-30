package content

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
)

// The server publishes the relationship migration without including pending
// drafts. The two projections share generated IDs so draft edits remain edits.
func migrateHierarchy(ctx context.Context, tx *sql.Tx) error {
	version, err := serverVersion(ctx, tx)
	if err != nil {
		return err
	}
	current, err := readPublished(ctx, tx, 0, version)
	if err != nil {
		return err
	}
	drafts, err := readDrafts(ctx, tx, version)
	if err != nil {
		return err
	}
	draftView := overlay(current, drafts).batch(version, version)
	if !needsHierarchyUpgrade(current) && !needsHierarchyUpgrade(draftView) {
		return nil
	}
	ids := newHierarchyIDs(current, drafts)
	if err := reserveHistoricalIDs(ctx, tx, ids); err != nil {
		return err
	}
	published := upgradeHierarchy(current, ids)
	pending := upgradeHierarchy(draftView, ids)
	if _, err := publish(ctx, tx, version, hierarchyChanges(current, published)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM content_drafts`); err != nil {
		return err
	}
	convertedDrafts := hierarchyChanges(published, pending)
	for _, group := range groups {
		for _, record := range convertedDrafts.Upserts[group] {
			if err := saveDraft(ctx, tx, group, record); err != nil {
				return err
			}
		}
		for _, id := range convertedDrafts.DeletedIDs[group] {
			if _, err := tx.ExecContext(ctx, `INSERT INTO content_drafts(kind, id, payload, deleted) VALUES(?, ?, NULL, 1)`, group, id); err != nil {
				return err
			}
		}
	}
	return nil
}

func reserveHistoricalIDs(ctx context.Context, tx *sql.Tx, ids *hierarchyIDs) error {
	rows, err := tx.QueryContext(ctx, `SELECT kind, id FROM content_records WHERE deleted=1`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var group, id string
		if err := rows.Scan(&group, &id); err != nil {
			return err
		}
		ids.reserve(group, id)
	}
	return rows.Err()
}

func needsHierarchyUpgrade(batch Batch) bool {
	for _, course := range batch.Upserts["courses"] {
		if course.TaskID == "" || course.CourseID != "" {
			return true
		}
	}
	for _, group := range []string{"tasks", "projects"} {
		for _, record := range batch.Upserts[group] {
			if record.CourseID != "" {
				return true
			}
		}
	}
	return false
}

type hierarchyIDs struct {
	usedCourses map[string]bool
	usedWork    map[string]bool
	assigned    map[string]string
	primary     map[string]string
}

func newHierarchyIDs(batches ...Batch) *hierarchyIDs {
	ids := &hierarchyIDs{
		usedCourses: make(map[string]bool),
		usedWork:    make(map[string]bool),
		assigned:    make(map[string]string),
		primary:     make(map[string]string),
	}
	for _, batch := range batches {
		for _, group := range groups {
			for _, record := range batch.Upserts[group] {
				ids.reserve(group, record.ID)
			}
			for _, id := range batch.DeletedIDs[group] {
				ids.reserve(group, id)
			}
		}
	}
	return ids
}

func (ids *hierarchyIDs) reserve(group, id string) {
	switch group {
	case "courses":
		ids.usedCourses[id] = true
	case "tasks", "projects":
		ids.usedWork[id] = true
	}
}

func (ids *hierarchyIDs) claim(group, key, preferred string) string {
	key = group + "/" + key
	if assigned := ids.assigned[key]; assigned != "" {
		return assigned
	}
	used := ids.usedCourses
	if group == "tasks" {
		used = ids.usedWork
	}
	id := preferred
	for attempt := 0; !stableID.MatchString(id) || used[id]; attempt++ {
		digest := sha256.Sum256([]byte(fmt.Sprintf("%s/%d", key, attempt)))
		id = fmt.Sprintf("migrated-%x", digest[:10])
	}
	used[id] = true
	ids.assigned[key] = id
	return id
}

func upgradeHierarchy(source Batch, ids *hierarchyIDs) Batch {
	index := overlay(source, Batch{})
	tasksByStage := make(map[string][]Record)
	tasksByCourse := make(map[string][]Record)
	movedTutorial := make(map[string]bool)
	for _, task := range sortedRecords(index["tasks"]) {
		tasksByStage[task.StageID] = append(tasksByStage[task.StageID], task)
		if task.CourseID == "" {
			continue
		}
		if course, ok := index["courses"][task.CourseID]; ok && course.StageID == task.StageID {
			tasksByCourse[task.CourseID] = append(tasksByCourse[task.CourseID], task)
		}
		updated := task
		updated.CourseID = ""
		if hasTutorialMaterial(task) {
			id := ids.claim("courses", "tutorial/"+task.ID, task.ID+"-lesson")
			index["courses"][id] = Record{
				ID: id, StageID: task.StageID, TaskID: task.ID, Title: task.Title,
				Order: 1, Summary: task.Goal, Markdown: task.Markdown,
				Videos: task.Videos, Resources: task.Resources,
			}
			updated.Markdown, updated.Videos, updated.Resources = "", nil, nil
			movedTutorial[task.ID] = true
		}
		index["tasks"][task.ID] = updated
	}
	for _, course := range sortedRecords(index["courses"]) {
		course.CourseID = ""
		if course.TaskID != "" {
			index["courses"][course.ID] = course
			continue
		}
		parents := tasksByCourse[course.ID]
		if len(parents) == 0 {
			if tasks := tasksByStage[course.StageID]; len(tasks) > 0 {
				parents = tasks[:1]
			} else {
				id := ids.claim("tasks", "orphan/"+course.StageID, course.StageID+"-course-intro")
				intro := Record{
					ID: id, StageID: course.StageID, Title: "课程导读", Kind: "manual",
					Summary: "阅读本阶段已有课程。", Evaluation: "manual", AIPolicy: "restricted",
				}
				index["tasks"][id] = intro
				parents = []Record{intro}
				tasksByStage[course.StageID] = parents
			}
		}
		primary := parents[0]
		for _, candidate := range parents {
			if candidate.ID == ids.primary[course.ID] {
				primary = candidate
				break
			}
		}
		ids.primary[course.ID] = primary.ID
		course.TaskID = primary.ID
		if !hasTutorialMaterial(course) && movedTutorial[course.TaskID] && course.Order < 2 {
			course.Order = 2
		}
		index["courses"][course.ID] = course
		for _, parent := range parents {
			if parent.ID == primary.ID {
				continue
			}
			if !hasTutorialMaterial(course) && movedTutorial[parent.ID] {
				continue
			}
			inherited := course
			inherited.ID = ids.claim("courses", "shared/"+course.ID+"/"+parent.ID, course.ID+"-"+parent.ID)
			inherited.TaskID = parent.ID
			index["courses"][inherited.ID] = inherited
		}
	}
	for id, project := range index["projects"] {
		project.CourseID = ""
		index["projects"][id] = project
	}
	return index.batch(source.FromVersion, source.ToVersion)
}

func hasTutorialMaterial(record Record) bool {
	return record.Markdown != "" || len(record.Videos) > 0 || len(record.Resources) > 0
}

func hierarchyChanges(before, after Batch) Batch {
	old, next := overlay(before, Batch{}), overlay(after, Batch{})
	batch := emptyBatch(before.ToVersion, after.ToVersion)
	for _, group := range groups {
		for _, record := range sortedRecords(next[group]) {
			if previous, exist := old[group][record.ID]; !exist || !sameJSON(previous.draft(), record.draft()) {
				batch.Upserts[group] = append(batch.Upserts[group], record)
			}
		}
		for _, record := range sortedRecords(old[group]) {
			if _, exist := next[group][record.ID]; !exist {
				batch.DeletedIDs[group] = append(batch.DeletedIDs[group], record.ID)
			}
		}
	}
	return batch
}
