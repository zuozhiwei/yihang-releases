-- A single optional assignee for otherwise unclaimed manual coursework.
-- It applies to future tasks too. Never infer a grant from a username or role.
CREATE TABLE manual_review_fallback (
    singleton INTEGER PRIMARY KEY CHECK(singleton=1),
    reviewer_id TEXT NOT NULL REFERENCES users(id)
);
