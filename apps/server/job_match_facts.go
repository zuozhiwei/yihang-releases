package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// One student can be in several groups and also be an apprentice. Build the
// roster once, then load evidence in batches in the same read transaction.
type matchStudent struct {
	jobMatchCandidate
	groups               map[string]bool // true if leader
	leads                []growthOrg
	partners             map[string]bool
	teamProjects         int
	contributionProjects int
	personalProjects     int
	sameProject          bool
	coordination         int
	levels               map[string]int
	proven               map[string]bool
}

func loadMatchPool(ctx context.Context, tx *sql.Tx, u user, in jobMatchInput, reqs []jobMatchRequirement) ([]*matchStudent, error) {
	managedBy := ""
	if u.Role == "mentor" {
		managedBy = u.ID
	}
	var group string
	if in.OrganizationID != "" {
		var kind string
		err := tx.QueryRowContext(ctx, `SELECT kind FROM organizations WHERE id=? AND (?='' OR owner_id=?)`,
			in.OrganizationID, managedBy, managedBy).Scan(&kind)
		if err == sql.ErrNoRows {
			return nil, denied()
		}
		if err != nil {
			return nil, err
		}
		if kind == "group" {
			group = in.OrganizationID
		}
	}
	subset := ""
	if len(in.candidateIDs) > 0 {
		subset = growthIDs(in.candidateIDs)
	}
	roster, err := readRows(ctx, tx, `SELECT u.id,u.username FROM users u
        WHERE u.role='student' AND u.merged_into IS NULL
          AND (?3='' OR u.id IN (SELECT value FROM json_each(NULLIF(?3,''))))
          AND (?1='' OR EXISTS(SELECT 1 FROM members m WHERE m.organization_id=?1 AND m.user_id=u.id))
          AND (?2='' OR EXISTS(SELECT 1 FROM mentors WHERE mentor_id=?2 AND student_id=u.id AND status='confirmed')
            OR EXISTS(SELECT 1 FROM organizations o JOIN members m ON m.organization_id=o.id
              WHERE o.owner_id=?2 AND m.user_id=u.id AND m.role<>'owner'))
        ORDER BY u.username,u.id`, func(rows *sql.Rows) (*matchStudent, error) {
		s := &matchStudent{groups: map[string]bool{}, partners: map[string]bool{}, levels: map[string]int{}, proven: map[string]bool{}}
		err := rows.Scan(&s.UserID, &s.Username)
		return s, err
	}, in.OrganizationID, managedBy, subset)
	if err != nil || len(roster) == 0 {
		return roster, err
	}
	wanted := map[string]bool{}
	for _, r := range reqs {
		for _, k := range r.Skills {
			wanted[k] = true
		}
	}
	if len(wanted) == 0 {
		return roster, nil
	}
	students := map[string]*matchStudent{}
	ids := make([]string, len(roster))
	for i, s := range roster {
		ids[i] = s.UserID
		students[s.UserID] = s
	}
	keys := growthIDs(ids)
	err = eachMatchRow(ctx, tx, `SELECT m.user_id,o.id,o.title,m.role FROM members m JOIN organizations o ON o.id=m.organization_id
        WHERE o.kind='group' AND m.role IN ('leader','member') AND m.user_id IN (SELECT value FROM json_each(?1))
        AND (?2='' OR o.owner_id=?2) AND (?3='' OR o.id=?3) ORDER BY o.title,o.id`,
		func(rows *sql.Rows) error {
			var id, role string
			o := growthOrg{Kind: "group"}
			if err := rows.Scan(&id, &o.ID, &o.Title, &role); err != nil {
				return err
			}
			s := students[id]
			s.groups[o.ID] = role == "leader"
			if role == "leader" {
				s.leads = append(s.leads, o)
				s.CanLead = true
			}
			return nil
		}, keys, managedBy, group)
	if err != nil {
		return nil, err
	}
	err = eachMatchRow(ctx, tx, matchTeamSQL, func(rows *sql.Rows) error {
		return readTeamFact(rows, students, wanted, in.ProjectID)
	}, keys, managedBy, in.ProjectID)
	if err != nil {
		return nil, err
	}
	if managedBy == "" {
		err = eachMatchRow(ctx, tx, matchPracticeSQL, func(rows *sql.Rows) error {
			var id, project, title, raw string
			if err := rows.Scan(&id, &project, &title, &raw); err != nil {
				return err
			}
			var tags []string
			if err := json.Unmarshal([]byte(raw), &tags); err != nil {
				return err
			}
			skills := detectJobSkills(strings.Join(tags, " ") + " " + title)
			s := students[id]
			if s.addEvidence(wanted, matchEvidence{"personal", title, "个人项目通过验收", skills}) {
				s.personalProjects++
				if project == in.ProjectID {
					s.sameProject = true
				}
			}
			return nil
		}, keys, in.ProjectID)
		if err != nil {
			return nil, err
		}
	}
	// Formal levels follow effectiveAbilities. A revoked or unassessed
	// dimension cannot become evidence through a rating project's tags.
	err = eachMatchRow(ctx, tx, `SELECT s.user_id,a.dimension,max(a.level)
        FROM abilities a JOIN rating_rounds rr ON rr.id=a.round_id JOIN submissions s ON s.id=rr.submission_id
        WHERE rr.status='effective' AND a.revoked_at IS NULL AND a.level IS NOT NULL
          AND s.user_id IN (SELECT value FROM json_each(?))
        GROUP BY s.user_id,a.dimension ORDER BY s.user_id,a.dimension`, func(rows *sql.Rows) error {
		var id, skill string
		var level int
		if err := rows.Scan(&id, &skill, &level); err != nil {
			return err
		}
		s := students[id]
		if skill == "coordination" {
			s.coordination = level
		}
		if wanted[skill] {
			s.levels[skill] = level
			s.addEvidence(wanted, matchEvidence{"rating", "正式评级", fmt.Sprintf("已生效 · %d 级", level), []string{skill}})
		}
		return nil
	}, keys)
	return roster, err
}

