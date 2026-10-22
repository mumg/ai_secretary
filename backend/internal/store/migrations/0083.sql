-- Per-document Confluence scopes override legacy whole-source projects.
CREATE OR REPLACE FUNCTION rag_source_projects(kind TEXT, origin TEXT, source TEXT) RETURNS TEXT[] LANGUAGE sql STABLE AS $$
 SELECT CASE WHEN kind='plugin' AND EXISTS(SELECT 1 FROM rag_documents d WHERE d.kind=$1 AND d.origin_id=$2 AND d.source_id=$3 AND d.metadata ? 'project_ids')
 THEN ARRAY(SELECT jsonb_array_elements_text(d.metadata->'project_ids') FROM rag_documents d WHERE d.kind=$1 AND d.origin_id=$2 AND d.source_id=$3)
 ELSE communication_projects(source,CASE WHEN kind='thread' THEN (SELECT t.thread_external_id FROM conversation_threads t WHERE t.id::text=origin)
 WHEN kind='result' THEN (SELECT e.thread_external_id FROM meeting_results r JOIN communication_events e ON e.id=r.source_event_id WHERE r.id::text=origin) END) END
$$;
