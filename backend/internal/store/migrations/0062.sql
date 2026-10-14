CREATE TABLE chat_sessions (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 title TEXT NOT NULL DEFAULT 'Новый чат',
 tag_ids JSON NOT NULL DEFAULT '[]',
 all_projects BOOLEAN NOT NULL DEFAULT false,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE chat_requests ADD COLUMN session_id UUID REFERENCES chat_sessions(id) ON DELETE CASCADE;
-- Preserve existing conversations, separated by their project scope.
INSERT INTO chat_sessions(title,tag_ids,all_projects,created_at,updated_at)
 SELECT 'История чата',tag_ids::jsonb,all_projects,min(created_at),max(updated_at)
 FROM chat_requests GROUP BY tag_ids::jsonb,all_projects;
UPDATE chat_requests r SET session_id=s.id FROM chat_sessions s
 WHERE r.tag_ids::jsonb=s.tag_ids::jsonb AND r.all_projects=s.all_projects;
CREATE INDEX chat_session_turns ON chat_requests(session_id,created_at,id);
CREATE TRIGGER realtime_change AFTER INSERT OR UPDATE OR DELETE ON chat_sessions
 FOR EACH ROW EXECUTE FUNCTION improver_notify_change('chat');
