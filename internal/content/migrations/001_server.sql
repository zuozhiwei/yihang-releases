CREATE TABLE IF NOT EXISTS content_server_state (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    version INTEGER NOT NULL CHECK (version >= 0)
);
INSERT OR IGNORE INTO content_server_state (singleton, version) VALUES (1, 0);

CREATE TABLE IF NOT EXISTS content_records (
    kind TEXT NOT NULL CHECK (kind IN ('stages', 'courses', 'tasks', 'projects')),
    id TEXT NOT NULL,
    payload TEXT NOT NULL CHECK (json_valid(payload)),
    published_version INTEGER NOT NULL CHECK (published_version > 0),
    deleted INTEGER NOT NULL DEFAULT 0 CHECK (deleted IN (0, 1)),
    PRIMARY KEY (kind, id)
);
CREATE INDEX IF NOT EXISTS content_records_version ON content_records(published_version);
CREATE UNIQUE INDEX IF NOT EXISTS content_unique_work_id ON content_records(id) WHERE kind IN ('tasks', 'projects');

CREATE TABLE IF NOT EXISTS content_drafts (
    kind TEXT NOT NULL CHECK (kind IN ('stages', 'courses', 'tasks', 'projects')),
    id TEXT NOT NULL,
    payload TEXT CHECK (payload IS NULL OR json_valid(payload)),
    deleted INTEGER NOT NULL CHECK (deleted IN (0, 1)),
    PRIMARY KEY (kind, id),
    CHECK ((payload IS NULL) = deleted)
);

CREATE TABLE IF NOT EXISTS content_work_history (
    id TEXT NOT NULL,
    task_version INTEGER NOT NULL CHECK (task_version > 0),
    rule_version INTEGER NOT NULL CHECK (rule_version > 0),
    rubric_version INTEGER NOT NULL CHECK (rubric_version > 0),
    published_version INTEGER NOT NULL CHECK (published_version > 0),
    payload TEXT NOT NULL CHECK (json_valid(payload)),
    PRIMARY KEY (id, task_version)
);

CREATE TABLE IF NOT EXISTS content_releases (
    version INTEGER PRIMARY KEY CHECK (version > 0),
    published_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    changed_records INTEGER NOT NULL CHECK (changed_records > 0)
);
