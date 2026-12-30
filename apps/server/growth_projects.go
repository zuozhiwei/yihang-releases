package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

type growthProject struct {
	JobID        string            `json:"jobId"`
	Title        string            `json:"title"`
	GroupName    string            `json:"groupName"`
	ProjectTitle string            `json:"projectTitle,omitempty"`
	Status       string            `json:"status"`
	IsLeader     bool              `json:"isLeader"`
	FollowedUp   bool              `json:"followedUp"`
	Duty         string            `json:"duty"`
	ConfirmedAt  string            `json:"confirmedAt"`
	DueAt        string            `json:"dueAt"`
	UpdatedAt    string            `json:"updatedAt"`
	Version      int               `json:"version"`
	Contribution *contribution     `json:"contribution,omitempty"`
	Milestones   []growthMilestone `json:"milestones"`
	CommitURL    string            `json:"commitUrl,omitempty"`
	DeliveredAt  string            `json:"deliveredAt,omitempty"`
	AcceptedAt   string            `json:"acceptedAt,omitempty"`
	OnTime       *bool             `json:"onTime,omitempty"`
	Feedback     string            `json:"feedback,omitempty"`
	ShareFen     int64             `json:"shareFen"`
	PayoutStatus string            `json:"payoutStatus,omitempty"`
	ReceivedAt   string            `json:"receivedAt,omitempty"`
}
type growthMilestone struct {
	Title         string `json:"title"`
	Passed        *bool  `json:"passed,omitempty"`
	Feedback      string `json:"feedback,omitempty"`
	PreviousIssue string `json:"previousIssue,omitempty"`
}

// Exactly one row per confirmed assignment. A release or replan removes the
// old duty; after first delivery its roster and milestone indices are frozen.
// Use the accepted version's leader and the current payout attempt, never
// a count or sum of all delivery/payment rows.
const growthFacts = `SELECT d.user_id,j.id,j.status,j.updated_at,d.confirmed_at,
    CASE WHEN j.status='accepted' THEN (v.snapshot->>'leaderId')=d.user_id ELSE j.leader_id=d.user_id END,
    d.evidence IS NOT NULL,json_array_length(d.milestones),
    j.terms->>'dueAt',coalesce(v.version,0),coalesce(v.snapshot->>'createdAt',''),
    CASE WHEN j.status='accepted' THEN r.review->>'createdAt' ELSE '' END,
    coalesce(ps.amount_fen,d.share_fen),coalesce(ps.status,''),
    CASE WHEN ps.status='confirmed' THEN receipt.responded_at ELSE '' END,
    (SELECT json_group_array(x.user_id) FROM team_duties x
        WHERE x.job_id=j.id AND x.user_id<>d.user_id AND x.confirmed_at IS NOT NULL),
    EXISTS(SELECT 1 FROM team_events e WHERE e.job_id=j.id AND e.cycle=j.cycle AND e.actor_id=d.user_id
       AND e.kind='contribute' AND e.revision>(SELECT min(r0.revision) FROM team_events r0
          WHERE r0.job_id=j.id AND r0.cycle=j.cycle AND r0.kind='review')),
    max(d.confirmed_at,coalesce(d.evidence->>'createdAt',''),
        coalesce((SELECT max(e.created_at) FROM team_events e WHERE e.job_id=j.id AND e.cycle=j.cycle
            AND e.actor_id=d.user_id AND e.kind='deliver'),''),
        CASE WHEN ?2='' THEN coalesce((SELECT max(t.responded_at) FROM team_receipts t
          WHERE t.job_id=j.id AND t.user_id=d.user_id),'') ELSE '' END)
  FROM team_duties d
  JOIN team_jobs j ON j.id=d.job_id
  LEFT JOIN team_deliveries v ON v.job_id=j.id AND v.version=(
     SELECT max(h.version) FROM team_deliveries h WHERE h.job_id=j.id)
  LEFT JOIN team_reviews r ON r.job_id=j.id AND r.version=v.version
  LEFT JOIN team_payout_progress ps ON ps.job_id=j.id AND ps.user_id=d.user_id
  LEFT JOIN team_receipts receipt ON receipt.job_id=j.id AND receipt.user_id=d.user_id AND receipt.attempt=ps.attempt
  WHERE d.confirmed_at IS NOT NULL AND d.user_id IN (SELECT value FROM json_each(?1))
    AND j.status NOT IN ('open','cancelled')
    AND (?2='' OR j.publisher_id=?2 OR EXISTS (
        SELECT 1 FROM members m WHERE m.organization_id=j.group_id AND m.user_id=?2))
  ORDER BY j.updated_at DESC,j.rowid DESC`

