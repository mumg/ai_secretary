CREATE TABLE chat_request_live (
    request_id UUID PRIMARY KEY REFERENCES chat_requests(id) ON DELETE CASCADE,
    revision BIGINT NOT NULL DEFAULT 0,
    stage TEXT NOT NULL DEFAULT 'queued',
    message TEXT NOT NULL DEFAULT '',
    steps JSONB NOT NULL DEFAULT '[]',
    sources JSONB NOT NULL DEFAULT '[]',
    partial_answer TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO chat_request_live(request_id)
SELECT id FROM chat_requests WHERE status IN ('PENDING', 'PROCESSING');
