ALTER TABLE chat_requests ADD COLUMN debug BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE chat_request_live ADD COLUMN debug_responses JSONB NOT NULL DEFAULT '[]'::jsonb;
