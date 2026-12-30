package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type jobMilestone struct {
	Title    string   `json:"title"`
	Criteria string   `json:"criteria"`
	Skills   []string `json:"skills,omitempty"`
}

type jobTerms struct {
	Title       string         `json:"title"`
	Description string         `json:"description"`
	DueAt       string         `json:"dueAt"`
	BudgetFen   *int64         `json:"budgetFen"`
	Milestones  []jobMilestone `json:"milestones"`
	ProjectID   string         `json:"projectId,omitempty"`
}

type jobSummary struct {
	Recruiting bool `json:"recruiting,omitempty"`
	jobTerms
	ID               string         `json:"id"`
	PublisherID      string         `json:"publisherId"`
	PublisherName    string         `json:"publisherName"`
	ProjectTitle     string         `json:"projectTitle,omitempty"`
	Status           string         `json:"status"`
	Revision         int            `json:"revision"`
	GroupID          string         `json:"groupId,omitempty"`
	GroupName        string         `json:"groupName,omitempty"`
	LeaderID         string         `json:"leaderId,omitempty"`
	LeaderName       string         `json:"leaderName,omitempty"`
	CreatedAt        string         `json:"createdAt"`
	UpdatedAt        string         `json:"updatedAt"`
	DeliveryCount    int            `json:"deliveryCount"`
	ParticipantCount int            `json:"participantCount"`
	ConfirmedCount   int            `json:"confirmedCount"`
	ContributedCount int            `json:"contributedCount"`
	Settlement       *jobSettlement `json:"settlement,omitempty"`
	cycle            int
}

type jobDuty struct {
	UserID     string `json:"userId"`
	Duty       string `json:"duty"`
	Milestones []*int `json:"milestones"`
	ShareFen   *int64 `json:"shareFen"`
}
type jobEvidence struct {
	Summary string `json:"summary"`
	URL     string `json:"url"`
}
type contribution struct {
	jobEvidence
	CreatedAt string `json:"createdAt"`
}
type jobMember struct {
	jobDuty
	Username     string        `json:"username"`
	ConfirmedAt  string        `json:"confirmedAt,omitempty"`
	Contribution *contribution `json:"contribution,omitempty"`
}
type deliveryInput struct {
	CommitURL string `json:"commitUrl"`
	Summary   string `json:"summary"`
	TestNotes string `json:"testNotes"`
}
type jobDelivery struct {
	deliveryInput
	Repository   string      `json:"repository"`
	RepositoryID int64       `json:"repositoryId"`
	CommitSHA    string      `json:"commitSha"`
	Version      int         `json:"version"`
	LeaderID     string      `json:"leaderId"`
	LeaderName   string      `json:"leaderName"`
	CreatedAt    string      `json:"createdAt"`
	Members      []jobMember `json:"members"`
	Review       *jobReview  `json:"review,omitempty"`
}
type jobCheck struct {
	Passed   *bool  `json:"passed"`
	Feedback string `json:"feedback"`
}
type reviewInput struct {
	Checks   []jobCheck `json:"checks"`
	Feedback string     `json:"feedback"`
	Verified bool       `json:"verified"`
}
type jobReview struct {
	reviewInput
	Decision     string `json:"decision"`
	ReviewerName string `json:"reviewerName"`
	CreatedAt    string `json:"createdAt"`
}
type jobEvent struct {
	Kind      string `json:"kind"`
	Username  string `json:"username"`
	Message   string `json:"message"`
	CreatedAt string `json:"createdAt"`
}
type teamJob struct {
	Recruitment *jobRecruitment `json:"recruitment,omitempty"`
	jobSummary
	Payouts    []jobPayout   `json:"payouts"`
	Members    []jobMember   `json:"members"`
	Deliveries []jobDelivery `json:"deliveries"`
	Events     []jobEvent    `json:"events"`
	Actions    []string      `json:"actions"`
}

func (a *app) jobRoutes(m *http.ServeMux) {
	route(m, "GET /api/job-matching/organizations", a.secured(a.matchOrganizations))
	route(m, "POST /api/job-matching", a.actorLimited("job_matching", 30, a.matchJob))
	route(m, "GET /api/jobs", a.secured(a.listJobs))
	route(m, "GET /api/jobs/{id}", a.secured(a.getJob))
	route(m, "POST /api/jobs", a.actorLimited("publish_job", 20, a.createJob))
	route(m, "POST /api/jobs/{id}/{action}", a.actorLimited("job_action", 90, a.changeJob))
}

func jobTime() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }
func jobText(s *string, max int) bool {
	*s = strings.TrimSpace(*s)
	return *s != "" && utf8.RuneCountInString(*s) <= max && !strings.ContainsRune(*s, 0)
}

