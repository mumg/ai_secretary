-- Payloads contain identifiers only. PostgreSQL emits them after COMMIT.
CREATE FUNCTION improver_notify_chat_live() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE request UUID;
BEGIN
 IF TG_TABLE_NAME='chat_requests' THEN
  request := COALESCE(NEW.id,OLD.id);
  IF TG_OP<>'DELETE' AND NEW.status='PENDING' THEN
   PERFORM pg_notify('improver_processing_wake',TG_TABLE_SCHEMA);
  END IF;
  IF TG_OP='UPDATE' AND (OLD.status,OLD.control_state,OLD.answer,OLD.references::jsonb,OLD.error)
   IS NOT DISTINCT FROM (NEW.status,NEW.control_state,NEW.answer,NEW.references::jsonb,NEW.error) THEN
   RETURN NULL;
  END IF;
 ELSE
  request := COALESCE(NEW.request_id,OLD.request_id);
  IF TG_TABLE_NAME='chat_activity' THEN
   IF COALESCE(NEW.kind,'') NOT IN ('user','assistant')
    AND COALESCE(OLD.kind,'') NOT IN ('user','assistant') THEN RETURN NULL; END IF;
  END IF;
 END IF;
 PERFORM pg_notify('improver_chat_live',json_build_object('schema',TG_TABLE_SCHEMA,'request_id',request)::text);
 RETURN NULL;
END;
$$;
CREATE TRIGGER chat_live_notify AFTER INSERT OR UPDATE OR DELETE ON chat_requests
 FOR EACH ROW EXECUTE FUNCTION improver_notify_chat_live();
CREATE TRIGGER chat_live_notify AFTER INSERT OR UPDATE OR DELETE ON chat_request_live
 FOR EACH ROW EXECUTE FUNCTION improver_notify_chat_live();
CREATE TRIGGER chat_live_notify AFTER INSERT OR UPDATE OR DELETE ON chat_activity
 FOR EACH ROW EXECUTE FUNCTION improver_notify_chat_live();

-- Wake executors for ready work and changed deadlines, including raw SQL writes.
CREATE FUNCTION improver_notify_workflow_ready() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='wf_runs' THEN
  IF TG_OP='INSERT' OR OLD.state IS DISTINCT FROM NEW.state THEN
   PERFORM pg_notify('improver_processing_wake',TG_TABLE_SCHEMA);
  END IF;
  RETURN NULL;
 END IF;
 IF NEW.state IN ('PENDING','RETRY','WAITING_TIME','WAITING_CHILDREN','WAITING_MAIL','WAITING_CALENDAR','WAITING_PLUGIN') AND
  (TG_OP='INSERT' OR (OLD.state,OLD.next_at,OLD.operation) IS DISTINCT FROM (NEW.state,NEW.next_at,NEW.operation)) THEN
  PERFORM pg_notify('improver_processing_wake',TG_TABLE_SCHEMA);
 END IF;
 RETURN NULL;
END;
$$;
CREATE TRIGGER workflow_ready_notify AFTER INSERT OR UPDATE ON wf_steps
 FOR EACH ROW EXECUTE FUNCTION improver_notify_workflow_ready();
CREATE TRIGGER workflow_ready_notify AFTER INSERT OR UPDATE ON wf_runs
 FOR EACH ROW EXECUTE FUNCTION improver_notify_workflow_ready();