func eachMatchRow(ctx context.Context, tx *sql.Tx, query string, read func(*sql.Rows) error, args ...any) error {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := read(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Personal practice only. Use the last passing snapshot per project, never
// the live syllabus (which may have changed) or a pending submission.
const matchPracticeSQL = `WITH passed AS (
    SELECT s.user_id,s.task_id,s.created_at,cast(s.snapshot AS TEXT)->>'title' AS title,
        coalesce(cast(s.snapshot AS TEXT)->>'skills','[]') AS skills,
        row_number() OVER (PARTITION BY s.user_id,s.task_id ORDER BY s.created_at DESC,s.rowid DESC) AS n
    FROM submissions s JOIN content_records c ON c.id=s.task_id AND c.kind='projects'
    WHERE s.status='passed' AND cast(s.snapshot AS TEXT)->>'kind'='practice'
        AND s.user_id IN (SELECT value FROM json_each(?1))
    )
    SELECT user_id,task_id,title,skills
    FROM passed WHERE n=1 ORDER BY task_id=?2 DESC,created_at DESC,task_id`

// The confirmed roster is immutable after delivery. Select exactly the
// accepted version, not one fact per historical attempt. Scope mirrors
// growthFacts. No payment fields, external links or review notes are read.
const matchTeamSQL = `SELECT d.user_id,j.status,j.terms->>'title',coalesce(j.terms->>'projectId',''),
    j.terms->>'milestones',d.duty,d.milestones,coalesce(d.evidence->>'summary',''),
    coalesce(v.snapshot->>'leaderId',''),coalesce(v.snapshot->>'createdAt',''),j.terms->>'dueAt',
    (SELECT json_group_array(x.user_id) FROM team_duties x WHERE x.job_id=j.id AND x.user_id<>d.user_id
        AND x.confirmed_at IS NOT NULL),
    EXISTS(SELECT 1 FROM team_events e WHERE e.job_id=j.id AND e.cycle=j.cycle AND e.actor_id=d.user_id
       AND e.kind='contribute' AND e.revision>(SELECT min(r0.revision) FROM team_events r0
          WHERE r0.job_id=j.id AND r0.cycle=j.cycle AND r0.kind='review'))
    FROM team_duties d JOIN team_jobs j ON j.id=d.job_id
    LEFT JOIN team_deliveries v ON v.job_id=j.id AND j.status='accepted'
      AND v.version=(SELECT max(h.version) FROM team_deliveries h WHERE h.job_id=j.id)
    WHERE d.confirmed_at IS NOT NULL AND d.user_id IN (SELECT value FROM json_each(?1))
      AND j.status NOT IN ('open','cancelled')
      AND (?2='' OR j.publisher_id=?2 OR EXISTS(
        SELECT 1 FROM members m WHERE m.organization_id=j.group_id AND m.user_id=?2))
    ORDER BY (j.terms->>'projectId')=?3 DESC,v.snapshot->>'createdAt' DESC,j.rowid DESC`

func readTeamFact(rows *sql.Rows, students map[string]*matchStudent, wanted map[string]bool, projectID string) error {
	var id, status, title, project, taskJSON, duty, assigned, summary, lead, at, due, peers string
	var followup bool
	if err := rows.Scan(&id, &status, &title, &project, &taskJSON, &duty, &assigned, &summary, &lead, &at, &due, &peers, &followup); err != nil {
		return err
	}
	s := students[id]
	if status != "accepted" {
		s.ActiveCount++
		return nil
	}
	if summary == "" || at == "" {
		return nil
	}
	delivered, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return err
	}
	deadline, err := time.Parse(time.RFC3339, due)
	if err != nil {
		return err
	}
	var milestones []jobMilestone
	var indices []int
	var partners []string
	if err := json.Unmarshal([]byte(taskJSON), &milestones); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(assigned), &indices); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(peers), &partners); err != nil {
		return err
	}
	for _, p := range partners {
		s.partners[p] = true
	}
	s.CollaboratorCount = len(s.partners)
	s.AcceptedCount++
	if !delivered.After(deadline) {
		s.OnTimeCount++
	}
	if followup {
		s.FollowupCount++
	}
	role := "组员"
	if id == lead {
		s.LeaderCount++
		role = "组长"
	}
	// Historical team titles and other members' work are never skill proof.
	// A shared milestone may cover several disciplines. Credit only the
	// disciplines also present in this person's role or accepted contribution.
	// A contribution cannot introduce unrelated skills on its own.
	summarySkills := detectJobSkills(summary)
	dutySkills := detectJobSkills(duty)
	names, skills := []string{}, []string{}
	for _, i := range indices {
		if i < 0 || i >= len(milestones) {
			return fmt.Errorf("invalid duty milestone %d", i)
		}
		m := milestones[i]
		names = append(names, m.Title)
		required := m.Skills
		if len(required) == 0 {
			required = detectJobSkills(m.Title + " " + m.Criteria)
			skills = append(skills, dutySkills...)
		}
		for _, k := range required {
			if len(required) == 1 || slices.Contains(dutySkills, k) || slices.Contains(summarySkills, k) {
				skills = append(skills, k)
			}
		}
	}
	for _, k := range summarySkills {
		if wanted[k] && slices.Contains(skills, k) {
			s.contributionProjects++
			break
		}
	}
	if id == lead {
		skills = append(skills, "coordination")
	}
	detail := role + " · " + strings.Join(names, "、") + " · " + duty
	if r := []rune(detail); len(r) > 112 {
		detail = string(r[:111]) + "…"
	}
	if s.addEvidence(wanted, matchEvidence{"team", title, detail, skills}) {
		s.teamProjects++
		if project != "" && projectID == project {
			s.sameProject = true
		}
	}
	return nil
}

// Limit the response to one example per newly covered skill, with effective
// ratings shown separately. Counts still use the full visible history.
func (s *matchStudent) addEvidence(wanted map[string]bool, item matchEvidence) bool {
	relevant, fresh := false, false
	keys := []string{}
	for _, k := range dimensions {
		if wanted[k] && slices.Contains(item.Skills, k) {
			relevant = true
			if !s.proven[k] {
				fresh = true
			}
			s.proven[k] = true
			keys = append(keys, k)
		}
	}
	if relevant && (fresh || item.Kind == "rating") {
		item.Skills = keys
		s.Evidence = append(s.Evidence, item)
	}
	return relevant
}
