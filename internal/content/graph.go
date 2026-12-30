package content

import (
	"fmt"
	"sort"
)

type catalogGraph map[string]map[string]Record

func overlay(current, changes Batch) catalogGraph {
	index := make(catalogGraph)
	for _, group := range groups {
		records := make(map[string]Record)
		for _, record := range current.Upserts[group] {
			records[record.ID] = record
		}
		for _, id := range changes.DeletedIDs[group] {
			delete(records, id)
		}
		for _, record := range changes.Upserts[group] {
			records[record.ID] = record
		}
		index[group] = records
	}
	return index
}

func validateGraph(current, changes Batch) error {
	return overlay(current, changes).validate()
}

func (index catalogGraph) validate() error {
	for _, group := range []string{"courses", "tasks", "projects"} {
		for id, record := range index[group] {
			if _, ok := index["stages"][record.StageID]; !ok {
				return fmt.Errorf("%w：%s/%s 引用未发布的阶段 %s", ErrBadRecord, group, id, record.StageID)
			}
			if group == "courses" {
				task, ok := index["tasks"][record.TaskID]
				if !ok || task.StageID != record.StageID {
					return fmt.Errorf("%w：课程 %s 须关联同一阶段下已发布的关卡 %s", ErrBadRecord, id, record.TaskID)
				}
			}
			if record.CourseID != "" {
				return fmt.Errorf("%w：%s/%s 使用了旧的 courseId 关联", ErrBadRecord, group, id)
			}
			if record.ProjectID != "" {
				if _, ok := index["projects"][record.ProjectID]; !ok {
					return fmt.Errorf("%w：%s/%s 引用未发布的项目 %s", ErrBadRecord, group, id, record.ProjectID)
				}
			}
		}
	}
	for id, project := range index["projects"] {
		if _, ok := index["tasks"][id]; ok {
			return fmt.Errorf("%w：项目与关卡编号 %s 重复", ErrBadRecord, id)
		}
		for _, milestone := range project.Milestones {
			for _, taskID := range milestone.TaskIDs {
				if _, ok := index["tasks"][taskID]; !ok {
					return fmt.Errorf("%w：项目 %s 的里程碑引用未发布的关卡 %s", ErrBadRecord, id, taskID)
				}
			}
		}
	}
	return nil
}

func sortedRecords(records map[string]Record) []Record {
	list := make([]Record, 0, len(records))
	for _, record := range records {
		list = append(list, record)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Order != list[j].Order {
			return list[i].Order < list[j].Order
		}
		return list[i].ID < list[j].ID
	})
	return list
}

func (index catalogGraph) batch(from, to int64) Batch {
	result := emptyBatch(from, to)
	for _, group := range groups {
		if records := sortedRecords(index[group]); len(records) > 0 {
			result.Upserts[group] = records
		}
	}
	return result
}

func (index catalogGraph) tutorials() map[string][]TutorialSnapshot {
	tutorials := make(map[string][]TutorialSnapshot)
	for _, course := range sortedRecords(index["courses"]) {
		tutorials[course.TaskID] = append(tutorials[course.TaskID], TutorialSnapshot{
			ID:        course.ID,
			Title:     course.Title,
			Summary:   course.Summary,
			Markdown:  course.Markdown,
			Videos:    course.Videos,
			Resources: course.Resources,
		})
	}
	return tutorials
}
