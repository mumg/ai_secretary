-- Automatic conversation checkpoints never replace original chat messages.
CREATE TABLE chat_session_compactions (
 session_id UUID PRIMARY KEY REFERENCES chat_sessions(id) ON DELETE CASCADE,
 cursor JSONB NOT NULL,
 source_digest TEXT NOT NULL,
 notes JSONB NOT NULL,
 model TEXT NOT NULL,
 revision BIGINT NOT NULL DEFAULT 1 CHECK (revision>0),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
