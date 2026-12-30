-- Only the accepted delivery can set amounts. This also covers jobs reviewed
-- before the upgrade. Do not copy mutable organization or duty information.
CREATE VIEW accepted_team_shares AS
 SELECT d.job_id, d.version, m.value->>'userId' AS user_id, m.value->>'shareFen' AS amount_fen
 FROM team_reviews r
 JOIN team_deliveries d USING(job_id,version)
 JOIN json_each(d.snapshot,'$.members') m
 WHERE r.review->>'decision'='accepted' AND m.value->>'shareFen'>0;

CREATE TABLE team_payouts (
 job_id TEXT NOT NULL, version INTEGER NOT NULL,
 user_id TEXT NOT NULL REFERENCES users(id),
 amount_fen INTEGER NOT NULL CHECK(typeof(amount_fen)='integer' AND amount_fen BETWEEN 1 AND 100000000),
 PRIMARY KEY(job_id,user_id),
 FOREIGN KEY(job_id,version) REFERENCES team_reviews(job_id,version)
);
INSERT INTO team_payouts(job_id,version,user_id,amount_fen)
 SELECT job_id,version,user_id,amount_fen FROM accepted_team_shares;

-- One full payment per member. Correction creates another attempt after a
-- dispute. Neither a recorded payment nor its response is ever overwritten.
CREATE TABLE team_payments (
 job_id TEXT NOT NULL, user_id TEXT NOT NULL, attempt INTEGER NOT NULL CHECK(attempt>0),
 method TEXT NOT NULL CHECK(method IN ('bank','wechat','alipay','cash','other')),
 paid_at TEXT NOT NULL, note TEXT NOT NULL CHECK(length(note)<=200), recorded_at TEXT NOT NULL,
 PRIMARY KEY(job_id,user_id,attempt),
 FOREIGN KEY(job_id,user_id) REFERENCES team_payouts(job_id,user_id)
);
CREATE TABLE team_receipts (
 job_id TEXT NOT NULL, user_id TEXT NOT NULL, attempt INTEGER NOT NULL,
 status TEXT NOT NULL CHECK(status IN ('confirmed','disputed')),
 reason TEXT NOT NULL CHECK((status='confirmed' AND reason='') OR (status='disputed' AND length(reason) BETWEEN 1 AND 500)),
 responded_at TEXT NOT NULL,
 PRIMARY KEY(job_id,user_id,attempt),
 FOREIGN KEY(job_id,user_id,attempt) REFERENCES team_payments(job_id,user_id,attempt)
);

CREATE VIEW team_payout_progress AS
 SELECT p.job_id, p.user_id, p.amount_fen, COALESCE(t.attempt,0) AS attempt,
        COALESCE(r.status,CASE WHEN t.attempt IS NULL THEN 'pending' ELSE 'recorded' END) AS status
 FROM team_payouts p
 LEFT JOIN team_payments t ON t.job_id=p.job_id AND t.user_id=p.user_id
    AND t.attempt=(SELECT MAX(h.attempt) FROM team_payments h WHERE h.job_id=p.job_id AND h.user_id=p.user_id)
 LEFT JOIN team_receipts r ON r.job_id=t.job_id AND r.user_id=t.user_id AND r.attempt=t.attempt;
