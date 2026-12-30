-- A package's immutable random ID also identifies its private file. Only the
-- current version of a channel can be downloaded without an admin token.
CREATE TABLE desktop_releases (
    id TEXT PRIMARY KEY CHECK (length(id)=32 AND id NOT GLOB '*[^0-9a-f]*'),
    platform TEXT NOT NULL CHECK (platform IN ('windows-x64','windows-x64-portable','macos-arm64')),
    version TEXT NOT NULL,
    filename TEXT NOT NULL,
    size INTEGER NOT NULL CHECK (size > 0),
    sha256 TEXT NOT NULL CHECK (length(sha256)=64),
    notes TEXT NOT NULL,
    published INTEGER NOT NULL DEFAULT 0 CHECK (published IN (0,1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE(platform,version)
);
CREATE UNIQUE INDEX desktop_release_current ON desktop_releases(platform) WHERE published=1;
