-- Terminal durations must survive status refreshes and reconnects, including
-- failures/cancellation that bypass the normal successful workflow finisher.
UPDATE chat_requests SET completed_at=updated_at
 WHERE status IN ('COMPLETED','FAILED') AND completed_at IS NULL;

CREATE FUNCTION improver_chat_completion_time() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status IN ('COMPLETED','FAILED') THEN
  IF TG_OP='UPDATE' AND OLD.status IN ('COMPLETED','FAILED') AND OLD.status=NEW.status THEN
   NEW.completed_at := COALESCE(OLD.completed_at,NEW.completed_at,clock_timestamp());
  ELSE
   NEW.completed_at := COALESCE(NEW.completed_at,clock_timestamp());
  END IF;
 ELSE
  NEW.completed_at := NULL;
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER chat_completion_time BEFORE INSERT OR UPDATE ON chat_requests
 FOR EACH ROW EXECUTE FUNCTION improver_chat_completion_time();
