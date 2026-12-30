-- Historical messages may still show the old login name. Only its owner can reclaim it.
CREATE TABLE previous_usernames (
  username TEXT PRIMARY KEY COLLATE NOCASE,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE
);
