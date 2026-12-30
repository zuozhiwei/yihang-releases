CREATE TABLE questions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  parent INTEGER REFERENCES questions(id) ON DELETE CASCADE,
  author TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  title TEXT NOT NULL,
  body TEXT NOT NULL,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  CHECK ((parent IS NULL) = (title <> ''))
);
CREATE INDEX questions_parent ON questions(parent,id);
CREATE INDEX questions_author ON questions(author,parent,id);
