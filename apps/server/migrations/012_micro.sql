CREATE TABLE micro_answers (
 user_id TEXT NOT NULL REFERENCES users(id),
 task_id TEXT NOT NULL,
 task_version INTEGER NOT NULL,
 question_index INTEGER NOT NULL CHECK(question_index BETWEEN 0 AND 5),
 solved INTEGER NOT NULL CHECK(solved IN (0,1)),
 needs_retry INTEGER NOT NULL CHECK(needs_retry IN (0,1)),
 updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
 PRIMARY KEY(user_id,task_id,task_version,question_index)
);
