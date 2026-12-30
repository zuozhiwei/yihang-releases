-- A commission references one group. Course assignments and personal XP stay independent.
CREATE TABLE team_jobs (
 id TEXT PRIMARY KEY,
 publisher_id TEXT NOT NULL REFERENCES users(id),
 terms TEXT NOT NULL CHECK(json_valid(terms)),
 project_title TEXT NOT NULL DEFAULT '',
 status TEXT NOT NULL CHECK(status IN ('open','planning','working','submitted','changes_requested','accepted','cancelled')),
 group_id TEXT REFERENCES organizations(id),
 leader_id TEXT REFERENCES users(id),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision>0),
 cycle INTEGER NOT NULL DEFAULT 1,
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 CHECK((status IN ('open','cancelled') AND group_id IS NULL AND leader_id IS NULL)
    OR (status NOT IN ('open','cancelled') AND group_id IS NOT NULL AND leader_id IS NOT NULL AND leader_id<>publisher_id))
);
CREATE INDEX team_jobs_group ON team_jobs(group_id,updated_at);
CREATE INDEX team_jobs_publisher ON team_jobs(publisher_id,updated_at);
CREATE INDEX team_jobs_board ON team_jobs(status,updated_at);
CREATE INDEX members_by_user ON members(user_id,organization_id,role);

CREATE TABLE team_duties (
 job_id TEXT NOT NULL REFERENCES team_jobs(id),
 user_id TEXT NOT NULL REFERENCES users(id),
 duty TEXT NOT NULL,
 milestones TEXT NOT NULL CHECK(json_valid(milestones)),
 share_fen INTEGER NOT NULL CHECK(share_fen>=0),
 confirmed_at TEXT,
 evidence TEXT CHECK(evidence IS NULL OR (confirmed_at IS NOT NULL AND json_valid(evidence))),
 PRIMARY KEY(job_id,user_id)
);

-- Delivery snapshots include the exact breakdown and evidence as of handoff.
-- Reviews are separate append-only rows, one decision for each version.
CREATE TABLE team_deliveries (
 job_id TEXT NOT NULL REFERENCES team_jobs(id), version INTEGER NOT NULL CHECK(version>0),
 sha TEXT NOT NULL, snapshot TEXT NOT NULL CHECK(json_valid(snapshot)),
 PRIMARY KEY(job_id,version), UNIQUE(job_id,sha)
);
CREATE TABLE team_reviews (
 job_id TEXT NOT NULL, version INTEGER NOT NULL,
 reviewer_id TEXT NOT NULL REFERENCES users(id),
 review TEXT NOT NULL CHECK(json_valid(review)),
 PRIMARY KEY(job_id,version), FOREIGN KEY(job_id,version) REFERENCES team_deliveries(job_id,version)
);
CREATE TABLE team_events (
 job_id TEXT NOT NULL REFERENCES team_jobs(id), revision INTEGER NOT NULL, cycle INTEGER NOT NULL,
 actor_id TEXT NOT NULL REFERENCES users(id), kind TEXT NOT NULL, message TEXT NOT NULL, created_at TEXT NOT NULL,
 PRIMARY KEY(job_id,revision)
);
ALTER TABLE notifications ADD COLUMN job_id TEXT REFERENCES team_jobs(id);
CREATE INDEX notifications_by_job ON notifications(job_id) WHERE job_id IS NOT NULL;
