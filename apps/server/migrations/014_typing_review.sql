-- Ordered server-issued CET4 headwords, retained only for the active round.
-- Pre-upgrade rounds have no word list and can still settle their scores.
ALTER TABLE typing_rounds ADD COLUMN study_words TEXT;

-- A headword stays stable when a later dictionary inserts or moves an entry.
-- Step 0 is a recent mistake. Steps 1..6 have increasing review intervals.
CREATE TABLE typing_reviews (
 user_id TEXT NOT NULL REFERENCES users(id),
 word TEXT NOT NULL,
 step INTEGER NOT NULL CHECK(step BETWEEN 0 AND 6),
 due_ms INTEGER NOT NULL,
 updated_ms INTEGER NOT NULL,
 PRIMARY KEY(user_id,word)
) WITHOUT ROWID;
