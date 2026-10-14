-- Existing installations gain the index after their bundled PostgreSQL adds pgvector.
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_extension WHERE extname='vector') THEN
  EXECUTE 'CREATE INDEX IF NOT EXISTS rag_chunks_embedding ON rag_chunks USING hnsw ((embedding::public.vector(768)) public.vector_cosine_ops)';
 END IF;
END $$;
