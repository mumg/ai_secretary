-- Existing history stays read. Only results produced after this migration notify.
ALTER TABLE chat_requests ADD COLUMN result_revision INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chat_requests ADD COLUMN read_revision INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chat_requests ADD CONSTRAINT chat_result_read_revision
 CHECK (read_revision >= 0 AND read_revision <= result_revision);

CREATE FUNCTION chat_result_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status IN ('COMPLETED','FAILED') THEN
  IF TG_OP = 'INSERT' THEN
   NEW.result_revision := 1;
   NEW.read_revision := 0;
  ELSIF OLD.status IS DISTINCT FROM NEW.status
     OR OLD.answer IS DISTINCT FROM NEW.answer
     OR OLD.error IS DISTINCT FROM NEW.error
     OR to_jsonb(OLD."references") IS DISTINCT FROM to_jsonb(NEW."references") THEN
   NEW.result_revision := OLD.result_revision + 1;
  END IF;
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER chat_result_revision BEFORE INSERT OR UPDATE ON chat_requests
 FOR EACH ROW EXECUTE FUNCTION chat_result_revision();
CREATE INDEX chat_requests_unread_results ON chat_requests(session_id)
 WHERE status IN ('COMPLETED','FAILED') AND result_revision > read_revision;
