package localstore

import (
	"context"
	"encoding/json"
)

// TaskState stays inside the desktop process. The view receives only status.
type TaskState struct {
	TaskID string
	Draft  json.RawMessage
	Latest *Check
}

func (s *Store) TaskStates(ctx context.Context, profile string) ([]TaskState, error) {
	rows, err := s.DB.QueryContext(ctx, `WITH tasks AS (
		SELECT substr(key,6) AS id FROM settings WHERE profile=? AND key GLOB 'task/*'
		UNION SELECT task_id FROM check_history WHERE profile=?
	)
	SELECT t.id,COALESCE(d.value,'{}'),COALESCE(h.task_version,0),COALESCE(h.rule_version,0),
		COALESCE(strftime('%Y-%m-%dT%H:%M:%fZ',h.created_at),''),COALESCE(h.result,'[]'),COALESCE(h.worktree_digest,'')
	FROM tasks t LEFT JOIN settings d ON d.profile=? AND d.key='task/'||t.id
	LEFT JOIN check_history h ON h.id=(SELECT id FROM check_history WHERE profile=? AND task_id=t.id ORDER BY id DESC LIMIT 1)
	ORDER BY t.id`, profile, profile, profile, profile)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var states []TaskState
	for rows.Next() {
		var state TaskState
		var draft, result string
		var latest Check
		if err := rows.Scan(&state.TaskID, &draft, &latest.TaskVersion, &latest.RuleVersion, &latest.CreatedAt, &result, &latest.WorktreeDigest); err != nil {
			return nil, err
		}
		state.Draft = json.RawMessage(draft)
		if latest.CreatedAt != "" {
			latest.Result = json.RawMessage(result)
			state.Latest = &latest
		}
		states = append(states, state)
	}
	return states, rows.Err()
}
