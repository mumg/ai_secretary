-- Model references are presentation metadata, never authority to read an object.
CREATE TABLE chat_model_references (
 id bigserial PRIMARY KEY,
 session_id uuid NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
 canonical_id uuid NOT NULL,
 UNIQUE(session_id,canonical_id)
);
