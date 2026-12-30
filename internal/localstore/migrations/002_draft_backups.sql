CREATE TABLE draft_backups (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  profile TEXT NOT NULL,
  key TEXT NOT NULL CHECK(key GLOB 'task/*'),
  value TEXT NOT NULL CHECK(json_valid(value)),
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX draft_backups_by_profile ON draft_backups(profile,id DESC);
PRAGMA user_version = 2;