func collectGrowth(ctx context.Context, tx *sql.Tx, students []growthSummary, profile *growthProfile, managedBy string, limit, offset int) error {
	if len(students) == 0 {
		return nil
	}
	index := map[string]*growthSummary{}
	partners := map[string]map[string]bool{}
	ids := make([]string, len(students))
	for i := range students {
		ids[i] = students[i].ID
		index[ids[i]] = &students[i]
		partners[ids[i]] = map[string]bool{}
	}
	rows, err := tx.QueryContext(ctx, growthFacts, growthIDs(ids), managedBy)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, team, activeAt string
		var item growthProject
		var hasEvidence bool
		var milestones int
		if err := rows.Scan(&id, &item.JobID, &item.Status, &item.UpdatedAt, &item.ConfirmedAt,
			&item.IsLeader, &hasEvidence, &milestones, &item.DueAt, &item.Version, &item.DeliveredAt,
			&item.AcceptedAt, &item.ShareFen, &item.PayoutStatus, &item.ReceivedAt, &team, &item.FollowedUp, &activeAt); err != nil {
			return err
		}
		if item.DeliveredAt != "" {
			delivered, err := time.Parse(time.RFC3339, item.DeliveredAt)
			if err != nil {
				return err
			}
			due, err := time.Parse(time.RFC3339, item.DueAt)
			if err != nil {
				return err
			}
			onTime := !delivered.After(due)
			item.OnTime = &onTime
		}
		s := index[id]
		s.ProjectCount++
		s.LastActivityAt = max(s.LastActivityAt, activeAt)
		var members []string
		if err := json.Unmarshal([]byte(team), &members); err != nil {
			return err
		}
		for _, m := range members {
			partners[id][m] = true
		}
		s.CollaboratorCount = len(partners[id])
		if item.FollowedUp {
			s.FollowupCount++
		}
		if item.IsLeader {
			s.LeaderCount++
		}
		if hasEvidence {
			s.ContributionCount++
		}
		if item.Status == "accepted" {
			s.AcceptedCount++
			s.MilestoneCount += milestones
			if item.Version == 1 {
				s.FirstPassCount++
			} else {
				s.RevisedCount++
			}
			if item.OnTime != nil && *item.OnTime {
				s.OnTimeCount++
			}
			s.EarnedFen += item.ShareFen
			if item.PayoutStatus == "confirmed" {
				s.ReceivedFen += item.ShareFen
			} else {
				s.PendingFen += item.ShareFen
				if item.PayoutStatus == "disputed" {
					s.DisputedFen += item.ShareFen
				}
			}
		}
		if profile != nil {
			if err := addGrowthMonth(profile.Months, item); err != nil {
				return err
			}
			if s.ProjectCount > offset && len(profile.Items) < limit {
				if managedBy != "" {
					item.PayoutStatus, item.ReceivedAt = "", ""
				}
				profile.Items = append(profile.Items, item)
			}
		}
	}
	return rows.Err()
}

