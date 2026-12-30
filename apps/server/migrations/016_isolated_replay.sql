-- NULL keeps historical grades and synchronous file-only checks unchanged.
ALTER TABLE submissions ADD COLUMN replay TEXT CHECK (replay IS NULL OR json_valid(replay));
ALTER TABLE submissions ADD COLUMN replay_lease INTEGER NOT NULL DEFAULT 0;
CREATE INDEX replay_waiting ON submissions(created_at,id)
    WHERE status='verification_pending' AND replay IS NOT NULL;
