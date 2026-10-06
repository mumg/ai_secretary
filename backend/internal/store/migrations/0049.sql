CREATE TABLE llm_metrics (
    hour timestamptz NOT NULL,
    provider text NOT NULL,
    model text NOT NULL,
    request_type text NOT NULL,
    outcome text NOT NULL,
    attempts bigint NOT NULL DEFAULT 0,
    duration_ms double precision NOT NULL DEFAULT 0,
    wait_ms double precision NOT NULL DEFAULT 0,
    input_bytes bigint NOT NULL DEFAULT 0,
    output_bytes bigint NOT NULL DEFAULT 0,
    http_requests bigint NOT NULL DEFAULT 0,
    PRIMARY KEY(hour, provider, model, request_type, outcome)
);