func addGrowthMonth(months []growthMonth, p growthProject) error {
	for _, event := range []struct {
		stamp  string
		income bool
	}{{p.AcceptedAt, false}, {p.ReceivedAt, true}} {
		if event.stamp == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, event.stamp)
		if err != nil {
			return err
		}
		key := t.In(growthZone).Format("2006-01")
		for i := range months {
			if months[i].Month != key {
				continue
			}
			if event.income {
				months[i].ReceivedFen += p.ShareFen
			} else {
				months[i].AcceptedCount++
			}
			break
		}
	}
	return nil
}

// Load evidence only for the visible page. Never return the whole team
// snapshot, a teammate's check, or a payment note on the growth endpoint.
func projectEvidence(ctx context.Context, tx *sql.Tx, p *growthProfile) error {
	if len(p.Items) == 0 {
		return nil
	}
	ids := make([]string, len(p.Items))
	byID := map[string]*growthProject{}
	for i := range p.Items {
		ids[i] = p.Items[i].JobID
		byID[ids[i]] = &p.Items[i]
	}
	rows, err := tx.QueryContext(ctx, `SELECT j.id,j.terms,j.project_title,g.title,d.duty,d.milestones,
          coalesce(d.evidence,'null'),coalesce(v.snapshot->>'commitUrl',''),
          CASE WHEN j.status IN ('accepted','submitted') THEN
          (SELECT value FROM json_each(v.snapshot,'$.members') WHERE value->>'userId'=d.user_id) ELSE 'null' END,
          coalesce((SELECT json_group_array(json(review)) FROM (
            SELECT review FROM team_reviews WHERE job_id=j.id ORDER BY version)), '[]')
        FROM team_jobs j JOIN organizations g ON g.id=j.group_id
        JOIN team_duties d ON d.job_id=j.id AND d.user_id=?
        LEFT JOIN team_deliveries v ON v.job_id=j.id AND v.version=(
          SELECT max(h.version) FROM team_deliveries h WHERE h.job_id=j.id)
        WHERE j.id IN (SELECT value FROM json_each(?))`, p.ID, growthIDs(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, terms, project, group, duty, indices, proof, commit, member, history string
		if err := rows.Scan(&id, &terms, &project, &group, &duty, &indices, &proof, &commit, &member, &history); err != nil {
			return err
		}
		v := byID[id]
		v.ProjectTitle, v.GroupName, v.Duty, v.CommitURL = project, group, duty, commit
		var t jobTerms
		var reviews []jobReview
		var assigned []*int
		if err := json.Unmarshal([]byte(terms), &t); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(history), &reviews); err != nil {
			return err
		}
		v.Title = t.Title
		if member != "null" {
			var frozen jobMember
			if err := json.Unmarshal([]byte(member), &frozen); err != nil {
				return err
			}
			v.Duty, v.Contribution, assigned = frozen.Duty, frozen.Contribution, frozen.Milestones
		} else {
			if err := json.Unmarshal([]byte(indices), &assigned); err != nil {
				return err
			}
			if err := json.Unmarshal([]byte(proof), &v.Contribution); err != nil {
				return err
			}
		}
		// A newly submitted version has no verdict, even if v1 was returned.
		if len(reviews) > 0 {
			v.Feedback = reviews[len(reviews)-1].Feedback
		}
		for _, idx := range assigned {
			if idx == nil || *idx < 0 || *idx >= len(t.Milestones) {
				return fmt.Errorf("invalid milestone in job %s", id)
			}
			m := growthMilestone{Title: t.Milestones[*idx].Title}
			for i, review := range reviews {
				if *idx >= len(review.Checks) {
					return fmt.Errorf("missing review check in job %s", id)
				}
				check := review.Checks[*idx]
				if i+1 == v.Version {
					m.Passed, m.Feedback = check.Passed, check.Feedback
				} else if check.Passed != nil && !*check.Passed {
					m.PreviousIssue = check.Feedback
				}
			}
			v.Milestones = append(v.Milestones, m)
		}
	}
	return rows.Err()
}
