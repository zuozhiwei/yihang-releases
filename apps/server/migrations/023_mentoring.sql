-- A pair may meet again after graduation. Keep every graduation even if
-- the mutable, directed relationship row is reused for a later request.
CREATE TABLE mentor_graduations (
    id INTEGER PRIMARY KEY,
    student_id TEXT NOT NULL REFERENCES users(id),
    mentor_id TEXT NOT NULL REFERENCES users(id),
    student_xp INTEGER NOT NULL,
    mentor_xp INTEGER NOT NULL,
    graduated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX graduates_student ON mentor_graduations(student_id,id);
CREATE INDEX graduates_mentor ON mentor_graduations(mentor_id,id);
CREATE INDEX mentors_by_mentor ON mentors(mentor_id,status,student_id);

-- Appointed ordinary reviewers have authority only over the named task.
-- They have no special privileges for ratings or organization management.
CREATE TABLE course_reviewers (
    task_id TEXT NOT NULL,
    reviewer_id TEXT NOT NULL REFERENCES users(id),
    PRIMARY KEY(task_id,reviewer_id)
);
CREATE INDEX courses_by_reviewer ON course_reviewers(reviewer_id,task_id);
CREATE TABLE manual_review_assignments (
    submission_id TEXT NOT NULL REFERENCES submissions(id),
    reviewer_id TEXT NOT NULL REFERENCES users(id),
    source TEXT NOT NULL CHECK(source IN ('mentor','peer','course')),
    PRIMARY KEY(submission_id,reviewer_id)
);
CREATE INDEX manual_reviews_by_user ON manual_review_assignments(reviewer_id,submission_id);
CREATE INDEX manual_review_pending ON submissions(user_id,task_id,task_version)
    WHERE status='pending_review' AND evaluation='manual';
CREATE INDEX completion_by_task ON completions(task_id,task_version,user_id);
CREATE INDEX submission_alerts ON notifications(submission_id,kind,user_id) WHERE submission_id IS NOT NULL;
