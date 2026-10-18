CREATE TABLE communication_thread_projects (
 source_id VARCHAR(128) NOT NULL REFERENCES communication_sources(id) ON DELETE CASCADE,
 thread_external_id VARCHAR(512) NOT NULL,
 project_id UUID NOT NULL REFERENCES tags(id) ON DELETE RESTRICT,
 tracked BOOLEAN NOT NULL DEFAULT true,
 PRIMARY KEY(source_id,thread_external_id)
);
CREATE INDEX thread_projects_project ON communication_thread_projects(project_id);
CREATE FUNCTION communication_projects(source TEXT, thread TEXT) RETURNS TEXT[] LANGUAGE sql STABLE AS $$
 SELECT CASE WHEN EXISTS(SELECT 1 FROM communication_thread_projects p WHERE p.source_id=source AND p.thread_external_id=thread)
 THEN ARRAY(SELECT p.project_id::text FROM communication_thread_projects p WHERE p.source_id=source AND p.thread_external_id=thread)
 ELSE ARRAY(SELECT st.tag_id::text FROM communication_source_tags st WHERE st.source_id=source) END
$$;
CREATE FUNCTION rag_source_projects(kind TEXT, origin TEXT, source TEXT) RETURNS TEXT[] LANGUAGE sql STABLE AS $$
 SELECT communication_projects(source, CASE WHEN kind='thread' THEN
 (SELECT t.thread_external_id FROM conversation_threads t WHERE t.id::text=origin)
 WHEN kind='result' THEN (SELECT e.thread_external_id FROM meeting_results r JOIN communication_events e ON e.id=r.source_event_id WHERE r.id::text=origin) END)
$$;
CREATE TRIGGER thread_project_chat_context AFTER INSERT OR UPDATE OR DELETE ON communication_thread_projects
 FOR EACH ROW EXECUTE FUNCTION rag_invalidate_chat_context();
