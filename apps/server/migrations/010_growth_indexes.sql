-- Portfolios are projections of existing evidence. No duplicated scores or income.
CREATE INDEX team_confirmed_by_student ON team_duties(user_id,job_id) WHERE confirmed_at IS NOT NULL;
CREATE INDEX team_personal_activity ON team_events(job_id,cycle,kind,actor_id,revision);
