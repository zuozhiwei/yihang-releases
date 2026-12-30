package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type growthSummary struct {
	ID                string `json:"id"`
	Username          string `json:"username"`
	XP                int    `json:"xp"`
	CompletedCount    int    `json:"completedCount"`
	ProjectCount      int    `json:"projectCount"`
	AcceptedCount     int    `json:"acceptedCount"`
	ContributionCount int    `json:"contributionCount"`
	LeaderCount       int    `json:"leaderCount"`
	CollaboratorCount int    `json:"collaboratorCount"`
	FollowupCount     int    `json:"followupCount"`
	FirstPassCount    int    `json:"firstPassCount"`
	RevisedCount      int    `json:"revisedCount"`
	OnTimeCount       int    `json:"onTimeCount"`
	MilestoneCount    int    `json:"milestoneCount"`
	EarnedFen         int64  `json:"earnedFen"`
	ReceivedFen       int64  `json:"receivedFen"`
	PendingFen        int64  `json:"pendingFen"`
	DisputedFen       int64  `json:"disputedFen"`
	LastActivityAt    string `json:"lastActivityAt,omitempty"`
}

type growthMonth struct {
	Month         string `json:"month"`
	AcceptedCount int    `json:"acceptedCount"`
	ReceivedFen   int64  `json:"receivedFen"`
}

type growthProfile struct {
	growthSummary
	Scope            string            `json:"scope"`
	TaskCount        int               `json:"taskCount"`
	Abilities        []ability         `json:"abilities"`
	Months           []growthMonth     `json:"months"`
	Items            []growthProject   `json:"items"`
	Total            int               `json:"total"`
	PersonalProjects []personalProject `json:"personalProjects"`
	PersonalCount    int               `json:"personalCount"`
}

type growthOrg struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
}

const growthStudents = `SELECT u.id,u.username,
  coalesce((SELECT sum(amount) FROM xp_ledger WHERE user_id=u.id),0),
  (SELECT count(DISTINCT c.task_id) FROM completions c JOIN content_records cat ON cat.id=c.task_id
    WHERE c.user_id=u.id AND cat.kind='tasks' AND cat.deleted=0),
  max(coalesce((SELECT max(updated_at) FROM progress WHERE user_id=u.id),''),
      coalesce((SELECT max(created_at) FROM submissions WHERE user_id=u.id),''),
      coalesce((SELECT max(completed_at) FROM completions WHERE user_id=u.id),''))
 FROM users u`

func scanGrowth(row scanner) (growthSummary, error) {
	var g growthSummary
	err := row.Scan(&g.ID, &g.Username, &g.XP, &g.CompletedCount, &g.LastActivityAt)
	return g, databaseError(err)
}

func (a *app) growthList(w http.ResponseWriter, r *http.Request, _ user) error {
	ctx := r.Context()
	limit, offset := pagination(r)
	var out struct {
		Items         []growthSummary `json:"items"`
		Total         int             `json:"total"`
		Organizations []growthOrg     `json:"organizations"`
	}
	// Treat usernames as literal substrings, including underscores.
	filter := ` WHERE u.role='student' AND u.merged_into IS NULL AND instr(lower(u.username),lower(?))>0`
	args := []any{strings.TrimSpace(r.URL.Query().Get("q"))}
	if id := r.URL.Query().Get("organizationId"); id != "" {
		filter += ` AND EXISTS(SELECT 1 FROM members m WHERE m.user_id=u.id AND m.organization_id=?)`
		args = append(args, id)
	}
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM users u"+filter, args...).Scan(&out.Total); err != nil {
			return err
		}
		var err error
		out.Organizations, err = readRows(ctx, tx, "SELECT id,title,kind FROM organizations ORDER BY kind,title,id", func(rows *sql.Rows) (growthOrg, error) {
			var o growthOrg
			err := rows.Scan(&o.ID, &o.Title, &o.Kind)
			return o, err
		})
		if err != nil {
			return err
		}
		out.Items, err = readRows(ctx, tx, growthStudents+filter+" ORDER BY u.username,u.id LIMIT ? OFFSET ?", func(rows *sql.Rows) (growthSummary, error) { return scanGrowth(rows) }, append(args, limit, offset)...)
		if err != nil {
			return err
		}
		return collectGrowth(ctx, tx, out.Items, nil, "", 0, 0)
	})
	if err != nil {
		return err
	}
	return respond(w, 200, out)
}

