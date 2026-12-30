ALTER TABLE notifications ADD COLUMN task_id TEXT NOT NULL DEFAULT '';
ALTER TABLE notifications ADD COLUMN organization_id TEXT REFERENCES organizations(id);
CREATE INDEX submissions_student_work ON submissions(user_id,task_id,task_version,created_at DESC,id DESC);
CREATE INDEX completions_work ON completions(task_id,task_version,user_id);
