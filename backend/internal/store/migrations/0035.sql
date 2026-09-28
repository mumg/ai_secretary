ALTER TABLE meeting_results ADD COLUMN edited_at TIMESTAMPTZ;
ALTER TABLE meeting_results ADD COLUMN edit_revision INTEGER NOT NULL DEFAULT 0;
ALTER TABLE meeting_results ADD COLUMN auto_send_eligible BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE meeting_result_mailings (
    id UUID PRIMARY KEY,
    result_id UUID NOT NULL REFERENCES meeting_results(id) ON DELETE CASCADE,
    revision INTEGER NOT NULL,
    source_id VARCHAR(128) NOT NULL REFERENCES communication_sources(id),
    recipients JSONB NOT NULL,
    subject TEXT NOT NULL,
    body TEXT NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','SENDING','SENT','FAILED','UNKNOWN','CANCELLED')),
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    claimed_at TIMESTAMPTZ,
    sent_at TIMESTAMPTZ,
    error TEXT,
    UNIQUE(result_id, revision)
);
CREATE INDEX meeting_result_mailings_pending ON meeting_result_mailings(requested_at) WHERE status='PENDING';
CREATE TRIGGER realtime_change AFTER INSERT OR UPDATE OR DELETE ON meeting_result_mailings FOR EACH ROW EXECUTE FUNCTION improver_notify_change('results');
