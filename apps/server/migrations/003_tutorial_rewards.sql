ALTER TABLE progress ADD COLUMN tutorial_completed_at TEXT;
DROP INDEX xp_first;
CREATE UNIQUE INDEX xp_first ON xp_ledger(user_id,task_id,reward_type)
 WHERE reward_type IN ('first_completion','tutorial_completed');
