-- One active round per learner. Starting again invalidates the old round.
-- Only the lengths of the assigned words are needed to validate a finish.
CREATE TABLE typing_rounds (
 user_id TEXT PRIMARY KEY REFERENCES users(id),
 id TEXT NOT NULL UNIQUE,
 deck TEXT NOT NULL CHECK(deck IN ('cet4','code')),
 started_ms INTEGER NOT NULL,
 lengths BLOB NOT NULL
);
CREATE INDEX typing_round_time ON typing_rounds(started_ms);

-- A personal speed record, independent of course progress and XP.
CREATE TABLE typing_best (
 user_id TEXT NOT NULL REFERENCES users(id),
 deck TEXT NOT NULL CHECK(deck IN ('cet4','code')),
 correct INTEGER NOT NULL CHECK(correct>0),
 errors INTEGER NOT NULL CHECK(errors>=0),
 words INTEGER NOT NULL CHECK(words>=0),
 achieved_ms INTEGER NOT NULL,
 PRIMARY KEY(user_id,deck)
);
CREATE INDEX typing_leaders ON typing_best(deck,correct DESC,errors,achieved_ms,user_id);
