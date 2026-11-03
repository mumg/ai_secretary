-- Workflow execution can temporarily use a simulation search_path. Resolve
-- the owning run beside the trigger table, never in that temporary schema.
CREATE OR REPLACE FUNCTION improver_notify_chat_processing() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE is_chat BOOLEAN;
BEGIN
 IF TG_TABLE_NAME='wf_runs' THEN
  IF NEW.object_type<>'chat' THEN RETURN NULL; END IF;
 ELSIF TG_TABLE_NAME='wf_steps' THEN
  EXECUTE format('SELECT EXISTS(SELECT 1 FROM %I.wf_runs WHERE id=$1 AND object_type=$2)',TG_TABLE_SCHEMA)
   INTO is_chat USING NEW.run_id,'chat';
  IF NOT is_chat THEN RETURN NULL; END IF;
 ELSIF TG_TABLE_NAME='chat_activity' THEN
  IF NEW.kind<>'user' THEN RETURN NULL; END IF;
 END IF;
 PERFORM pg_notify('improver_chat_processing_wake',TG_TABLE_SCHEMA);
 RETURN NULL;
END;
$$;
