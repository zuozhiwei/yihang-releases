package main

import (
	"database/sql"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

type jobMatchInput struct {
	candidateIDs   []string       // server-only restriction when rechecking an invitation
	Title          string         `json:"title"`
	Description    string         `json:"description"`
	ProjectID      string         `json:"projectId"`
	Milestones     []jobMilestone `json:"milestones"`
	OrganizationID string         `json:"organizationId"`
	TeamSize       *int           `json:"teamSize"`
}
type jobMatchResult struct {
	PoolCount    int                   `json:"poolCount"`
	MatchedCount int                   `json:"matchedCount"`
	TeamSize     int                   `json:"teamSize"`
	Requirements []jobMatchRequirement `json:"requirements"`
	Leader       *jobMatchCandidate    `json:"leader"`
	Members      []jobMatchCandidate   `json:"members"`
	Alternatives []jobMatchCandidate   `json:"alternatives"`
	ReadyGroup   *growthOrg            `json:"readyGroup,omitempty"`
}
type jobMatchRequirement struct {
	Title         string   `json:"title"`
	Source        string   `json:"source"`
	Skills        []string `json:"skills"`
	MissingSkills []string `json:"missingSkills"`
}
type jobMatchCandidate struct {
	UserID            string          `json:"userId"`
	Username          string          `json:"username"`
	Skills            []string        `json:"skills"`
	Milestones        []int           `json:"milestones"`
	Reasons           []string        `json:"reasons"`
	Evidence          []matchEvidence `json:"evidence"`
	AcceptedCount     int             `json:"acceptedCount"`
	LeaderCount       int             `json:"leaderCount"`
	OnTimeCount       int             `json:"onTimeCount"`
	FollowupCount     int             `json:"followupCount"`
	CollaboratorCount int             `json:"collaboratorCount"`
	ActiveCount       int             `json:"activeCount"`
	CanLead           bool            `json:"canLead"`
}
type matchEvidence struct {
	Kind   string   `json:"kind"`
	Title  string   `json:"title"`
	Detail string   `json:"detail"`
	Skills []string `json:"skills"`
}

// The eight dimensions are the same ones used in formal assessment. These
// patterns suggest requirements only. They never create an ability record.
var skillPatterns = map[string]*regexp.Regexp{
	"frontend":      regexp.MustCompile(`(?i)前端|页面|网页|表单|交互|组件|界面|筛选页|查询页|小程序|\b(front[ -]?end|vue[23]?|react|html5?|css3?|javascript|typescript|ui|wails)\b`),
	"backend":       regexp.MustCompile(`(?i)后端|服务端|接口|鉴权|微服务|\b(back[ -]?end|api|restful|graphql|grpc|spring|gin|go|golang|java|node\.?js|django|flask|fastapi)\b`),
	"database":      regexp.MustCompile(`(?i)数据库|数据表|建表|索引优化|表结构|数据迁移|事务隔离|\b(sql|mysql|sqlite|postgres(ql)?|mongodb|redis)\b`),
	"deployment":    regexp.MustCompile(`(?i)部署|运维|监控告警|上线|容器化|持续集成|流水线|\b(docker|linux|k8s|nginx|kubernetes|devops|ci/cd)\b`),
	"testing":       regexp.MustCompile(`(?i)测试|单测|回归验证|质量保障|断言|自动化用例|\b(testing|e2e|playwright|junit|pytest|vitest|qa)\b`),
	"design":        regexp.MustCompile(`(?i)系统设计|架构|技术方案|接口设计|数据建模|领域模型|模块设计|\b(system design|architecture)\b`),
	"communication": regexp.MustCompile(`(?i)需求分析|需求澄清|澄清需求|需求确认|需求沟通|用户访谈|需求文档|客户沟通|客户对接|\bcommunication\b`),
	"coordination":  regexp.MustCompile(`(?i)统筹|排期|分工|带队|任务拆解|项目管理|进度跟踪|团队协调|\bcoordination\b`),
}

func detectJobSkills(text string) []string {
	out := []string{}
	for _, k := range dimensions {
		if skillPatterns[k].MatchString(text) {
			out = append(out, k)
		}
	}
	return out
}

func (in jobMatchInput) requirements() []jobMatchRequirement {
	fallback := detectJobSkills(in.Title + " " + in.Description)
	out := make([]jobMatchRequirement, len(in.Milestones))
	for i, m := range in.Milestones {
		skills, source := m.Skills, "manual"
		if len(skills) == 0 {
			skills, source = detectJobSkills(m.Title+" "+m.Criteria), "milestone"
		}
		if len(skills) == 0 {
			skills, source = fallback, "task"
		}
		if len(skills) == 0 {
			source = "unknown"
		}
		out[i] = jobMatchRequirement{Title: m.Title, Source: source, Skills: skills, MissingSkills: []string{}}
	}
	return out
}

func (a *app) matchOrganizations(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role != "admin" && u.Role != "mentor" {
		return denied()
	}
	items, err := readRows(r.Context(), a.db, `SELECT id,title,kind FROM organizations WHERE ?='admin' OR owner_id=? ORDER BY kind,title,id`,
		func(rows *sql.Rows) (growthOrg, error) {
			var o growthOrg
			err := rows.Scan(&o.ID, &o.Title, &o.Kind)
			return o, err
		}, u.Role, u.ID)
	if err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"items": items})
}

func (a *app) matchJob(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role != "admin" && u.Role != "mentor" {
		return denied()
	}
	var in jobMatchInput
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if err := validateJobMilestones(in.Milestones); err != nil {
		return err
	}
	if utf8.RuneCountInString(in.Title) > 80 || utf8.RuneCountInString(in.Description) > 3000 ||
		strings.ContainsRune(in.Title+in.Description, 0) || len(in.OrganizationID) > 256 || len(in.ProjectID) > 256 {
		return bad("请检查任务标题、交付范围、组织和关联项目。")
	}
	result := jobMatchResult{TeamSize: 3, Members: []jobMatchCandidate{}, Alternatives: []jobMatchCandidate{}}
	if in.TeamSize != nil {
		result.TeamSize = *in.TeamSize
	}
	if result.TeamSize < 2 || result.TeamSize > 30 {
		return bad("组队人数须为 2 至 30 人，包含组长。")
	}
	result.Requirements = in.requirements()
	ctx := r.Context()
	var pool []*matchStudent
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		if in.ProjectID != "" {
			p, err := snapshot(ctx, tx, in.ProjectID, 0)
			if err != nil {
				return err
			}
			if p.Kind != "practice" && p.Kind != "rating" {
				return bad("仅可关联已发布的项目。")
			}
		}
		var err error
		pool, err = loadMatchPool(ctx, tx, u, in, result.Requirements)
		return err
	})
	if err != nil {
		return err
	}
	result.recommend(pool)
	return respond(w, 200, result)
}
