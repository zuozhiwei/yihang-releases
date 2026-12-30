-- Existing signed packages can also have a GitHub mirror during the transition.
-- Remote-only records have no .bin file to copy into a local backup.
ALTER TABLE desktop_releases ADD COLUMN github INTEGER NOT NULL DEFAULT 0 CHECK (github IN (0,1));
ALTER TABLE desktop_releases ADD COLUMN local_copy INTEGER NOT NULL DEFAULT 1 CHECK (local_copy IN (0,1) AND (local_copy=1 OR github=1));
