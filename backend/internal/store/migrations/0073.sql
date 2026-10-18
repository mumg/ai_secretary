-- A personal chat explicitly belongs to common space, overriding source tags.
ALTER TABLE communication_thread_projects ALTER COLUMN project_id DROP NOT NULL;
CREATE OR REPLACE FUNCTION communication_projects(source TEXT, thread TEXT) RETURNS TEXT[] LANGUAGE sql STABLE AS $$
 SELECT CASE WHEN EXISTS(SELECT 1 FROM communication_thread_projects p WHERE p.source_id=source AND p.thread_external_id=thread)
 THEN ARRAY(SELECT p.project_id::text FROM communication_thread_projects p WHERE p.source_id=source AND p.thread_external_id=thread AND p.project_id IS NOT NULL)
 ELSE ARRAY(SELECT st.tag_id::text FROM communication_source_tags st WHERE st.source_id=source) END
$$;
