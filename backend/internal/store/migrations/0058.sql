-- Personal knowledge store. The installation's authenticated owner is the owner
-- of these records; project membership never grants access to another account.
CREATE TABLE rag_folders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    label TEXT NOT NULL,
    root TEXT NOT NULL UNIQUE,
    project_id UUID REFERENCES tags(id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT true,
    excludes TEXT[] NOT NULL DEFAULT '{}',
    scanned_at TIMESTAMPTZ,
    next_scan_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE rag_documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind TEXT NOT NULL CHECK(kind IN ('thread','result','file','memory')),
    origin_id TEXT NOT NULL,
    source_id VARCHAR(128) REFERENCES communication_sources(id) ON DELETE CASCADE,
    folder_id UUID REFERENCES rag_folders(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    content TEXT NOT NULL,
    version TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    state TEXT NOT NULL DEFAULT 'PENDING',
    profile TEXT NOT NULL DEFAULT '',
    attempts INTEGER NOT NULL DEFAULT 0,
    retry_at TIMESTAMPTZ,
    error TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(kind, origin_id)
);
CREATE TABLE rag_chunks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id UUID NOT NULL REFERENCES rag_documents(id) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL,
    start_offset INTEGER NOT NULL,
    end_offset INTEGER NOT NULL,
    content TEXT NOT NULL,
    version TEXT NOT NULL,
    embedding REAL[],
    profile TEXT NOT NULL DEFAULT '',
    search_vector TSVECTOR GENERATED ALWAYS AS (
        to_tsvector('russian', content) || to_tsvector('simple', content)) STORED,
    UNIQUE(document_id, ordinal)
);
CREATE INDEX rag_chunks_search ON rag_chunks USING gin(search_vector);
CREATE INDEX rag_documents_queue ON rag_documents(state,retry_at);
CREATE TABLE memory_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID REFERENCES tags(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    content TEXT NOT NULL,
    kind TEXT NOT NULL CHECK(kind IN ('preference','decision','constraint','question','summary')),
    status TEXT NOT NULL CHECK(status IN ('ACTIVE','PROPOSED','REVIEW','CANCELLED','SUPERSEDED')),
    origin_document_id UUID REFERENCES rag_documents(id) ON DELETE CASCADE,
    origin_version TEXT,
    edited BOOLEAN NOT NULL DEFAULT false,
    expires_at TIMESTAMPTZ,
    revision INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX memory_origin_scope ON memory_entries(origin_document_id, coalesce(project_id,'00000000-0000-0000-0000-000000000000'::uuid));
CREATE TABLE memory_history (
    id BIGSERIAL PRIMARY KEY,
    entry_id UUID NOT NULL REFERENCES memory_entries(id) ON DELETE CASCADE,
    revision INTEGER NOT NULL,
    snapshot JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Identifiers only: forgotten automatic records are not reconstructed on reindex.
CREATE TABLE memory_forgotten (
    origin_key TEXT NOT NULL,
    scope TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(origin_key,scope)
);
CREATE VIEW rag_analysis_inputs AS
    SELECT 'thread'::text AS kind,t.id::text AS origin_id,t.source_id,
        coalesce(t.title,'') AS title,
        concat_ws(E'\n',nullif(t.summary,''),
            CASE WHEN t.topics<>'[]'::jsonb THEN t.topics::text END) AS content,
        jsonb_build_object('kind','analysis','source_kind','thread','source_record_id',t.id,
            'occurred_at',t.last_event_at,'generated_at',t.summarized_at) AS metadata
    FROM conversation_threads t WHERE nullif(btrim(t.summary),'') IS NOT NULL
    UNION ALL
    SELECT 'result',r.id::text,r.source_id,r.title,
        concat_ws(E'\n',r.summary,'Решения: '||r.decisions::text,'Договорённости: '||r.agreements::text),
        jsonb_build_object('kind','analysis','source_kind','result','source_record_id',r.id,
            'source_event_id',r.source_event_id,'occurred_at',r.starts_at,'generated_at',r.analyzed_at)
    FROM meeting_results r WHERE nullif(btrim(r.summary),'') IS NOT NULL;

CREATE FUNCTION rag_refresh_analysis() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE record_id TEXT;
BEGIN
    IF TG_OP='DELETE' THEN record_id=OLD.id::text; ELSE record_id=NEW.id::text; END IF;
    DELETE FROM rag_documents d WHERE d.kind=TG_ARGV[0] AND d.origin_id=record_id
        AND NOT EXISTS(SELECT 1 FROM rag_analysis_inputs i WHERE i.kind=d.kind AND i.origin_id=d.origin_id);
    INSERT INTO rag_documents(kind,origin_id,source_id,title,content,version,metadata)
        SELECT i.kind,i.origin_id,i.source_id,i.title,i.content,md5(i.title||i.content),i.metadata
        FROM rag_analysis_inputs i WHERE i.kind=TG_ARGV[0] AND i.origin_id=record_id
        ON CONFLICT(kind,origin_id) DO UPDATE SET title=excluded.title,content=excluded.content,
            version=excluded.version,metadata=excluded.metadata,
            state=CASE WHEN rag_documents.version<>excluded.version THEN 'PENDING' ELSE rag_documents.state END,
            attempts=CASE WHEN rag_documents.version<>excluded.version THEN 0 ELSE rag_documents.attempts END,
            retry_at=CASE WHEN rag_documents.version<>excluded.version THEN NULL ELSE rag_documents.retry_at END,
            updated_at=now()
        WHERE rag_documents.version<>excluded.version OR rag_documents.metadata<>excluded.metadata;
    RETURN NULL;
END $$;
CREATE TRIGGER rag_thread_changed AFTER INSERT OR UPDATE OF summary,topics,title,summarized_at OR DELETE
    ON conversation_threads FOR EACH ROW EXECUTE FUNCTION rag_refresh_analysis('thread');
CREATE TRIGGER rag_result_changed AFTER INSERT OR UPDATE OF summary,decisions,agreements,title,analyzed_at OR DELETE
    ON meeting_results FOR EACH ROW EXECUTE FUNCTION rag_refresh_analysis('result');
INSERT INTO rag_documents(kind,origin_id,source_id,title,content,version,metadata)
    SELECT kind,origin_id,source_id,title,content,md5(title||content),metadata FROM rag_analysis_inputs;
-- Existing desktop installations without pgvector keep lexical search available.
-- Installing the extension later enables the vector path without a data migration.
DO $$ BEGIN
    IF EXISTS(SELECT 1 FROM pg_available_extensions WHERE name='vector')
       AND NOT EXISTS(SELECT 1 FROM pg_extension WHERE extname='vector') THEN
        BEGIN
            CREATE EXTENSION vector WITH SCHEMA public;
        EXCEPTION WHEN insufficient_privilege THEN
            -- Non-admin deployments retain lexical search until an operator
            -- installs pgvector. Desktop bootstrap installs it as DB admin.
            NULL;
        END;
    END IF;
    IF EXISTS(SELECT 1 FROM pg_extension WHERE extname='vector') THEN
        EXECUTE 'CREATE INDEX rag_chunks_embedding ON rag_chunks USING hnsw ((embedding::public.vector(768)) public.vector_cosine_ops)';
    END IF;
END $$;

ALTER TABLE chat_requests ADD COLUMN all_projects BOOLEAN NOT NULL DEFAULT false;

CREATE TRIGGER realtime_memory AFTER INSERT OR UPDATE OR DELETE ON memory_entries
    FOR EACH ROW EXECUTE FUNCTION improver_notify_change('all');

-- Changes to effective memory invalidate automatic reuse of earlier chat turns.
-- The archive remains visible; pending requests lose the obsolete context.
ALTER TABLE chat_requests ADD COLUMN context_valid BOOLEAN NOT NULL DEFAULT true;
CREATE FUNCTION rag_invalidate_chat_context() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME='memory_entries' THEN
        IF TG_OP='INSERT' AND NEW.status<>'ACTIVE' THEN RETURN NULL; END IF;
        IF TG_OP='DELETE' AND OLD.status<>'ACTIVE' THEN RETURN NULL; END IF;
        IF TG_OP='UPDATE' AND OLD.status<>'ACTIVE' AND NEW.status<>'ACTIVE' THEN RETURN NULL; END IF;
    END IF;
    UPDATE chat_requests SET context_valid=false,history='[]'::json WHERE context_valid;
    RETURN NULL;
END $$;
CREATE TRIGGER memory_chat_context AFTER INSERT OR UPDATE OR DELETE ON memory_entries
    FOR EACH ROW EXECUTE FUNCTION rag_invalidate_chat_context();

CREATE TRIGGER source_chat_context AFTER UPDATE OF enabled OR DELETE ON communication_sources
    FOR EACH ROW EXECUTE FUNCTION rag_invalidate_chat_context();
CREATE TRIGGER project_chat_context AFTER INSERT OR DELETE ON communication_source_tags
    FOR EACH ROW EXECUTE FUNCTION rag_invalidate_chat_context();
CREATE TRIGGER folder_chat_context AFTER UPDATE OF enabled,project_id OR DELETE ON rag_folders
    FOR EACH ROW EXECUTE FUNCTION rag_invalidate_chat_context();
CREATE TRIGGER knowledge_chat_context AFTER UPDATE OF content,title OR DELETE ON rag_documents
    FOR EACH ROW EXECUTE FUNCTION rag_invalidate_chat_context();
