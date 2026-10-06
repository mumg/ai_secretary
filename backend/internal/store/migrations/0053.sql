ALTER TABLE llm_recent_requests
    ADD COLUMN phase TEXT NOT NULL DEFAULT 'running';

UPDATE llm_recent_requests SET phase='waiting'
WHERE outcome='pending' AND input_bytes=0;
