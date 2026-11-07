-- Contextual links are deliberately separate from assignment evidence.
CREATE VIEW context_entities AS
 SELECT 'task'::text AS kind,t.id,t.title,coalesce(t.description,'') AS content,t.status,t.source_event_id AS event_id,
 communication_projects(e.source_id,e.thread_external_id) AS projects,t.updated_at,t.search_vector
 FROM tasks t LEFT JOIN communication_events e ON e.id=t.source_event_id
 UNION ALL SELECT 'delegation',t.id,t.title,coalesce(t.description,''),t.status,t.source_event_id,
 communication_projects(e.source_id,e.thread_external_id),t.updated_at,t.search_vector
 FROM delegations t LEFT JOIN communication_events e ON e.id=t.source_event_id
 UNION ALL SELECT 'event',e.id,coalesce(e.subject,''),left(coalesce(e.body,''),16000),e.analysis_state,e.id,
 communication_projects(e.source_id,e.thread_external_id),e.updated_at,e.search_vector FROM communication_events e
 WHERE NOT e.is_mailing AND e.analysis_state NOT IN ('IGNORED','SKIPPED')
 UNION ALL SELECT 'thread',t.id,coalesce(t.title,''),coalesce(t.summary,''),'',t.latest_event_id,
 communication_projects(t.source_id,t.thread_external_id),t.updated_at,t.search_vector FROM conversation_threads t
 UNION ALL SELECT 'result',t.id,t.title,coalesce(t.summary,'')||E'\n'||t.decisions::text||E'\n'||t.agreements::text,'',t.source_event_id,
 communication_projects(e.source_id,e.thread_external_id),t.updated_at,t.search_vector FROM meeting_results t JOIN communication_events e ON e.id=t.source_event_id;
CREATE TABLE context_task_embeddings (
 task_id uuid PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE,
 profile text NOT NULL,version text NOT NULL,embedding real[],retry_at timestamptz,
 CHECK(embedding IS NULL OR array_length(embedding,1)=768)
);
CREATE TABLE context_nodes(kind text NOT NULL,id uuid NOT NULL,PRIMARY KEY(kind,id));
INSERT INTO context_nodes SELECT kind,id FROM context_entities;
CREATE TABLE context_links (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 left_kind text NOT NULL,left_id uuid NOT NULL,right_kind text NOT NULL,right_id uuid NOT NULL,
 relation text NOT NULL DEFAULT 'related' CHECK(relation IN ('related','depends_on','supports','contradicts','result_of')),
 state text NOT NULL CHECK(state IN ('confirmed','suggested','rejected')),
 origin text NOT NULL CHECK(origin IN ('manual','ai','automatic')),
 reason text NOT NULL DEFAULT '',created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK((left_kind,left_id)<>(right_kind,right_id)),
 FOREIGN KEY(left_kind,left_id) REFERENCES context_nodes(kind,id) ON DELETE CASCADE,
 FOREIGN KEY(right_kind,right_id) REFERENCES context_nodes(kind,id) ON DELETE CASCADE,
 UNIQUE(left_kind,left_id,right_kind,right_id,relation)
);
CREATE INDEX context_links_right ON context_links(right_kind,right_id);
CREATE TABLE context_match_queue(kind text NOT NULL,id uuid NOT NULL,queued_at timestamptz NOT NULL DEFAULT now(),retry_at timestamptz NOT NULL DEFAULT now(),attempts integer NOT NULL DEFAULT 0,error text,PRIMARY KEY(kind,id));
CREATE FUNCTION enqueue_context_match() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  DELETE FROM context_nodes WHERE kind=TG_ARGV[0] AND id=OLD.id;
  DELETE FROM context_match_queue WHERE kind=TG_ARGV[0] AND id=OLD.id;
  RETURN OLD;
 END IF;
 INSERT INTO context_nodes(kind,id) VALUES(TG_ARGV[0],NEW.id) ON CONFLICT DO NOTHING;
 INSERT INTO context_match_queue(kind,id) VALUES(TG_ARGV[0],NEW.id) ON CONFLICT(kind,id) DO UPDATE SET queued_at=now(),retry_at=now(),attempts=0,error=NULL;
 RETURN NEW;
END $$;
CREATE TRIGGER task_context_match AFTER INSERT OR UPDATE OF title,description,status,source_event_id OR DELETE ON tasks FOR EACH ROW EXECUTE FUNCTION enqueue_context_match('task');
CREATE TRIGGER delegation_context_match AFTER INSERT OR UPDATE OF title,description OR DELETE ON delegations FOR EACH ROW EXECUTE FUNCTION enqueue_context_match('delegation');
CREATE TRIGGER event_context_match AFTER INSERT OR UPDATE OF subject,body,semantic_summary,analysis_state OR DELETE ON communication_events FOR EACH ROW EXECUTE FUNCTION enqueue_context_match('event');
CREATE TRIGGER thread_context_match AFTER INSERT OR UPDATE OF title,summary,latest_event_id OR DELETE ON conversation_threads FOR EACH ROW EXECUTE FUNCTION enqueue_context_match('thread');
CREATE TRIGGER result_context_match AFTER INSERT OR UPDATE OF title,summary,decisions,agreements OR DELETE ON meeting_results FOR EACH ROW EXECUTE FUNCTION enqueue_context_match('result');
INSERT INTO context_match_queue(kind,id) SELECT 'task',id FROM tasks WHERE status NOT IN ('COMPLETED','CANCELLED');
-- A late/recovered embedding must revisit materials already processed lexically.
CREATE FUNCTION enqueue_context_vector_match() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.embedding IS NOT NULL THEN
  INSERT INTO context_match_queue(kind,id) VALUES('event',NEW.event_id)
  ON CONFLICT(kind,id) DO UPDATE SET retry_at=now();
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER event_vector_context_match AFTER INSERT OR UPDATE OF embedding,profile,version ON communication_event_embeddings
 FOR EACH ROW EXECUTE FUNCTION enqueue_context_vector_match();
CREATE TRIGGER realtime_change AFTER INSERT OR UPDATE OR DELETE ON context_links
 FOR EACH ROW EXECUTE FUNCTION improver_notify_change('context_links');
