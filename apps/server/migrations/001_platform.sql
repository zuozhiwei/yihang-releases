CREATE TABLE users (
 id TEXT PRIMARY KEY,
 username TEXT COLLATE NOCASE UNIQUE,
 password_hash TEXT,
 role TEXT NOT NULL DEFAULT 'student' CHECK(role IN ('guest','student','mentor','admin')),
 merged_into TEXT REFERENCES users(id),
 github_id INTEGER UNIQUE,
 github_login TEXT,
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
 CHECK((role='guest' AND username IS NULL AND password_hash IS NULL) OR (role<>'guest' AND username IS NOT NULL AND password_hash IS NOT NULL))
);
CREATE TABLE sessions (
 token_hash TEXT PRIMARY KEY,
 user_id TEXT NOT NULL REFERENCES users(id),
 expires_at INTEGER NOT NULL
);
CREATE INDEX sessions_user ON sessions(user_id);
CREATE TABLE audit (
 id INTEGER PRIMARY KEY, actor_id TEXT REFERENCES users(id), action TEXT NOT NULL,
 target TEXT NOT NULL, detail TEXT NOT NULL DEFAULT '',
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE TABLE progress (
 user_id TEXT NOT NULL REFERENCES users(id), task_id TEXT NOT NULL, task_version INTEGER NOT NULL,
 updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
 PRIMARY KEY (user_id, task_id)
);
CREATE TABLE completions (
 user_id TEXT NOT NULL REFERENCES users(id), task_id TEXT NOT NULL, task_version INTEGER NOT NULL,
 completed_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
 PRIMARY KEY (user_id, task_id, task_version)
);
CREATE TABLE xp_ledger (
 id INTEGER PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), task_id TEXT NOT NULL,
 reward_type TEXT NOT NULL, amount INTEGER NOT NULL, reason TEXT NOT NULL,
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE UNIQUE INDEX xp_first ON xp_ledger(user_id,task_id,reward_type) WHERE reward_type='first_completion';
CREATE INDEX xp_by_user ON xp_ledger(user_id);
CREATE TABLE repositories (
 user_id TEXT NOT NULL REFERENCES users(id), scope TEXT NOT NULL CHECK(scope IN ('stage','project')),
 scope_id TEXT NOT NULL, repository TEXT NOT NULL, directory TEXT NOT NULL DEFAULT '',
 PRIMARY KEY(user_id, scope, scope_id)
);
CREATE TABLE submissions (
 id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), origin_user_id TEXT NOT NULL REFERENCES users(id),
 idempotency_key TEXT NOT NULL, request_hash TEXT NOT NULL, task_id TEXT NOT NULL,
 task_version INTEGER NOT NULL, rule_version INTEGER NOT NULL, rubric_version INTEGER NOT NULL,
 snapshot BLOB NOT NULL, evaluation TEXT NOT NULL CHECK(evaluation IN ('auto','manual','rating')),
 repository TEXT NOT NULL, repository_id INTEGER, commit_sha TEXT NOT NULL, directory TEXT NOT NULL,
 pr_url TEXT NOT NULL DEFAULT '', pr_repository_id INTEGER, source_url TEXT NOT NULL,
 commit_message TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL, ai_notes TEXT NOT NULL, self_test BLOB,
 status TEXT NOT NULL CHECK(status IN ('verification_pending','pending_review','changes_requested','passed','rating_pending')),
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
 UNIQUE(origin_user_id, idempotency_key)
);
CREATE INDEX submissions_user ON submissions(user_id,created_at);
CREATE INDEX submissions_task ON submissions(task_id,status);
CREATE TABLE reviews (
 submission_id TEXT PRIMARY KEY REFERENCES submissions(id), reviewer_id TEXT NOT NULL REFERENCES users(id),
 decision TEXT NOT NULL CHECK(decision IN ('passed','changes_requested')), feedback TEXT NOT NULL,
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE TABLE mentors (
 student_id TEXT NOT NULL REFERENCES users(id), mentor_id TEXT NOT NULL REFERENCES users(id),
 requested_by TEXT NOT NULL REFERENCES users(id), status TEXT NOT NULL CHECK(status IN ('pending','confirmed','ended')),
 PRIMARY KEY(student_id,mentor_id), CHECK(student_id<>mentor_id)
);
CREATE TABLE organizations (
 id TEXT PRIMARY KEY, owner_id TEXT NOT NULL REFERENCES users(id),
 kind TEXT NOT NULL CHECK(kind IN ('class','group')), title TEXT NOT NULL, invite_code TEXT NOT NULL UNIQUE,
 project_id TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT ''
);
CREATE TABLE members (
 organization_id TEXT NOT NULL REFERENCES organizations(id),
 user_id TEXT NOT NULL REFERENCES users(id), role TEXT NOT NULL CHECK(role IN ('owner','member','leader')),
 duty TEXT NOT NULL DEFAULT '', PRIMARY KEY(organization_id,user_id)
);
CREATE TABLE assignments (
 organization_id TEXT NOT NULL REFERENCES organizations(id), task_id TEXT NOT NULL,
 task_version INTEGER NOT NULL, PRIMARY KEY(organization_id,task_id)
);
CREATE TABLE comments (
 id INTEGER PRIMARY KEY, submission_id TEXT NOT NULL REFERENCES submissions(id),
 user_id TEXT NOT NULL REFERENCES users(id), body TEXT NOT NULL, idempotency_key TEXT NOT NULL,
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
 UNIQUE(user_id,submission_id,idempotency_key)
);
CREATE INDEX comments_submission ON comments(submission_id,id);
CREATE TABLE notifications (
 id INTEGER PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), kind TEXT NOT NULL,
 message TEXT NOT NULL, submission_id TEXT REFERENCES submissions(id), read_at TEXT,
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX notifications_user ON notifications(user_id,id);
CREATE TABLE rating_qualifications (
 user_id TEXT NOT NULL REFERENCES users(id), dimension TEXT NOT NULL,
 PRIMARY KEY(user_id,dimension)
);
CREATE TABLE rating_rounds (
 id TEXT PRIMARY KEY, submission_id TEXT NOT NULL UNIQUE REFERENCES submissions(id),
 status TEXT NOT NULL CHECK(status IN ('awaiting_assignment','collecting','needs_review','effective','not_passed')),
 required_count INTEGER NOT NULL DEFAULT 3 CHECK(required_count=3), resolution TEXT NOT NULL DEFAULT '',
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE TABLE rating_assignments (
 round_id TEXT NOT NULL REFERENCES rating_rounds(id), reviewer_id TEXT NOT NULL REFERENCES users(id),
 PRIMARY KEY(round_id, reviewer_id)
);
CREATE TABLE rating_scores (
 round_id TEXT NOT NULL, reviewer_id TEXT NOT NULL, scores BLOB NOT NULL, evidence TEXT NOT NULL,
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
 PRIMARY KEY(round_id,reviewer_id),
 FOREIGN KEY(round_id,reviewer_id) REFERENCES rating_assignments(round_id,reviewer_id)
);
CREATE TABLE abilities (
 round_id TEXT NOT NULL REFERENCES rating_rounds(id), dimension TEXT NOT NULL, level INTEGER CHECK(level BETWEEN 1 AND 5),
 conclusion TEXT NOT NULL CHECK(conclusion IN ('passed','not_passed','not_evaluated')),

 evidence TEXT NOT NULL, revoked_at TEXT, revoked_reason TEXT,
 earned_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
 PRIMARY KEY(round_id, dimension)
);
CREATE TABLE github_device (
 id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), device_code TEXT NOT NULL,
 expires_at INTEGER NOT NULL, next_poll INTEGER NOT NULL, interval_seconds INTEGER NOT NULL
);