func (t *jobTerms) validate() error {
	if !jobText(&t.Title, 80) || !jobText(&t.Description, 3000) {
		return bad("请填写任务标题和交付范围，分别不超过 80 和 3000 字。")
	}
	if t.BudgetFen == nil || *t.BudgetFen < 0 || *t.BudgetFen > 100000000 {
		return bad("预算应在 0 至 100 万元之间。")
	}
	due, err := time.Parse(time.RFC3339, t.DueAt)
	if err != nil || !due.After(time.Now()) {
		return bad("请填写未来的截止时间。")
	}
	t.DueAt = due.UTC().Format(time.RFC3339Nano)
	return validateJobMilestones(t.Milestones)
}

func validateJobMilestones(items []jobMilestone) error {
	if len(items) < 1 || len(items) > 8 {
		return bad("请设置 1 至 8 个里程碑。")
	}
	for i := range items {
		m := &items[i]
		if !jobText(&m.Title, 80) || !jobText(&m.Criteria, 1000) {
			return bad(fmt.Sprintf("请检查第 %d 项的标题和验收标准。", i+1))
		}
		for k, skill := range m.Skills {
			if !slices.Contains(dimensions, skill) || slices.Contains(m.Skills[:k], skill) {
				return bad(fmt.Sprintf("第 %d 项的能力要求未知或重复。", i+1))
			}
		}
	}
	return nil
}

