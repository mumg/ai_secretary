-- Private conversation retrieval is separate from the installation-wide RAG.
CREATE TABLE chat_context_sources (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 session_id UUID NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
 kind TEXT NOT NULL,
 origin_id TEXT NOT NULL,
 content TEXT NOT NULL,
 version TEXT NOT NULL,
 metadata JSONB NOT NULL DEFAULT '{}',
 indexed_version TEXT NOT NULL DEFAULT '',
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(session_id,kind,origin_id)
);
CREATE INDEX chat_context_sources_session ON chat_context_sources(session_id);
CREATE TABLE chat_context_chunks (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 source_id UUID NOT NULL REFERENCES chat_context_sources(id) ON DELETE CASCADE,
 version TEXT NOT NULL,
 ordinal INTEGER NOT NULL,
 content TEXT NOT NULL,
 start_offset INTEGER NOT NULL,
 end_offset INTEGER NOT NULL,
 embedding REAL[],
 profile TEXT NOT NULL DEFAULT '',
 retry_at TIMESTAMPTZ,
 lease_until TIMESTAMPTZ,
 search_vector TSVECTOR GENERATED ALWAYS AS (to_tsvector('russian',content)||to_tsvector('simple',content)) STORED,
 UNIQUE(source_id,ordinal)
);
CREATE INDEX chat_context_chunks_search ON chat_context_chunks USING gin(search_vector);
CREATE INDEX chat_context_chunks_pending ON chat_context_chunks(retry_at,lease_until) WHERE embedding IS NULL;
CREATE TABLE chat_context_query_vectors (
 request_id UUID PRIMARY KEY REFERENCES chat_requests(id) ON DELETE CASCADE,
 query TEXT NOT NULL,
 profile TEXT NOT NULL,
 embedding REAL[] NOT NULL
);
CREATE TABLE chat_context_selections (
 request_id UUID PRIMARY KEY REFERENCES chat_requests(id) ON DELETE CASCADE,
 query TEXT NOT NULL,
 fingerprint TEXT NOT NULL,
 selection JSONB NOT NULL
);

CREATE FUNCTION chat_context_put(sid UUID, source_kind TEXT, origin TEXT, body TEXT, meta JSONB) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
 IF btrim(coalesce(body,''))='' THEN
  DELETE FROM chat_context_sources WHERE session_id=sid AND kind=source_kind AND origin_id=origin;
  RETURN;
 END IF;
 INSERT INTO chat_context_sources(session_id,kind,origin_id,content,version,metadata)
 VALUES(sid,source_kind,origin,body,md5(body||meta::text),meta)
 ON CONFLICT(session_id,kind,origin_id) DO UPDATE SET content=excluded.content,version=excluded.version,metadata=excluded.metadata,updated_at=now()
 WHERE chat_context_sources.version<>excluded.version;
END $$;

CREATE FUNCTION chat_context_invalidate_decisions(sid UUID, rid UUID, query_text TEXT, answer_text TEXT, valid BOOLEAN, removed BOOLEAN, updates JSONB) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
 -- A cascading chat deletion removes the memory itself; do not recreate any
 -- derived source while the parent conversation is being deleted.
 IF NOT EXISTS(SELECT 1 FROM chat_sessions WHERE id=sid) THEN RETURN; END IF;
 WITH changed AS (
  SELECT c.id,jsonb_agg(CASE WHEN f.invalid THEN e||'{"status":"superseded","invalid_source":true}'::jsonb ELSE e END ORDER BY n) AS entries,
   bool_or(f.invalid AND e->>'status'<>'superseded') AS needs_update
  FROM chat_context_items c CROSS JOIN LATERAL jsonb_array_elements(c.value->'entries') WITH ORDINALITY item(e,n)
  CROSS JOIN LATERAL (SELECT EXISTS(SELECT 1 FROM jsonb_array_elements(e->'sources') r WHERE r->>'request_id'=rid::text
   AND (removed OR (r->>'field'='query' AND strpos(coalesce(query_text,''),r->>'quote')=0)
    OR (r->>'field'='user_update' AND strpos(coalesce(updates->(r->>'update_index')::int->>'text',''),r->>'quote')=0)
    OR (r->>'field'='answer' AND (NOT valid OR strpos(coalesce(answer_text,''),r->>'quote')=0)))) AS invalid) f
  WHERE c.session_id=sid AND c.value->>'kind'='conversation_state' GROUP BY c.id
 )
 UPDATE chat_context_items c SET value=jsonb_set(c.value,'{entries}',changed.entries),revision=c.revision+1,updated_at=clock_timestamp()
 FROM changed WHERE c.id=changed.id AND changed.needs_update;
END $$;

