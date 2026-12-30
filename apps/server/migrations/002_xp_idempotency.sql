ALTER TABLE xp_ledger ADD COLUMN idempotency_key TEXT;
CREATE UNIQUE INDEX xp_adjust_idempotency ON xp_ledger(idempotency_key) WHERE idempotency_key IS NOT NULL;
