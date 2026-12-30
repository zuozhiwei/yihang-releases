package main

import (
	"encoding/json"

	"allstack/internal/content"
)

// Only award automatic points after verification of the submitted revision.
func automaticPoints(task content.Record) int {
	if task.Evaluation == "auto" {
		return 100
	}
	if task.Evaluation == "manual" && requiresCheck(task) {
		return 60
	}
	return 0
}

// Zero is a score. A missing field means the reviewer hasn't rated it.
type reviewScores struct {
	Functionality *int `json:"functionality,omitempty"`
	Quality       *int `json:"quality,omitempty"`
	Standards     *int `json:"standards,omitempty"`
	Understanding *int `json:"understanding,omitempty"`
}

type assignmentGrade struct {
	Automatic int `json:"automatic"`
	reviewScores
	Total *int `json:"total,omitempty"`
}

func (g *assignmentGrade) addScores(scores reviewScores) error {
	valid := func(n *int, max int) bool { return n != nil && *n >= 0 && *n <= max }
	total := g.Automatic
	switch g.Automatic {
	case 0:
		if !valid(scores.Functionality, 60) {
			return bad("请为功能正确性填写 0 到 60 的整数。")
		}
		total += *scores.Functionality
	case 60:
		if scores.Functionality != nil {
			return bad("功能正确性已由系统评分，不能重复计分。")
		}
	default:
		return bad("当前作品无需人工评分。")
	}
	if !valid(scores.Quality, 20) || !valid(scores.Standards, 10) || !valid(scores.Understanding, 10) {
		return bad("请为代码质量（0–20）、规范与可维护性（0–10）、独立完成与理解（0–10）分别填写整数。")
	}
	total += *scores.Quality + *scores.Standards + *scores.Understanding
	g.reviewScores = scores
	g.Total = &total
	return nil
}

// Derive the total from the server's fixed component and the immutable review.
// Old completed work stays ungraded. Old pending work requires all four scores.
func readGrade(points *int, raw []byte) (*assignmentGrade, error) {
	if points == nil && len(raw) == 0 {
		return nil, nil
	}
	g := &assignmentGrade{}
	if points != nil {
		g.Automatic = *points
		if *points == 100 {
			g.Total = points
		}
	}
	if len(raw) > 0 {
		var scores reviewScores
		if err := json.Unmarshal(raw, &scores); err != nil {
			return nil, err
		}
		if err := g.addScores(scores); err != nil {
			return nil, err
		}
	}
	return g, nil
}
