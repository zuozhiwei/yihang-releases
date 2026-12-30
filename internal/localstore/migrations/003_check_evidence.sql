-- Empty means a legacy or unsuccessful run. Never infer a fingerprint later.
ALTER TABLE check_history ADD COLUMN worktree_digest TEXT NOT NULL DEFAULT '';
PRAGMA user_version = 3;
