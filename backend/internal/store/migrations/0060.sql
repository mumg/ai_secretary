CREATE TABLE llm_connections (
    id TEXT PRIMARY KEY,
    label TEXT NOT NULL,
    provider TEXT NOT NULL,
    base_url TEXT NOT NULL,
    model TEXT NOT NULL,
    api_key_encrypted TEXT NOT NULL DEFAULT '',
    settings JSONB NOT NULL DEFAULT '{}',
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE llm_analysis_routes (
    id TEXT PRIMARY KEY,
    steps JSONB NOT NULL DEFAULT '[]',
    settings JSONB NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE llm_recent_requests ADD COLUMN connection_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE llm_recent_requests ADD COLUMN model TEXT NOT NULL DEFAULT '';
ALTER TABLE llm_recent_requests ADD COLUMN cascade_step INTEGER NOT NULL DEFAULT 1;

CREATE TABLE llm_cascade_waits (
 request_hash TEXT PRIMARY KEY,
 cascade_step INTEGER NOT NULL CHECK(cascade_step > 0),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
