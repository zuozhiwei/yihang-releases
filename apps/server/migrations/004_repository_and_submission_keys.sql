CREATE INDEX submissions_idempotency ON submissions(user_id,idempotency_key);
CREATE UNIQUE INDEX repository_independence ON repositories(user_id,repository COLLATE NOCASE);
