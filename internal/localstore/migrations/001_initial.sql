CREATE TABLE settings (
  profile TEXT NOT NULL,
  key TEXT NOT NULL,
  value TEXT NOT NULL CHECK(json_valid(value)),
  PRIMARY KEY (profile, key)
);
CREATE TABLE check_history (
  id INTEGER PRIMARY KEY,
  profile TEXT NOT NULL,
  task_id TEXT NOT NULL,
  task_version INTEGER NOT NULL,
  rule_version INTEGER NOT NULL,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  result TEXT NOT NULL CHECK(json_valid(result))
);
CREATE INDEX check_history_task ON check_history(profile, task_id, id DESC);
PRAGMA user_version = 1;
