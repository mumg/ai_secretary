-- Durable desktop delivery is independent of reading a business object.
ALTER TABLE tasks ADD COLUMN notification_revision UUID;
ALTER TABLE delegations ADD COLUMN notification_revision UUID;
ALTER TABLE meeting_results ADD COLUMN notification_revision UUID;
ALTER TABLE meeting_results ADD COLUMN viewed_at TIMESTAMPTZ;
UPDATE meeting_results SET viewed_at=now();
CREATE TABLE ui_notification_objects (
 kind TEXT NOT NULL CHECK(kind IN ('task','delegation','result','chat')),
 object_id UUID NOT NULL, revision UUID NOT NULL, title TEXT NOT NULL,
 session_id UUID, unread BOOLEAN NOT NULL, changed_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(kind,object_id)
);
CREATE TABLE desktop_notification_devices(id UUID PRIMARY KEY,created_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE desktop_notification_deliveries(
 device_id UUID NOT NULL REFERENCES desktop_notification_devices(id) ON DELETE CASCADE,
 kind TEXT NOT NULL,object_id UUID NOT NULL,revision UUID NOT NULL,
 PRIMARY KEY(device_id,kind,object_id),
 FOREIGN KEY(kind,object_id) REFERENCES ui_notification_objects(kind,object_id) ON DELETE CASCADE
);
CREATE INDEX ui_notification_unread ON ui_notification_objects(changed_at,object_id) WHERE unread;
CREATE FUNCTION ui_notification_content(kind TEXT,payload JSONB) RETURNS JSONB LANGUAGE sql IMMUTABLE AS $$
 SELECT jsonb_object_agg(k,payload->k) FROM unnest(CASE kind
 WHEN 'task' THEN ARRAY['title','description','status','priority','due_at','evidence']
 WHEN 'delegation' THEN ARRAY['title','description','expected_result','assignee_name','assignee_email','status','due_at','evidence']
 ELSE ARRAY['title','summary','decisions','agreements','meeting_url','starts_at','ends_at','calendar_meeting_id','parent_result_id'] END) k
$$;
CREATE FUNCTION ui_notification_prepare() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' OR ui_notification_content(TG_ARGV[0],to_jsonb(NEW)) IS DISTINCT FROM ui_notification_content(TG_ARGV[0],to_jsonb(OLD)) THEN
  NEW.notification_revision:=gen_random_uuid();
  NEW.viewed_at:=NULL;
 END IF;
 RETURN NEW;
END; $$;
CREATE FUNCTION ui_notification_publish() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE k TEXT:=TG_ARGV[0]; token UUID; needs_read BOOLEAN; object_title TEXT; target_session UUID;
BEGIN
 IF TG_OP='DELETE' THEN
  DELETE FROM ui_notification_objects WHERE kind=k AND object_id=OLD.id;
  IF k='result' THEN IF OLD.parent_result_id IS NOT NULL THEN UPDATE meeting_results SET notification_revision=gen_random_uuid(),viewed_at=NULL WHERE id=OLD.parent_result_id;END IF;END IF;
  RETURN OLD;
 END IF;
 IF k='chat' THEN
  IF NEW.session_id IS NULL THEN RETURN NEW; END IF;
  IF NEW.status NOT IN ('COMPLETED','FAILED') OR NEW.result_revision<=NEW.read_revision THEN
   UPDATE ui_notification_objects SET unread=false WHERE kind=k AND object_id=NEW.id;
   RETURN NEW;
  END IF;
  IF TG_OP='UPDATE' AND NEW.result_revision=OLD.result_revision THEN RETURN NEW; END IF;
  token:=gen_random_uuid();needs_read:=true;object_title:=left(NEW.query,200);target_session:=NEW.session_id;
 ELSE
  token:=NEW.notification_revision;needs_read:=NEW.viewed_at IS NULL;object_title:=NEW.title;
  IF k='result' THEN
  IF NEW.parent_result_id IS NOT NULL THEN
   DELETE FROM ui_notification_objects WHERE kind=k AND object_id=NEW.id;
   IF TG_OP='INSERT' OR NEW.notification_revision IS DISTINCT FROM OLD.notification_revision THEN
    UPDATE meeting_results SET notification_revision=gen_random_uuid(),viewed_at=NULL WHERE id=NEW.parent_result_id;
   END IF;
   RETURN NEW;
  END IF;
  IF btrim(coalesce(NEW.summary,''))='' THEN
   DELETE FROM ui_notification_objects WHERE kind=k AND object_id=NEW.id;RETURN NEW;
  END IF;
  END IF;
  IF TG_OP='UPDATE' AND NEW.notification_revision IS NOT DISTINCT FROM OLD.notification_revision THEN
   UPDATE ui_notification_objects SET unread=needs_read WHERE kind=k AND object_id=NEW.id;
   RETURN NEW;
  END IF;
 END IF;
 IF token IS NOT NULL THEN
  INSERT INTO ui_notification_objects(kind,object_id,revision,title,session_id,unread)
   VALUES(k,NEW.id,token,object_title,target_session,needs_read)
  ON CONFLICT(kind,object_id) DO UPDATE SET revision=excluded.revision,title=excluded.title,
   session_id=excluded.session_id,unread=excluded.unread,changed_at=clock_timestamp();
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER ui_notification_prepare BEFORE INSERT OR UPDATE ON tasks FOR EACH ROW EXECUTE FUNCTION ui_notification_prepare('task');
CREATE TRIGGER ui_notification_publish AFTER INSERT OR UPDATE OR DELETE ON tasks FOR EACH ROW EXECUTE FUNCTION ui_notification_publish('task');
CREATE TRIGGER ui_notification_prepare BEFORE INSERT OR UPDATE ON delegations FOR EACH ROW EXECUTE FUNCTION ui_notification_prepare('delegation');
CREATE TRIGGER ui_notification_publish AFTER INSERT OR UPDATE OR DELETE ON delegations FOR EACH ROW EXECUTE FUNCTION ui_notification_publish('delegation');
CREATE TRIGGER ui_notification_prepare BEFORE INSERT OR UPDATE ON meeting_results FOR EACH ROW EXECUTE FUNCTION ui_notification_prepare('result');
CREATE TRIGGER ui_notification_publish AFTER INSERT OR UPDATE OR DELETE ON meeting_results FOR EACH ROW EXECUTE FUNCTION ui_notification_publish('result');
CREATE TRIGGER ui_notification_publish AFTER INSERT OR UPDATE OR DELETE ON chat_requests FOR EACH ROW EXECUTE FUNCTION ui_notification_publish('chat');
