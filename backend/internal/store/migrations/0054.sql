ALTER TABLE communication_sources
    ADD COLUMN sync_failure_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN sync_in_progress BOOLEAN NOT NULL DEFAULT false;

UPDATE communication_sources SET sync_in_progress=true
WHERE enabled AND source_type IN ('imap', 'exchange');

CREATE INDEX ix_events_unfinished_mail_order ON communication_events (source_id, occurred_at, id)
WHERE event_type='email' AND analysis_state NOT IN ('COMPLETED','IGNORED','SKIPPED','FAILED');
