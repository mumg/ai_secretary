-- Publication, activation and deletion change actions on already open objects.
-- Notify only the topic; no graph content or object data enters the channel.
CREATE TRIGGER realtime_change AFTER INSERT OR UPDATE OR DELETE ON wf_definitions
 FOR EACH ROW EXECUTE FUNCTION improver_notify_change('workflows');
