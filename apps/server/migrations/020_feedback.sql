CREATE TABLE feedback_reports (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL CHECK(kind IN ('crash','ui','manual')),
    version TEXT NOT NULL,
    platform TEXT NOT NULL,
    area TEXT NOT NULL,
    category TEXT NOT NULL,
    occurred_at TEXT NOT NULL,
    frames TEXT NOT NULL,
    description TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'new' CHECK(status IN ('new','investigating','resolved')),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX feedback_created ON feedback_reports(created_at);
CREATE INDEX feedback_fingerprint ON feedback_reports(fingerprint);
CREATE INDEX feedback_status ON feedback_reports(status,created_at);
