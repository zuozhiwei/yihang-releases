CREATE TABLE lesson_reading (
    user_id TEXT NOT NULL REFERENCES users(id),
    task_id TEXT NOT NULL, task_version INTEGER NOT NULL,
    course_id TEXT NOT NULL, completed INTEGER NOT NULL CHECK(completed IN (0,1)),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    PRIMARY KEY (user_id, task_id, task_version, course_id)
);
CREATE TABLE learning_checks (
    user_id TEXT NOT NULL REFERENCES users(id),
    task_id TEXT NOT NULL, report TEXT NOT NULL CHECK(json_valid(report)),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    PRIMARY KEY (user_id,task_id)
);
