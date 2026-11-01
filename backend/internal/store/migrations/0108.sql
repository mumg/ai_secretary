-- Canonical task state is independent of truncated display/activity payloads.
-- Parent links preserve continuation without copying an ever-growing history.
CREATE TABLE chat_task_states (
 request_id UUID PRIMARY KEY REFERENCES chat_requests(id) ON DELETE CASCADE,
 session_id UUID NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
 parent_request_id UUID REFERENCES chat_requests(id) ON DELETE SET NULL,
 inherited_goal TEXT NOT NULL DEFAULT '',
 understanding JSONB NOT NULL DEFAULT '{}',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 CHECK (parent_request_id IS DISTINCT FROM request_id)
);
CREATE INDEX chat_task_states_session ON chat_task_states(session_id, request_id);

-- Store delivered source ranges independently of compact activity summaries.
CREATE TABLE chat_source_reads (
 request_id UUID NOT NULL REFERENCES chat_requests(id) ON DELETE CASCADE,
 source_request_id UUID NOT NULL REFERENCES chat_requests(id) ON DELETE CASCADE,
 field TEXT NOT NULL CHECK (field IN ('query','answer','task_state')),
 sha256 TEXT NOT NULL CHECK (length(sha256)=64),
 start_offset INTEGER NOT NULL CHECK (start_offset>=0),
 end_offset INTEGER NOT NULL CHECK (end_offset>=start_offset),
 PRIMARY KEY(request_id,source_request_id,field,sha256,start_offset,end_offset)
);
