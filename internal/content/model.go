package content

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"allstack/internal/javacheck"
	"allstack/internal/zipcheck"
)

const SchemaVersion = 2

var (
	ErrVersion   = errors.New("课程版本不匹配")
	ErrBadRecord = errors.New("课程配置无效")
	ErrNotFound  = errors.New("未找到课程记录")
)

var groups = []string{"stages", "courses", "tasks", "projects"}
var stableID = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,95}$`)

type Link struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

type Milestone struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	TaskIDs     []string `json:"taskIds,omitempty"`
}

type Dimension struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	MaxLevel int      `json:"maxLevel"`
	Levels   []string `json:"levels"`
	Criteria []string `json:"criteria"`
	Required []string `json:"required"`
}

// TutorialSnapshot records the learning materials visible with a task version.
type TutorialSnapshot struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Summary   string `json:"summary,omitempty"`
	Markdown  string `json:"markdown,omitempty"`
	Videos    []Link `json:"videos,omitempty"`
	Resources []Link `json:"resources,omitempty"`
}

type Record struct {
	ID             string             `json:"id"`
	Title          string             `json:"title"`
	StageID        string             `json:"stageId,omitempty"`
	TaskID         string             `json:"taskId,omitempty"`
	CourseID       string             `json:"courseId,omitempty"`
	ProjectID      string             `json:"projectId,omitempty"`
	Kind           string             `json:"kind,omitempty"`
	InputType      string             `json:"inputType,omitempty"`
	DatabaseDriver string             `json:"databaseDriver,omitempty"`
	Summary        string             `json:"summary,omitempty"`
	Goal           string             `json:"goal,omitempty"`
	Markdown       string             `json:"markdown,omitempty"`
	Directory      string             `json:"directory,omitempty"`
	Evaluation     string             `json:"evaluation,omitempty"`
	AIPolicy       string             `json:"aiPolicy,omitempty"`
	AIScope        string             `json:"aiScope,omitempty"`
	Contract       string             `json:"contract,omitempty"`
	Order          int                `json:"order"`
	XP             int                `json:"xp,omitempty"`
	TutorialXP     int                `json:"tutorialXp,omitempty"`
	Prerequisites  []string           `json:"prerequisites,omitempty"`
	Requirements   []string           `json:"requirements,omitempty"`
	Deliverables   []string           `json:"deliverables,omitempty"`
	Standards      []string           `json:"standards,omitempty"`
	CommonErrors   []string           `json:"commonErrors,omitempty"`
	Skills         []string           `json:"skills,omitempty"`
	Videos         []Link             `json:"videos,omitempty"`
	Resources      []Link             `json:"resources,omitempty"`
	Milestones     []Milestone        `json:"milestones,omitempty"`
	Rule           json.RawMessage    `json:"rule,omitempty"`
	Rubric         []Dimension        `json:"rubric,omitempty"`
	TaskVersion    int64              `json:"taskVersion,omitempty"`
	RuleVersion    int64              `json:"ruleVersion,omitempty"`
	RubricVersion  int64              `json:"rubricVersion,omitempty"`
	Quiz           []MicroQuestion    `json:"quiz,omitempty"`
	Tutorials      []TutorialSnapshot `json:"tutorials,omitempty"`
}

type Batch struct {
	SchemaVersion int                 `json:"schemaVersion"`
	FromVersion   int64               `json:"fromVersion"`
	ToVersion     int64               `json:"toVersion"`
	Upserts       map[string][]Record `json:"upserts"`
	DeletedIDs    map[string][]string `json:"deletedIds"`
}

func emptyBatch(from, to int64) Batch {
	return Batch{
		SchemaVersion: SchemaVersion,
		FromVersion:   from,
		ToVersion:     to,
		Upserts:       make(map[string][]Record),
		DeletedIDs:    make(map[string][]string),
	}
}

func historyGroup(group string) bool {
	return group == "tasks" || group == "projects"
}

func validGroup(group string) bool {
	for _, candidate := range groups {
		if group == candidate {
			return true
		}
	}
	return false
}

func (r Record) validate(group string) error {
	return r.validateFor(group, false)
}
func (r Record) validateFor(group string, public bool) error {
	if !validGroup(group) || !stableID.MatchString(r.ID) || strings.TrimSpace(r.Title) == "" ||
		len(r.Title) > 300 || len(r.Markdown) > 128*1024 || len(r.Rule) > 64*1024 ||
		r.XP < 0 || r.XP > 1000 || r.TutorialXP < 0 || r.TutorialXP > 1000 || r.Order < 0 {
		return fmt.Errorf("%w：%s/%s", ErrBadRecord, group, r.ID)
	}
	if group == "courses" {
		if !stableID.MatchString(r.StageID) || !stableID.MatchString(r.TaskID) {
			return fmt.Errorf("%w：课程必须关联所属关卡及其学习阶段", ErrBadRecord)
		}
	} else if r.TaskID != "" {
		return fmt.Errorf("%w：只有课程可隶属于关卡", ErrBadRecord)
	}
	if r.CourseID != "" {
		return fmt.Errorf("%w：请用课程的 taskId 关联关卡", ErrBadRecord)
	}
	if r.Kind == "micro" || r.Evaluation == "micro" || len(r.Quiz) > 0 {
		if err := r.validateQuiz(group, public); err != nil {
			return err
		}
	}
	if historyGroup(group) {
		if !stableID.MatchString(r.StageID) {
			return fmt.Errorf("%w：关卡和项目须关联学习阶段", ErrBadRecord)
		}
		switch r.Evaluation {
		case "auto", "manual", "rating", "micro":
		case "local":
			if group != "tasks" {
				return fmt.Errorf("%w：本地实操只适用于学习关卡", ErrBadRecord)
			}
			switch r.Kind {
			case "file", "web", "http", "database":
			default:
				return fmt.Errorf("%w：本地实操须选择文件、网页、接口或数据库", ErrBadRecord)
			}
			if r.InputType != "" && r.InputType != r.Kind {
				return fmt.Errorf("%w：本地实操输入须与关卡类型一致", ErrBadRecord)
			}
		default:
			return fmt.Errorf("%w：未知验收方式", ErrBadRecord)
		}
		if r.Evaluation == "rating" && (group != "projects" || r.Kind != "rating" || len(r.Rubric) == 0) {
			return fmt.Errorf("%w：专项评级项目需要独立评分标准", ErrBadRecord)
		}
		if r.Kind == "rating" && r.Evaluation != "rating" {
			return fmt.Errorf("%w：专项评级项目的完成方式必须选择多人独立评级", ErrBadRecord)
		}
		if r.Kind != "micro" && r.AIPolicy != "restricted" && r.AIPolicy != "encouraged" {
			return fmt.Errorf("%w：请设置 AI 政策", ErrBadRecord)
		}
		if r.Directory != "" && r.Directory != "." {
			for _, part := range strings.Split(r.Directory, "/") {
				if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\\:\x00") {
					return fmt.Errorf("%w：作品目录须使用规范化的仓库相对路径", ErrBadRecord)
				}
			}
		}
	}
	if err := r.validateRules(); err != nil {
		return err
	}
	if err := r.validateRubric(); err != nil {
		return err
	}
	for _, link := range r.Videos {
		if err := validateLink(link, true); err != nil {
			return err
		}
	}
	for _, link := range r.Resources {
		if err := validateLink(link, false); err != nil {
			return err
		}
	}
	return nil
}

func (r Record) validateRules() error {
	required := r.Evaluation == "auto" || r.Evaluation == "local"
	if len(r.Rule) == 0 && !required {
		return nil
	}
	var rules struct {
		Cases []struct {
			CaseID string `json:"caseId"`
			Type   string `json:"type"`
		} `json:"cases"`
	}
	if json.Unmarshal(r.Rule, &rules) != nil || (required && len(rules.Cases) == 0) {
		return fmt.Errorf("%w：自动验收至少应配置一条规则", ErrBadRecord)
	}
	if len(rules.Cases) > 40 {
		return fmt.Errorf("%w：验收规则最多包含 40 个用例", ErrBadRecord)
	}
	if err := javacheck.ValidateRules(r.Rule); err != nil {
		return fmt.Errorf("%w：%v", ErrBadRecord, err)
	}
	if err := zipcheck.ValidateRules(r.Rule); err != nil {
		return fmt.Errorf("%w：%v", ErrBadRecord, err)
	}
	seen := make(map[string]bool)
	for _, rule := range rules.Cases {
		if !stableID.MatchString(rule.CaseID) || seen[rule.CaseID] {
			return fmt.Errorf("%w：验收用例编号无效或重复", ErrBadRecord)
		}
		seen[rule.CaseID] = true
		switch rule.Type {
		case "file", "http", "browser", "database", "java":
		default:
			return fmt.Errorf("%w：不支持的验收规则类型", ErrBadRecord)
		}
	}
	return nil
}

func (r Record) validateRubric() error {
	seen := make(map[string]bool)
	for _, dimension := range r.Rubric {
		if !stableID.MatchString(dimension.ID) || seen[dimension.ID] || strings.TrimSpace(dimension.Title) == "" ||
			dimension.MaxLevel < 1 || dimension.MaxLevel > 5 || len(dimension.Levels) != 5 ||
			len(dimension.Criteria) == 0 || len(dimension.Required) == 0 {
			return fmt.Errorf("%w：评分维度必须有明确的标准、必达项和五级描述", ErrBadRecord)
		}
		for _, level := range dimension.Levels {
			if strings.TrimSpace(level) == "" {
				return fmt.Errorf("%w：评分等级需要行为描述", ErrBadRecord)
			}
		}
		seen[dimension.ID] = true
	}
	return nil
}

func validateLink(link Link, video bool) error {
	parsed, err := url.Parse(link.URL)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" ||
		parsed.User != nil || strings.TrimSpace(link.Title) == "" {
		return fmt.Errorf("%w：资料链接需要名称和 HTTPS 外链", ErrBadRecord)
	}
	if video && parsed.Hostname() != "www.bilibili.com" && parsed.Hostname() != "bilibili.com" {
		return fmt.Errorf("%w：视频须使用 Bilibili 页面链接", ErrBadRecord)
	}
	return nil
}

func (r Record) draft() Record {
	r.TaskVersion, r.RuleVersion, r.RubricVersion = 0, 0, 0
	r.Tutorials = nil
	return r
}

func sameJSON(a, b any) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return bytes.Equal(left, right)
}

func (r Record) versioned(previous Record) Record {
	r.TaskVersion = previous.TaskVersion + 1
	r.RuleVersion = previous.RuleVersion
	r.RubricVersion = previous.RubricVersion
	if previous.TaskVersion == 0 || !sameJSON(r.Rule, previous.Rule) {
		r.RuleVersion++
	}
	if previous.TaskVersion == 0 || !sameJSON(r.Rubric, previous.Rubric) {
		r.RubricVersion++
	}
	return r
}

type Queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
