-- Existing projects become roots; siblings may share names only across branches.
ALTER TABLE tags ADD COLUMN parent_id UUID REFERENCES tags(id) ON DELETE RESTRICT;
ALTER TABLE tags ADD CONSTRAINT tags_not_self_parent CHECK (parent_id IS DISTINCT FROM id);
ALTER TABLE tags DROP CONSTRAINT uq_tags_normalized_name;
CREATE UNIQUE INDEX uq_tags_root_name ON tags(normalized_name) WHERE parent_id IS NULL;
CREATE UNIQUE INDEX uq_tags_sibling_name ON tags(parent_id,normalized_name) WHERE parent_id IS NOT NULL;
CREATE INDEX ix_tags_parent ON tags(parent_id);
CREATE TRIGGER project_tree_chat_context AFTER UPDATE OF parent_id OR DELETE ON tags
    FOR EACH ROW EXECUTE FUNCTION rag_invalidate_chat_context();

CREATE TRIGGER realtime_project_tree AFTER INSERT OR UPDATE OR DELETE ON tags
    FOR EACH ROW EXECUTE FUNCTION improver_notify_change('all');

ALTER TABLE rag_folders ADD COLUMN source_id VARCHAR(128) UNIQUE REFERENCES communication_sources(id) ON DELETE CASCADE;
-- A UUID-derived identifier avoids using paths or document names as source IDs.
INSERT INTO communication_sources(id,label,source_type,enabled,settings,last_sync_at,last_error)
SELECT 'folder-'||id::text,label,'folder',enabled,json_build_object('root',root,'excludes',excludes),scanned_at,error FROM rag_folders;
UPDATE rag_folders SET source_id='folder-'||id::text;
INSERT INTO communication_source_tags(source_id,tag_id)
SELECT source_id,project_id FROM rag_folders WHERE project_id IS NOT NULL;
UPDATE rag_documents d SET source_id=f.source_id FROM rag_folders f WHERE d.folder_id=f.id;
