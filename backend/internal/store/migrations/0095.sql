-- Generation timing excludes slot wait, prompt processing and trailing usage.
-- Unknown historical timings remain unknown rather than inferred from latency.
ALTER TABLE llm_recent_requests ADD COLUMN generation_ms DOUBLE PRECISION;
ALTER TABLE llm_recent_requests ADD COLUMN generation_ms_estimated BOOLEAN NOT NULL DEFAULT false;
-- A routing hint is refreshed while queued, without binding model/credentials.
ALTER TABLE llm_recent_requests ADD COLUMN queue_key TEXT NOT NULL DEFAULT '';
UPDATE llm_recent_requests SET queue_key=connection_id WHERE connection_id<>'';
CREATE INDEX ix_llm_recent_provider_waiting ON llm_recent_requests(queue_key,priority,lease_until)
 WHERE outcome='pending' AND phase='waiting';
