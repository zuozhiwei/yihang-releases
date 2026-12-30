-- One public download per platform. When both legacy channels are live,
-- keep the preview on the homepage and retain the previous file for rollback.
UPDATE desktop_releases AS previous
SET published=0
WHERE previous.published=1 AND previous.preview=0 AND EXISTS (
    SELECT 1 FROM desktop_releases AS current
    WHERE current.platform=previous.platform AND current.published=1 AND current.preview=1
);
DROP INDEX desktop_release_current;
CREATE UNIQUE INDEX desktop_release_current ON desktop_releases(platform) WHERE published=1;