CREATE FUNCTION chat_context_request_changed() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE u RECORD;
BEGIN
 IF TG_OP='DELETE' THEN
  PERFORM chat_context_invalidate_decisions(OLD.session_id,OLD.id,'','',false,true,'[]');
  DELETE FROM chat_context_sources WHERE session_id=OLD.session_id AND (kind IN ('query','answer') AND origin_id=OLD.id::text OR kind='user_update' AND metadata->>'request_id'=OLD.id::text);
  RETURN NULL;
 END IF;
 IF NEW.session_id IS NULL THEN RETURN NULL; END IF;
 PERFORM chat_context_invalidate_decisions(NEW.session_id,NEW.id,NEW.query,NEW.answer,NEW.context_valid,false,NEW.user_updates);
 FOR u IN SELECT value,n-1 AS idx FROM jsonb_array_elements(NEW.user_updates) WITH ORDINALITY a(value,n) LOOP
  PERFORM chat_context_put(NEW.session_id,'user_update',NEW.id::text||':'||u.idx::text,u.value->>'text',jsonb_build_object('request_id',NEW.id,'field','user_update','update_index',u.idx,'role','user','created_at',u.value->>'at'));
 END LOOP;
 DELETE FROM chat_context_sources WHERE session_id=NEW.session_id AND kind='user_update' AND metadata->>'request_id'=NEW.id::text AND (metadata->>'update_index')::int>=jsonb_array_length(NEW.user_updates);
 IF NEW.status='COMPLETED' THEN
  PERFORM chat_context_put(NEW.session_id,'query',NEW.id::text,NEW.query,jsonb_build_object('request_id',NEW.id,'field','query','role','user','created_at',NEW.created_at));
  IF NEW.context_valid THEN
   PERFORM chat_context_put(NEW.session_id,'answer',NEW.id::text,NEW.answer,jsonb_build_object('request_id',NEW.id,'field','answer','role','assistant','created_at',NEW.created_at));
  ELSE
   DELETE FROM chat_context_sources WHERE session_id=NEW.session_id AND kind='answer' AND origin_id=NEW.id::text;
  END IF;
 ELSE
  DELETE FROM chat_context_sources WHERE session_id=NEW.session_id AND kind IN ('query','answer') AND origin_id=NEW.id::text;
 END IF;
 RETURN NULL;
END $$;
CREATE TRIGGER chat_context_request_changed AFTER INSERT OR UPDATE OF query,answer,status,context_valid,user_updates OR DELETE ON chat_requests FOR EACH ROW EXECUTE FUNCTION chat_context_request_changed();

CREATE FUNCTION chat_context_working_changed() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE body TEXT;
BEGIN
 IF TG_OP='DELETE' THEN
  DELETE FROM chat_context_sources WHERE session_id=OLD.session_id AND kind='working' AND origin_id=OLD.id::text;
 ELSE
  body := NEW.value::text;
  IF NEW.value->>'kind'='conversation_state' THEN
   SELECT coalesce(string_agg(e::text,E'\n'),'') INTO body FROM jsonb_array_elements(NEW.value->'entries') e WHERE e->>'status'<>'superseded';
  END IF;
  PERFORM chat_context_put(NEW.session_id,'working',NEW.id::text,NEW.title||E'\n'||NEW.summary||E'\n'||body,jsonb_build_object('context_id',NEW.id,'revision',NEW.revision,'created_at',NEW.updated_at));
 END IF;
 RETURN NULL;
END $$;
CREATE TRIGGER chat_context_working_changed AFTER INSERT OR UPDATE OF value,title,summary OR DELETE ON chat_context_items FOR EACH ROW EXECUTE FUNCTION chat_context_working_changed();

CREATE FUNCTION chat_context_file_released() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 DELETE FROM chat_context_sources WHERE session_id=OLD.session_id AND metadata->>'file_id'=OLD.file_id::text;
 RETURN NULL;
END $$;
CREATE TRIGGER chat_context_file_released AFTER DELETE ON chat_session_files FOR EACH ROW EXECUTE FUNCTION chat_context_file_released();

-- Backfill only private sources. No insertion into rag_documents/memory_entries.
SELECT chat_context_put(session_id,'query',id::text,query,jsonb_build_object('request_id',id,'field','query','role','user','created_at',created_at)) FROM chat_requests WHERE session_id IS NOT NULL AND status='COMPLETED';
SELECT chat_context_put(session_id,'answer',id::text,answer,jsonb_build_object('request_id',id,'field','answer','role','assistant','created_at',created_at)) FROM chat_requests WHERE session_id IS NOT NULL AND status='COMPLETED' AND context_valid;
SELECT chat_context_put(session_id,'working',id::text,title||E'\n'||summary||E'\n'||value::text,jsonb_build_object('context_id',id,'revision',revision,'created_at',updated_at)) FROM chat_context_items;

SELECT chat_context_put(r.session_id,'user_update',r.id::text||':'||(a.n-1)::text,a.value->>'text',jsonb_build_object('request_id',r.id,'field','user_update','update_index',a.n-1,'role','user','created_at',a.value->>'at')) FROM chat_requests r CROSS JOIN LATERAL jsonb_array_elements(r.user_updates) WITH ORDINALITY a(value,n) WHERE r.session_id IS NOT NULL;
