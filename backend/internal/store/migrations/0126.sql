-- Links are now created only by an explicit user action. Preserve confirmed
-- links (including previously accepted suggestions) and recorded rejections.
DELETE FROM context_links WHERE origin='automatic' AND state='suggested';

DROP TRIGGER event_vector_context_match ON communication_event_embeddings;
DROP FUNCTION enqueue_context_vector_match();
DROP TRIGGER context_new_thread ON conversation_threads;
DROP FUNCTION enqueue_context_new_thread();

-- Keep node registration and cascading link cleanup without scheduling matches.
CREATE OR REPLACE FUNCTION enqueue_context_match() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  DELETE FROM context_nodes WHERE kind=TG_ARGV[0] AND id=OLD.id;
  RETURN OLD;
 END IF;
 INSERT INTO context_nodes(kind,id) VALUES(TG_ARGV[0],NEW.id) ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
ALTER FUNCTION enqueue_context_match() RENAME TO sync_context_node;
ALTER TRIGGER task_context_match ON tasks RENAME TO task_context_node;
ALTER TRIGGER delegation_context_match ON delegations RENAME TO delegation_context_node;
ALTER TRIGGER event_context_match ON communication_events RENAME TO event_context_node;
ALTER TRIGGER thread_context_match ON conversation_threads RENAME TO thread_context_node;
ALTER TRIGGER result_context_match ON meeting_results RENAME TO result_context_node;
DROP VIEW context_match_materials;
DROP TABLE context_match_queue;
DROP TABLE context_task_embeddings;