func (a *app) createJob(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role != "mentor" && u.Role != "admin" {
		return denied()
	}
	var t jobTerms
	if err := decode(w, r, &t); err != nil {
		return err
	}
	if err := t.validate(); err != nil {
		return err
	}
	id, err := identifier()
	if err != nil {
		return err
	}
	var out teamJob
	ctx := r.Context()
	err = mutation(ctx, a.db, func(tx *sql.Tx) error {
		var title string
		if t.ProjectID != "" {
			project, err := snapshot(ctx, tx, t.ProjectID, 0)
			if err != nil {
				return err
			}
			if project.Kind != "practice" && project.Kind != "rating" {
				return bad("仅可关联已发布的项目。")
			}
			title = project.Title
		}
		data, err := json.Marshal(t)
		if err != nil {
			return err
		}
		now := jobTime()
		if _, err = tx.ExecContext(ctx, `INSERT INTO team_jobs(id,publisher_id,terms,project_title,status,created_at,updated_at)
    VALUES(?,?,?,?,'open',?,?)`, id, u.ID, string(data), title, now, now); err != nil {
			return err
		}
		if err := audited(ctx, tx, u, "job.publish", id, t.Title); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO team_events VALUES(?,1,1,?,'publish','发布任务',?)`, id, u.ID, now); err != nil {
			return err
		}
		out, err = jobDetail(ctx, tx, id, u)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 201, out)
}

const jobFields = `SELECT j.id,j.publisher_id,p.username,j.terms,j.project_title,j.status,j.revision,
 COALESCE(j.group_id,''),COALESCE(g.title,''),COALESCE(j.leader_id,''),COALESCE(l.username,''),
 j.created_at,j.updated_at,j.cycle,
 EXISTS(SELECT 1 FROM job_recruitments b WHERE b.job_id=j.id AND b.status!='claimed'),
 (SELECT count(*) FROM team_deliveries WHERE job_id=j.id),
 (SELECT count(*) FROM team_duties WHERE job_id=j.id),
 (SELECT count(confirmed_at) FROM team_duties WHERE job_id=j.id),
 (SELECT count(evidence) FROM team_duties WHERE job_id=j.id), ` + settlementField + `
 FROM team_jobs j JOIN users p ON p.id=j.publisher_id
 LEFT JOIN organizations g ON g.id=j.group_id LEFT JOIN users l ON l.id=j.leader_id`

func scanJob(s scanner) (jobSummary, error) {
	var j jobSummary
	var terms string
	var settlement sql.NullString
	if err := s.Scan(&j.ID, &j.PublisherID, &j.PublisherName, &terms, &j.ProjectTitle, &j.Status, &j.Revision,
		&j.GroupID, &j.GroupName, &j.LeaderID, &j.LeaderName, &j.CreatedAt, &j.UpdatedAt, &j.cycle, &j.Recruiting,
		&j.DeliveryCount, &j.ParticipantCount, &j.ConfirmedCount, &j.ContributedCount, &settlement); err != nil {
		return j, databaseError(err)
	}
	if settlement.Valid {
		if err := json.Unmarshal([]byte(settlement.String), &j.Settlement); err != nil {
			return j, err
		}
	}
	err := json.Unmarshal([]byte(terms), &j.jobTerms)
	return j, err
}

func (a *app) listJobs(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	limit, offset := pagination(r)
	where := ` WHERE (j.status='open' OR j.publisher_id=? OR ? OR EXISTS (SELECT 1 FROM members WHERE user_id=? AND organization_id=j.group_id))`
	args := []any{u.ID, u.Role == "admin", u.ID}
	switch r.URL.Query().Get("scope") {
	case "", "all":
	case "open":
		where += " AND j.status='open'"
	case "invited":
		where += ` AND j.status='open' AND julianday(j.terms->>'dueAt')>julianday('now')
          AND EXISTS (SELECT 1 FROM job_invitations i WHERE i.user_id=? AND i.job_id=j.id AND i.status IN ('pending','accepted'))`
		args = append(args, u.ID)
	case "mine":
		where += " AND EXISTS (SELECT 1 FROM members WHERE user_id=? AND organization_id=j.group_id)"
		args = append(args, u.ID)
	case "settlement":
		where += " AND j.status='accepted' AND EXISTS (SELECT 1 FROM team_payout_progress ps WHERE ps.job_id=j.id AND ps.status<>'confirmed' AND (j.publisher_id=? OR ps.user_id=?))"
		args = append(args, u.ID, u.ID)
	case "review":
		where += " AND j.publisher_id=? AND j.status='submitted'"
		args = append(args, u.ID)
	case "published":
		where += " AND j.publisher_id=?"
		args = append(args, u.ID)
	default:
		return bad("任务范围无效。")
	}
	if id := r.URL.Query().Get("groupId"); id != "" {
		where += " AND j.group_id=?"
		args = append(args, id)
	}
	ctx := r.Context()
	var out struct {
		Items []jobSummary `json:"items"`
		Total int          `json:"total"`
	}
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM team_jobs j"+where, args...).Scan(&out.Total); err != nil {
			return err
		}
		var err error
		out.Items, err = readRows(ctx, tx, jobFields+where+" ORDER BY j.updated_at DESC,j.rowid DESC LIMIT ? OFFSET ?", func(rows *sql.Rows) (jobSummary, error) { return scanJob(rows) }, append(args, limit, offset)...)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, out)
}

func (a *app) getJob(w http.ResponseWriter, r *http.Request, u user) error {
	if u.Role == "guest" {
		return denied()
	}
	ctx := r.Context()
	var out teamJob
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		var err error
		out, err = jobDetail(ctx, tx, r.PathValue("id"), u)
		return err
	})
	if err != nil {
		return err
	}
	return respond(w, 200, out)
}

func jobMembers(ctx context.Context, tx *sql.Tx, id string) ([]jobMember, error) {
	return readRows(ctx, tx, `SELECT d.user_id,u.username,d.duty,d.milestones,d.share_fen,COALESCE(d.confirmed_at,''),COALESCE(d.evidence,'null')
 FROM team_duties d JOIN users u ON u.id=d.user_id WHERE job_id=? ORDER BY d.rowid`, func(rows *sql.Rows) (jobMember, error) {
		var m jobMember
		var indices, evidence []byte
		if err := rows.Scan(&m.UserID, &m.Username, &m.Duty, &indices, &m.ShareFen, &m.ConfirmedAt, &evidence); err != nil {
			return m, err
		}
		if err := json.Unmarshal(indices, &m.Milestones); err != nil {
			return m, err
		}
		err := json.Unmarshal(evidence, &m.Contribution)
		return m, err
	}, id)
}

func jobDetail(ctx context.Context, tx *sql.Tx, id string, u user) (teamJob, error) {
	s, err := scanJob(tx.QueryRowContext(ctx, jobFields+" WHERE j.id=?", id))
	j := teamJob{jobSummary: s}
	if err != nil {
		return j, err
	}
	j.Actions, err = jobActions(ctx, tx, s, u)
	if err != nil {
		return j, err
	}
	j.Recruitment, err = visibleRecruitment(ctx, tx, s, u)
	if err != nil {
		return j, err
	}
	j.Payouts, err = visiblePayouts(ctx, tx, s, u)
	if err != nil {
		return j, err
	}
	j.Members, err = jobMembers(ctx, tx, id)
	if err != nil {
		return j, err
	}
	j.Deliveries, err = readRows(ctx, tx, `SELECT d.snapshot,COALESCE(r.review,'null') FROM team_deliveries d
 LEFT JOIN team_reviews r ON r.job_id=d.job_id AND r.version=d.version WHERE d.job_id=? ORDER BY d.version`, func(rows *sql.Rows) (jobDelivery, error) {
		var d jobDelivery
		var snapshot, review []byte
		if err := rows.Scan(&snapshot, &review); err != nil {
			return d, err
		}
		if err := json.Unmarshal(snapshot, &d); err != nil {
			return d, err
		}
		err := json.Unmarshal(review, &d.Review)
		return d, err
	}, id)
	if err != nil {
		return j, err
	}
	// A released group's internal discussion must not follow a job to the next group.
	j.Events, err = readRows(ctx, tx, `SELECT e.kind,u.username,e.message,e.created_at FROM team_events e JOIN users u ON u.id=e.actor_id
  WHERE job_id=? AND (cycle=? OR kind='publish') ORDER BY revision`, func(rows *sql.Rows) (jobEvent, error) {
		var v jobEvent
		err := rows.Scan(&v.Kind, &v.Username, &v.Message, &v.CreatedAt)
		return v, err
	}, id, j.cycle)
	return j, err
}
