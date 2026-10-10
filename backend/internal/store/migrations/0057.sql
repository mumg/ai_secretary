ALTER TABLE llm_recent_requests
    ADD COLUMN retry_kind TEXT NOT NULL DEFAULT '',
    ADD COLUMN retry_id UUID;
