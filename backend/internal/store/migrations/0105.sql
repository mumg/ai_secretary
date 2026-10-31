ALTER TABLE chat_requests ADD COLUMN attachments JSONB NOT NULL DEFAULT '[]';
CREATE TABLE chat_session_files (
 session_id UUID NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
 file_id UUID NOT NULL REFERENCES plugin_files(id) ON DELETE CASCADE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(session_id,file_id)
);
CREATE TABLE chat_file_text (
 file_id UUID PRIMARY KEY REFERENCES plugin_files(id) ON DELETE CASCADE,
 text TEXT NOT NULL,
 truncated BOOLEAN NOT NULL DEFAULT false
);