func growthAccess(ctx context.Context, tx *sql.Tx, u user, id string) (string, error) {
	switch {
	case u.Role == "guest":
		return "", denied()
	case u.ID == id:
		return "self", nil
	case u.Role == "admin":
		return "admin", nil
	default:
		var permitted bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(
            SELECT 1 FROM mentors WHERE mentor_id=?1 AND student_id=?2 AND status='confirmed'
            UNION ALL SELECT 1 FROM organizations o JOIN members m ON m.organization_id=o.id
              WHERE ?3 AND o.owner_id=?1 AND m.user_id=?2 AND m.role<>'owner')`, u.ID, id, u.Role == "mentor").Scan(&permitted)
		if err != nil {
			return "", err
		}
		if permitted {
			if u.Role == "student" {
				return "peer", nil
			}
			return "managed", nil
		}
	}
	return "", denied()
}

func (a *app) growth(w http.ResponseWriter, r *http.Request, u user) error {
	ctx := r.Context()
	id := r.PathValue("id")
	if id == "me" {
		id = u.ID
	}
	limit, offset := pagination(r)
	out := growthProfile{Items: []growthProject{}, PersonalProjects: []personalProject{}, Months: recentMonths(time.Now())}
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		var err error
		out.Scope, err = growthAccess(ctx, tx, u, id)
		if err != nil {
			return err
		}
		out.growthSummary, err = scanGrowth(tx.QueryRowContext(ctx, growthStudents+" WHERE u.id=? AND u.merged_into IS NULL AND u.role<>'guest'", id))
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM content_records WHERE kind='tasks' AND deleted=0").Scan(&out.TaskCount); err != nil {
			return err
		}
		out.Abilities, err = effectiveAbilities(ctx, tx, id)
		if err != nil {
			return err
		}
		managedBy := ""
		if out.Scope == "managed" || out.Scope == "peer" {
			// Mentors can see effective levels, never private assessment evidence.
			for i := range out.Abilities {
				v := &out.Abilities[i]
				v.RoundID, v.SubmissionID, v.Evidence = "", "", ""
			}
			managedBy = u.ID
			// Personal submissions and interactions outside the managed scope
			// must not influence even the last activity timestamp.
			out.LastActivityAt = ""
			// Personal mentorship does not grant access to team contributions or income.
			if out.Scope == "peer" {
				out.Months = []growthMonth{}
				return nil
			}
		} else if err := loadPersonalProjects(ctx, tx, &out); err != nil {
			return err
		}
		students := []growthSummary{out.growthSummary}
		if err := collectGrowth(ctx, tx, students, &out, managedBy, limit, offset); err != nil {
			return err
		}
		out.growthSummary = students[0]
		out.Total = out.ProjectCount
		return projectEvidence(ctx, tx, &out)
	})
	if err != nil {
		return err
	}
	return respond(w, 200, out)
}

var growthZone = time.FixedZone("Asia/Shanghai", 8*60*60)

func recentMonths(now time.Time) []growthMonth {
	local := now.In(growthZone)
	start := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, growthZone)
	months := make([]growthMonth, 6)
	for i := range months {
		months[i].Month = start.AddDate(0, i-5, 0).Format("2006-01")
	}
	return months
}

type personalProject struct {
	TaskID       string `json:"taskId"`
	Title        string `json:"title"`
	SubmissionID string `json:"submissionId"`
	Status       string `json:"status"`
	CreatedAt    string `json:"createdAt"`
	CommitURL    string `json:"commitUrl,omitempty"`
	Attempts     int    `json:"attempts"`
}

func loadPersonalProjects(ctx context.Context, tx *sql.Tx, p *growthProfile) error {
	// Use the title at submission time even if the catalog later changes.
	const query = `WITH attempts AS (
        SELECT s.task_id,s.id,s.created_at,
         row_number() OVER (PARTITION BY s.task_id ORDER BY s.created_at DESC,s.rowid DESC) AS position,
         count(*) OVER (PARTITION BY s.task_id) AS n
        FROM submissions s JOIN content_records c ON c.id=s.task_id AND c.kind='projects'
        WHERE s.user_id=?
    )
    SELECT s.task_id,cast(s.snapshot AS TEXT)->>'title',s.id,coalesce(` + visibleRating + `,s.status),
     s.created_at,s.repository,s.commit_sha,a.n,count(*) OVER ()
    FROM attempts a JOIN submissions s ON s.id=a.id LEFT JOIN rating_rounds rr ON rr.submission_id=s.id
    WHERE a.position=1 ORDER BY s.created_at DESC,s.rowid DESC LIMIT 10`
	var err error
	p.PersonalProjects, err = readRows(ctx, tx, query, func(rows *sql.Rows) (personalProject, error) {
		var v personalProject
		var repo, sha string
		err := rows.Scan(&v.TaskID, &v.Title, &v.SubmissionID, &v.Status, &v.CreatedAt, &repo, &sha, &v.Attempts, &p.PersonalCount)
		if v.Status != "verification_pending" && fullSHA.MatchString(sha) && strings.HasPrefix(repo, githubRoot) {
			v.CommitURL = repo + "/commit/" + sha
		}
		return v, err
	}, p.ID)
	return err
}

// Only IDs produced by the preceding paged query are used as parameters.
func growthIDs(ids []string) string {
	raw, _ := json.Marshal(ids)
	return string(raw)
}
