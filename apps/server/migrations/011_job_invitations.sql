-- At most one active or locked roster per job. Closing the round deletes its
-- invitations. New rounds issue fresh IDs, so old links cannot convey consent.
CREATE TABLE job_recruitments (
 job_id TEXT PRIMARY KEY REFERENCES team_jobs(id),
 status TEXT NOT NULL CHECK(status IN ('inviting','confirmed','claimed')),
 group_id TEXT REFERENCES organizations(id),
 group_title TEXT NOT NULL,
 new_group INTEGER NOT NULL CHECK(new_group IN (0,1)),
 team_size INTEGER NOT NULL CHECK(team_size BETWEEN 2 AND 30),
 created_at TEXT NOT NULL,
 CHECK(group_id IS NOT NULL OR (new_group=1 AND status<>'claimed'))
);
CREATE TABLE job_invitations (
 id TEXT PRIMARY KEY,
 job_id TEXT NOT NULL REFERENCES job_recruitments(job_id) ON DELETE CASCADE,
 user_id TEXT NOT NULL REFERENCES users(id),
 role TEXT NOT NULL CHECK(role IN ('member','leader')),
 status TEXT NOT NULL CHECK(status IN ('queued','pending','accepted','declined','removed')),
 backup INTEGER NOT NULL CHECK(backup IN (0,1)),
 position INTEGER NOT NULL,
 invited_revision INTEGER,
 invited_at TEXT, responded_at TEXT,
 UNIQUE(job_id,user_id), UNIQUE(job_id,position),
 CHECK(status NOT IN ('pending','accepted','declined') OR (invited_revision IS NOT NULL AND invited_at IS NOT NULL))
);
CREATE UNIQUE INDEX job_invitation_leader ON job_invitations(job_id) WHERE role='leader' AND status IN ('pending','accepted');
CREATE INDEX job_invitations_person ON job_invitations(user_id,status,job_id);
