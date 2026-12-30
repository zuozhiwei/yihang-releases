-- Exclude build metadata before detecting a prerelease. Old URLs and IDs stay valid.
ALTER TABLE desktop_releases ADD COLUMN preview INTEGER GENERATED ALWAYS AS
  (instr(substr(version,1,instr(version||'+','+')-1),'-') > 0) VIRTUAL;
DROP INDEX desktop_release_current;
CREATE UNIQUE INDEX desktop_release_current ON desktop_releases(platform,preview) WHERE published=1;
