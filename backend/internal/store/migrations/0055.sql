CREATE TABLE external_document_analysis_steps (
    event_id UUID NOT NULL REFERENCES communication_events(id) ON DELETE CASCADE,
    reference TEXT NOT NULL,
    content_hash TEXT NOT NULL,
    stage VARCHAR(24) NOT NULL,
    item_key TEXT NOT NULL,
    result TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (event_id, reference, stage, item_key)
);

CREATE TABLE external_document_analysis_runs (
    event_id UUID NOT NULL REFERENCES communication_events(id) ON DELETE CASCADE,
    reference TEXT NOT NULL,
    title TEXT NOT NULL,
    content_hash TEXT NOT NULL,
    total_notes INTEGER NOT NULL,
    current_stage VARCHAR(24) NOT NULL DEFAULT 'notes',
    current_key TEXT NOT NULL DEFAULT '0',
    status VARCHAR(24) NOT NULL DEFAULT 'running',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (event_id, reference)
);
CREATE INDEX ix_document_analysis_recent ON external_document_analysis_runs(updated_at DESC);
