-- Failed exchanges are independent of processing transactions and live debugging.
CREATE TABLE llm_error_exchanges (
    id BIGSERIAL PRIMARY KEY,
    request_id BIGINT REFERENCES llm_recent_requests(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    request_type TEXT NOT NULL,
    model TEXT NOT NULL,
    outcome TEXT NOT NULL,
    exchange JSONB NOT NULL
);
CREATE INDEX llm_error_exchanges_request_idx ON llm_error_exchanges(request_id,id DESC);
CREATE INDEX llm_error_exchanges_created_idx ON llm_error_exchanges(created_at);
