-- This shared deadline is an admission penalty, never a sleeping model slot.
CREATE TABLE llm_chat_priority (
 connection_id TEXT PRIMARY KEY,
 blocked_until TIMESTAMPTZ NOT NULL
);

-- Chat execution has a dedicated listener and queue, including child steps.
CREATE FUNCTION improver_notify_chat_processing() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='wf_runs' THEN
  IF NEW.object_type<>'chat' THEN RETURN NULL; END IF;
 ELSIF TG_TABLE_NAME='wf_steps' THEN
  IF NOT EXISTS(SELECT 1 FROM wf_runs WHERE id=NEW.run_id AND object_type='chat') THEN RETURN NULL; END IF;
 ELSIF TG_TABLE_NAME='chat_activity' THEN
  IF NEW.kind<>'user' THEN RETURN NULL; END IF;
 END IF;
 PERFORM pg_notify('improver_chat_processing_wake',TG_TABLE_SCHEMA);
 RETURN NULL;
END;
$$;
CREATE TRIGGER chat_processing_notify AFTER INSERT OR UPDATE ON chat_requests
 FOR EACH ROW EXECUTE FUNCTION improver_notify_chat_processing();
CREATE TRIGGER chat_processing_notify AFTER INSERT OR UPDATE ON chat_activity
 FOR EACH ROW EXECUTE FUNCTION improver_notify_chat_processing();
CREATE TRIGGER chat_processing_notify AFTER INSERT OR UPDATE ON wf_runs
 FOR EACH ROW EXECUTE FUNCTION improver_notify_chat_processing();
CREATE TRIGGER chat_processing_notify AFTER INSERT OR UPDATE ON wf_steps
 FOR EACH ROW EXECUTE FUNCTION improver_notify_chat_processing();
