ALTER TABLE chat_sessions ADD COLUMN context_type TEXT NOT NULL DEFAULT '';
ALTER TABLE chat_sessions ADD COLUMN context_id UUID;
CREATE INDEX chat_sessions_object ON chat_sessions(context_type,context_id);
ALTER TABLE chat_requests ADD COLUMN object_context JSONB NOT NULL DEFAULT '{}';
ALTER TABLE chat_requests ADD COLUMN control_state TEXT NOT NULL DEFAULT 'RUNNING';
ALTER TABLE chat_requests ADD COLUMN agent_plan JSONB NOT NULL DEFAULT '[]';
ALTER TABLE chat_requests ADD COLUMN user_updates JSONB NOT NULL DEFAULT '[]';
CREATE TABLE chat_activity (
 id BIGSERIAL PRIMARY KEY,
 request_id UUID NOT NULL REFERENCES chat_requests(id) ON DELETE CASCADE,
 event_key TEXT NOT NULL,
 kind TEXT NOT NULL,
 title TEXT NOT NULL,
 details JSONB NOT NULL DEFAULT '{}',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(request_id,event_key)
);
CREATE TABLE workflow_correspondence (
 id UUID PRIMARY KEY REFERENCES wf_steps(id) ON DELETE CASCADE,
 root_request_id UUID,
 source_id TEXT NOT NULL,
 recipients JSONB NOT NULL,
 token TEXT NOT NULL UNIQUE,
 deadline TIMESTAMPTZ NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE review_seen (review_id UUID PRIMARY KEY,viewed_at TIMESTAMPTZ NOT NULL DEFAULT now());
