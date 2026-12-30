-- The existing column permits only 3, so all existing rounds retain their original count.
ALTER TABLE rating_rounds DROP COLUMN required_count;
ALTER TABLE rating_rounds ADD COLUMN required_count INTEGER NOT NULL DEFAULT 3 CHECK(required_count BETWEEN 3 AND 9 AND required_count % 2 = 1);
