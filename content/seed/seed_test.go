package seed

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"
)

func TestStarterLessonsAndCourseOrder(t *testing.T) {
	type record struct {
		ID, StageID, TaskID, Title, Markdown string
		Order                                int
	}
	var data struct{ Tasks, Courses []record }
	if err := json.Unmarshal([]byte(Data), &data); err != nil {
		t.Fatal(err)
	}
	parents := map[string]string{}
	for _, task := range data.Tasks {
		parents[task.ID] = task.StageID
	}
	ids := map[string]bool{}
	positions := map[string]string{}
	byTask := map[string]int{}
	for _, course := range data.Courses {
		if ids[course.ID] || course.ID == "" {
			t.Fatalf("duplicate or empty course ID %q", course.ID)
		}
		ids[course.ID] = true
		if parents[course.TaskID] == "" || parents[course.TaskID] != course.StageID {
			t.Fatalf("invalid parent for %s", course.ID)
		}
		if strings.TrimSpace(course.Title) == "" || strings.TrimSpace(course.Markdown) == "" {
			t.Fatalf("missing lesson body for %s", course.ID)
		}
		key := fmt.Sprintf("%s/%d", course.TaskID, course.Order)
		if positions[key] != "" || course.Order < 1 {
			t.Fatalf("invalid order %s on course %s", key, course.ID)
		}
		positions[key] = course.ID
		byTask[course.TaskID]++
	}
	for task := range parents {
		if byTask[task] == 0 {
			t.Errorf("no lessons for %s", task)
		}
		for i := 1; i <= byTask[task]; i++ {
			if positions[fmt.Sprintf("%s/%d", task, i)] == "" {
				t.Errorf("missing lesson %s/%d", task, i)
			}
		}
	}
	for i, id := range []string{"file-workspace-lesson", "computer-course", "file-workspace-verify"} {
		if positions[fmt.Sprintf("file-workspace/%d", i+1)] != id {
			t.Errorf("missing starter course %s at position %d", id, i+1)
		}
	}
}

// Every chapter builds up to practice with a concrete outcome.
func TestPracticeChapters(t *testing.T) {
	type question struct {
		Type, Prompt, Hint, Explanation string
		Options, Answers                []string
	}
	type task struct {
		ID, StageID, Kind, Evaluation, Directory string
		Order, XP, TutorialXP                    int
		Rule                                     json.RawMessage
		Quiz                                     []question
	}
	var data struct {
		Stages  []struct{ ID string }
		Tasks   []task
		Courses []struct{ ID, TaskID, Markdown string }
	}
	if err := json.Unmarshal([]byte(Data), &data); err != nil {
		t.Fatal(err)
	}
	lessons := map[string]string{}
	for _, course := range data.Courses {
		lessons[course.TaskID] += course.Markdown
		if course.ID == "first-github" && course.TaskID != "web-publish" {
			t.Error("first shared submission must come after JavaScript")
		}
	}
	local := map[string]bool{"file-workspace": true, "archive-exercise": true, "html-profile": true, "css-layout": true, "js-form": true}
	routes := map[string][]task{}
	for _, r := range data.Tasks {
		routes[r.StageID] = append(routes[r.StageID], r)
		if local[r.ID] {
			if r.Evaluation != "local" || len(r.Rule) == 0 || r.Kind == "micro" {
				t.Errorf("local exercise %s must have checks", r.ID)
			}
			delete(local, r.ID)
		}
		if r.Kind != "micro" {
			continue
		}
		if r.Evaluation != "micro" || r.XP != 5 || r.TutorialXP != 0 || len(r.Rule) != 0 || len(r.Quiz) < 2 || len(r.Quiz) > 6 || lessons[r.ID] == "" {
			t.Errorf("invalid exercise %s", r.ID)
		}
		for i, q := range r.Quiz {
			if q.Prompt == "" || q.Hint == "" || q.Explanation == "" || q.Explanation == q.Hint || len(q.Answers) == 0 {
				t.Fatalf("%s question %d lacks feedback or answers", r.ID, i+1)
			}
			if q.Type == "choice" {
				found := false
				for _, opt := range q.Options {
					found = found || opt == q.Answers[0]
				}
				if !found || len(q.Answers) != 1 {
					t.Errorf("%s question %d missing correct option", r.ID, i+1)
				}
			} else if q.Type != "fill" || len(q.Options) > 0 {
				t.Errorf("%s question %d invalid format", r.ID, i+1)
			}
		}
	}
	if len(local) != 0 {
		t.Fatalf("missing local exercises: %v", local)
	}
	for _, stage := range data.Stages {
		route := routes[stage.ID]
		sort.Slice(route, func(i, j int) bool { return route[i].Order < route[j].Order })
		small := 0
		for i, r := range route {
			if r.Order != i+1 {
				t.Fatalf("missing or duplicate order %s/%d", stage.ID, i+1)
			}
			if r.Kind == "micro" {
				small++
				continue
			}
			minimum := 3
			if r.ID == "archive-exercise" {
				minimum = 1
			}
			if small < minimum {
				t.Errorf("%s has only %d preparatory exercises", r.ID, small)
			}
			small = 0
		}
		if len(route) == 0 || small != 0 {
			t.Errorf("%s must end with a practical task", stage.ID)
		}
	}
	web := routes["web"]
	positions := map[string]int{}
	for i, r := range web {
		positions[r.ID] = i
	}
	prev := -1
	for _, id := range []string{"html-profile", "css-layout", "terminal-path", "git-record", "git-diff", "git-restore", "js-input", "js-form", "github-auth", "github-repo", "github-push", "web-publish"} {
		i, ok := positions[id]
		if !ok || i <= prev {
			t.Fatalf("wrong prerequisite order for %s", id)
		}
		prev = i
	}
	last := web[len(web)-1]
	if last.ID != "web-publish" || last.Directory != "js-form" || last.Evaluation != "auto" || string(last.Rule) != string(web[positions["js-form"]].Rule) {
		t.Error("GitHub exercise must verify the same form")
	}
	for _, r := range data.Tasks {
		if r.StageID != "computer" && r.StageID != "web" {
			continue
		}
		raw, _ := json.Marshal(r)
		text := strings.ToLower(string(raw) + lessons[r.ID])
		if r.StageID == "computer" || r.Order <= positions["terminal-path"] {
			if strings.Contains(text, "git") {
				t.Errorf("premature Git in %s", r.ID)
			}
		} else if r.Order <= positions["github-auth"] && strings.Contains(text, "github") {
			t.Errorf("premature GitHub in %s", r.ID)
		}
	}
}
