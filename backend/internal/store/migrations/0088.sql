-- Trusted original correspondence supplies vocabulary independently of LLM analysis.
CREATE TABLE terminology_message_imports (
    event_id UUID PRIMARY KEY REFERENCES communication_events(id) ON DELETE CASCADE,
    fingerprint TEXT NOT NULL,
    indexed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE terminology_message_evidence (
    term_id UUID NOT NULL REFERENCES terminology_terms(id) ON DELETE CASCADE,
    event_id UUID NOT NULL REFERENCES communication_events(id) ON DELETE CASCADE,
    event_version TEXT NOT NULL,
    snippet TEXT NOT NULL,
    active BOOLEAN NOT NULL DEFAULT true,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(term_id,event_id)
);
CREATE INDEX terminology_message_evidence_event ON terminology_message_evidence(event_id);

ALTER TABLE terminology_terms DROP CONSTRAINT terminology_terms_origin_check;
ALTER TABLE terminology_terms ADD CONSTRAINT terminology_terms_origin_check CHECK (origin IN ('document','manual','correspondence'));

CREATE INDEX communication_events_terminology_import ON communication_events(created_at,id) WHERE event_type IN ('email','message');
