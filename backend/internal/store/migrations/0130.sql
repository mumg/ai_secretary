CREATE TABLE chat_artifacts (
 id UUID PRIMARY KEY,
 session_id UUID NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
 title TEXT NOT NULL,
 current_revision INTEGER NOT NULL DEFAULT 0,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX chat_artifacts_session ON chat_artifacts(session_id,updated_at DESC);
CREATE TABLE chat_artifact_revisions (
 artifact_id UUID NOT NULL REFERENCES chat_artifacts(id) ON DELETE CASCADE,
 revision INTEGER NOT NULL CHECK(revision>0),
 media_type TEXT NOT NULL,
 file_id UUID REFERENCES plugin_files(id),
 context_id UUID REFERENCES chat_context_items(id),
 context_revision INTEGER,
 value_snapshot JSONB,
 source_ref JSONB NOT NULL DEFAULT '{}',
 skill_refs JSONB NOT NULL DEFAULT '[]',
 validation JSONB NOT NULL DEFAULT '{}',
 request_id UUID NOT NULL REFERENCES chat_requests(id),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(artifact_id,revision)
);
CREATE TABLE chat_artifact_events (
 id BIGSERIAL PRIMARY KEY,
 session_id UUID NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
 request_id UUID NOT NULL REFERENCES chat_requests(id) ON DELETE CASCADE,
 kind TEXT NOT NULL,
 data JSONB NOT NULL,
 previous_hash TEXT NOT NULL,
 hash TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX chat_artifact_events_session ON chat_artifact_events(session_id,id);
CREATE TABLE chat_artifact_previews (
 preview_id UUID PRIMARY KEY REFERENCES chat_previews(id) ON DELETE CASCADE,
 artifact_id UUID NOT NULL,
 revision INTEGER NOT NULL,
 image_artifact_id UUID REFERENCES chat_artifacts(id),
 FOREIGN KEY(artifact_id,revision) REFERENCES chat_artifact_revisions(artifact_id,revision)
);
CREATE TRIGGER realtime_change AFTER INSERT OR UPDATE OR DELETE ON chat_artifacts
 FOR EACH ROW EXECUTE FUNCTION improver_notify_change('chat');
