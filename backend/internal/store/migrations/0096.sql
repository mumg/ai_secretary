-- Operational telemetry only: no source content, titles, addresses or prompts.
CREATE TABLE worker_watchdog_instances (
 id UUID PRIMARY KEY,
 started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 state TEXT NOT NULL,
 reason TEXT NOT NULL DEFAULT '',
 state_since TIMESTAMPTZ NOT NULL DEFAULT now(),
 workers JSONB NOT NULL DEFAULT '[]',
 metrics JSONB NOT NULL DEFAULT '{}'
);
CREATE INDEX ix_worker_watchdog_heartbeat ON worker_watchdog_instances(heartbeat_at);
