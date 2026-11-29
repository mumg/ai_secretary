ALTER TABLE plugin_editor_versions ADD COLUMN saved_by_user BOOLEAN NOT NULL DEFAULT false;

CREATE TABLE chat_artifact_snapshots (
    request_id UUID PRIMARY KEY REFERENCES chat_requests(id) ON DELETE CASCADE,
    captured_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    versions JSONB NOT NULL
);

CREATE TABLE chat_editor_context_seen (
    request_id UUID NOT NULL REFERENCES chat_requests(id) ON DELETE CASCADE,
    document_id UUID NOT NULL,
    revision INTEGER NOT NULL CHECK(revision>0),
    PRIMARY KEY (request_id, document_id)
);
