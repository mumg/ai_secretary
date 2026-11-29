ALTER TABLE communication_events ADD COLUMN ai_important boolean NOT NULL DEFAULT false;
ALTER TABLE tasks ADD COLUMN ai_important boolean NOT NULL DEFAULT false;
ALTER TABLE delegations ADD COLUMN ai_important boolean NOT NULL DEFAULT false;
ALTER TABLE meeting_results ADD COLUMN ai_important boolean NOT NULL DEFAULT false;

CREATE INDEX ix_events_ai_important ON communication_events (occurred_at DESC, id) WHERE ai_important AND event_type='email';
CREATE INDEX ix_tasks_ai_important ON tasks (created_at DESC, id) WHERE ai_important AND merged_into_id IS NULL;
CREATE INDEX ix_delegations_ai_important ON delegations (created_at DESC, id) WHERE ai_important;
CREATE INDEX ix_results_ai_important ON meeting_results (starts_at DESC, id) WHERE ai_important;
