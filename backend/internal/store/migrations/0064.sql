-- Settings saves enqueue work without locking or scanning the mail archive.
CREATE TABLE analysis_filter_jobs (
    id bigserial PRIMARY KEY,
    cursor_id uuid,
    stats jsonb NOT NULL DEFAULT '{"scanned":0,"skipped":0,"ignored":0,"requeued":0}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);
