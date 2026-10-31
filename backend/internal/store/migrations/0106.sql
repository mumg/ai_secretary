CREATE TABLE chat_context_items (
 id UUID PRIMARY KEY,
 session_id UUID NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
 title TEXT NOT NULL,
 summary TEXT NOT NULL DEFAULT '',
 value JSONB NOT NULL,
 revision INTEGER NOT NULL DEFAULT 1,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX chat_context_items_session ON chat_context_items(session_id,updated_at);
CREATE TABLE chat_previews (
 id UUID PRIMARY KEY,
 session_id UUID NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
 request_id UUID NOT NULL REFERENCES chat_requests(id) ON DELETE CASCADE,
 operation_id UUID NOT NULL UNIQUE,
 plugin_id TEXT NOT NULL,
 package_digest TEXT NOT NULL,
 title TEXT NOT NULL,
 context_ref JSONB NOT NULL DEFAULT '{}',
 render_hash TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX chat_previews_session ON chat_previews(session_id,created_at);
CREATE TABLE chat_preview_pages (
 preview_id UUID NOT NULL REFERENCES chat_previews(id) ON DELETE CASCADE,
 page_key TEXT NOT NULL,
 position INTEGER NOT NULL,
 title TEXT NOT NULL,
 notes TEXT NOT NULL DEFAULT '',
 image_file_id UUID NOT NULL REFERENCES plugin_files(id),
 PRIMARY KEY(preview_id,page_key),
 UNIQUE(preview_id,position)
);
CREATE TRIGGER realtime_change AFTER INSERT OR UPDATE OR DELETE ON chat_context_items
 FOR EACH ROW EXECUTE FUNCTION improver_notify_change('chat');
CREATE TRIGGER realtime_change AFTER INSERT OR UPDATE OR DELETE ON chat_previews
 FOR EACH ROW EXECUTE FUNCTION improver_notify_change('chat');
CREATE TRIGGER realtime_change AFTER INSERT OR UPDATE OR DELETE ON chat_preview_pages
 FOR EACH ROW EXECUTE FUNCTION improver_notify_change('chat');
