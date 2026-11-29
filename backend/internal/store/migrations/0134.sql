ALTER TABLE communication_events ADD COLUMN manual_important boolean;
ALTER TABLE tasks ADD COLUMN manual_important boolean;
ALTER TABLE delegations ADD COLUMN manual_important boolean;
ALTER TABLE meeting_results ADD COLUMN manual_important boolean;

DROP INDEX ix_events_ai_important, ix_tasks_ai_important, ix_delegations_ai_important, ix_results_ai_important;
CREATE INDEX ix_events_important ON communication_events (occurred_at DESC, id) WHERE COALESCE(manual_important, ai_important) AND event_type='email';
CREATE INDEX ix_tasks_important ON tasks (created_at DESC, id) WHERE COALESCE(manual_important, ai_important) AND merged_into_id IS NULL;
CREATE INDEX ix_delegations_important ON delegations (created_at DESC, id) WHERE COALESCE(manual_important, ai_important);
CREATE INDEX ix_results_important ON meeting_results (starts_at DESC, id) WHERE COALESCE(manual_important, ai_important);
