CREATE TABLE IF NOT EXISTS content_cache_state (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    version INTEGER NOT NULL CHECK (version >= 0),
    has_preview INTEGER NOT NULL CHECK (has_preview IN (0, 1))
);
INSERT OR IGNORE INTO content_cache_state(singleton, version, has_preview) VALUES (1, 0, 0);

CREATE TABLE IF NOT EXISTS content_cache_records (
    kind TEXT NOT NULL CHECK (kind IN ('stages', 'courses', 'tasks', 'projects')),
    id TEXT NOT NULL,
    payload TEXT NOT NULL CHECK (json_valid(payload)),
    PRIMARY KEY (kind, id)
);
