-- Semantic archive search: one vector per analysed message, built from its
-- subject and model-produced semantic index. Stored separately so background
-- indexing does not emit realtime message changes. Lexical search remains
-- available while vectors are missing, stale or embedding is unavailable.
CREATE TABLE communication_event_embeddings (
    event_id UUID PRIMARY KEY REFERENCES communication_events(id) ON DELETE CASCADE,
    embedding REAL[],
    profile TEXT NOT NULL DEFAULT '',
    version TEXT NOT NULL DEFAULT '',
    retry_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX communication_event_embeddings_profile ON communication_event_embeddings(profile) WHERE embedding IS NOT NULL;
DO $$ BEGIN
    IF EXISTS(SELECT 1 FROM pg_extension WHERE extname='vector') THEN
        EXECUTE 'CREATE INDEX communication_event_embeddings_vector ON communication_event_embeddings USING hnsw ((embedding::public.vector(768)) public.vector_cosine_ops) WHERE embedding IS NOT NULL';
    END IF;
END $$;
