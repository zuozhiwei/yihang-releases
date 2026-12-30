-- SQLite cannot extend a CHECK constraint in place. Preserve the release
-- IDs used in existing download URLs, the old local copies and their signatures.
CREATE TABLE desktop_releases_next (
    id TEXT PRIMARY KEY CHECK (length(id)=32 AND id NOT GLOB '*[^0-9a-f]*'),
    platform TEXT NOT NULL CHECK (platform IN ('windows-x64','windows-x64-portable','macos-arm64','macos-x64')),
    version TEXT NOT NULL,
    filename TEXT NOT NULL,
    size INTEGER NOT NULL CHECK (size > 0),
    sha256 TEXT NOT NULL CHECK (length(sha256)=64),
    notes TEXT NOT NULL,
    published INTEGER NOT NULL DEFAULT 0 CHECK (published IN (0,1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    signature TEXT NOT NULL DEFAULT '',
    preview INTEGER GENERATED ALWAYS AS
      (instr(substr(version,1,instr(version||'+','+')-1),'-') > 0) VIRTUAL,
    github INTEGER NOT NULL DEFAULT 0 CHECK (github IN (0,1)),
    local_copy INTEGER NOT NULL DEFAULT 1 CHECK (local_copy IN (0,1) AND (local_copy=1 OR github=1)),
    UNIQUE(platform,version)
);
INSERT INTO desktop_releases_next
    (rowid,id,platform,version,filename,size,sha256,notes,published,created_at,signature,github,local_copy)
SELECT rowid,id,platform,version,filename,size,sha256,notes,published,created_at,signature,github,local_copy
FROM desktop_releases;
DROP TABLE desktop_releases;
ALTER TABLE desktop_releases_next RENAME TO desktop_releases;
CREATE UNIQUE INDEX desktop_release_current ON desktop_releases(platform) WHERE published=1;
