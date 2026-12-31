package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
)

// Keep the count, the application gate and the admin picker on the same
// definition. The caller supplies a published, draft or frozen rubric.
const eligibleReviewers = ` FROM users u WHERE u.merged_into IS NULL AND u.role<>'guest'
    AND u.id<>?2 AND json_array_length(?1, '$.rubric')>0
    AND NOT EXISTS (SELECT 1 FROM json_each(?1,'$.rubric') d WHERE NOT EXISTS (
        SELECT 1 FROM rating_qualifications q WHERE q.user_id=u.id AND q.dimension=d.value->>'id'))`

func eligibleCount(ctx context.Context, tx *sql.Tx, payload string, exclude string) (int, error) {
	var count int
	err := tx.QueryRowContext(ctx, "SELECT count(*)"+eligibleReviewers, payload, exclude).Scan(&count)
	return count, err
}

func (a *app) projectChoices(w http.ResponseWriter, r *http.Request, _ user) error {
	type choice struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	items, err := readRows(r.Context(), a.db, `SELECT id,json_extract(payload,'$.title') FROM content_records
  WHERE kind='projects' AND deleted=0 ORDER BY json_extract(payload,'$.order'),id`, func(rows *sql.Rows) (choice, error) {
		var c choice
		err := rows.Scan(&c.ID, &c.Title)
		return c, err
	})
	if err != nil {
		return err
	}
	return writeList(w, items)
}

type ratingCapacity struct {
	Dimensions []string `json:"dimensions"`
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Eligible   int      `json:"eligible"`
	Draft      bool     `json:"draft,omitempty"`
	payload    string
}

type adminOverview struct {
	Students     int              `json:"students"`
	Tasks        int              `json:"tasks"`
	Projects     int              `json:"projects"`
	Drafts       int              `json:"drafts"`
	Feedback     int              `json:"feedback"`
	Waiting      int              `json:"waiting"`
	Ratings      int              `json:"ratings"`
	Required     int              `json:"required"`
	Fallback     string           `json:"fallback"`
	FallbackRole string           `json:"fallbackRole"`
	Capacity     []ratingCapacity `json:"capacity"`
}

// No course bodies, feedback text, or individual student data on startup.
func (a *app) overview(w http.ResponseWriter, r *http.Request, _ user) error {
	ctx := r.Context()
	out := adminOverview{Required: a.ratingReviewers}
	err := mutation(ctx, a.db, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT
          (SELECT count(*) FROM users WHERE role='student' AND merged_into IS NULL),
          (SELECT count(*) FROM content_records WHERE kind='tasks' AND deleted=0),
          (SELECT count(*) FROM content_records WHERE kind='projects' AND deleted=0),
          (SELECT count(*) FROM content_drafts),
          (SELECT count(*) FROM feedback_reports WHERE status='new' AND created_at>=strftime('%Y-%m-%dT%H:%M:%fZ','now','-90 days')),
          (SELECT count(*) FROM submissions s WHERE status='pending_review' AND evaluation='manual'
              AND NOT EXISTS (SELECT 1 FROM manual_review_assignments a WHERE a.submission_id=s.id)),
          (SELECT count(*) FROM rating_rounds WHERE status IN ('awaiting_assignment','needs_review')),
          coalesce(u.username,''),coalesce(u.role,'')
          FROM (SELECT 1) LEFT JOIN manual_review_fallback f ON f.singleton=1 LEFT JOIN users u ON u.id=f.reviewer_id`).
			Scan(&out.Students, &out.Tasks, &out.Projects, &out.Drafts, &out.Feedback, &out.Waiting, &out.Ratings, &out.Fallback, &out.FallbackRole)
		if err != nil {
			return err
		}
		out.Capacity, err = readRows(ctx, tx, `SELECT id,json_extract(payload,'$.title'),payload,0 FROM content_records
            WHERE kind='projects' AND deleted=0 AND json_extract(payload,'$.evaluation')='rating'
            UNION ALL SELECT id,json_extract(payload,'$.title'),payload,1 FROM content_drafts
            WHERE kind='projects' AND deleted=0 AND json_extract(payload,'$.evaluation')='rating' ORDER BY 4,1`, func(rows *sql.Rows) (ratingCapacity, error) {
			var c ratingCapacity
			err := rows.Scan(&c.ID, &c.Title, &c.payload, &c.Draft)
			return c, err
		})
		if err != nil {
			return err
		}
		for i := range out.Capacity {
			c := &out.Capacity[i]
			var project struct {
				Rubric []struct {
					ID string `json:"id"`
				} `json:"rubric"`
			}
			if err := json.Unmarshal([]byte(c.payload), &project); err != nil {
				return err
			}
			for _, dim := range project.Rubric {
				c.Dimensions = append(c.Dimensions, dim.ID)
			}
			c.Eligible, err = eligibleCount(ctx, tx, c.payload, "")
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return respond(w, 200, out)
}
