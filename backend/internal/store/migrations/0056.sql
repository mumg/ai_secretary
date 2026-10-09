CREATE TABLE llm_analysis_steps (
    scope_id UUID NOT NULL,
    purpose TEXT NOT NULL,
    stage TEXT NOT NULL,
    item_key TEXT NOT NULL,
    input_hash TEXT NOT NULL,
    result JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (scope_id, purpose, stage, item_key)
);
CREATE INDEX ix_llm_analysis_steps_updated ON llm_analysis_steps(updated_at DESC);

CREATE TABLE llm_analysis_runs (
    scope_id UUID NOT NULL,
    purpose TEXT NOT NULL,
    subject TEXT NOT NULL DEFAULT '',
    current_stage TEXT NOT NULL DEFAULT 'notes',
    current_key TEXT NOT NULL DEFAULT '0',
    status TEXT NOT NULL DEFAULT 'running',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (scope_id, purpose)
);
CREATE INDEX ix_llm_analysis_runs_updated ON llm_analysis_runs(updated_at DESC);
