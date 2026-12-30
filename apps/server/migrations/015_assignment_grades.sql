-- NULL preserves submissions made before grading, pending verification and
-- specialist ratings. Only the server may grant points for a verified revision.
ALTER TABLE submissions ADD COLUMN automatic_points INTEGER
    CHECK (automatic_points IN (0, 60, 100));
ALTER TABLE reviews ADD COLUMN scores BLOB;
