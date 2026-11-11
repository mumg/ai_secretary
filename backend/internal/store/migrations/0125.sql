-- Collapse automatic message suggestions into one task/conversation link.
-- Explicitly confirmed message links remain exactly as the user created them.
WITH message_links AS (
 SELECT l.*,CASE WHEN l.left_kind='task' THEN l.left_id ELSE l.right_id END AS task_id,
 CASE WHEN l.left_kind='event' THEN l.left_id ELSE l.right_id END AS event_id
 FROM context_links l WHERE l.relation='related'
 AND ((l.left_kind='task' AND l.right_kind='event') OR (l.left_kind='event' AND l.right_kind='task'))
 AND ((l.origin='automatic' AND l.state='suggested') OR l.state='rejected')
), grouped AS (
 SELECT l.task_id,t.id AS thread_id,bool_or(l.state='rejected') AS rejected,
 min(l.created_at) AS created_at
 FROM message_links l JOIN communication_events e ON e.id=l.event_id
 JOIN conversation_threads t ON t.source_id=e.source_id AND t.thread_external_id=e.thread_external_id
 GROUP BY l.task_id,t.id
)
INSERT INTO context_links(left_kind,left_id,right_kind,right_id,relation,state,origin,reason,created_at)
 SELECT 'task',task_id,'thread',thread_id,'related',
 CASE WHEN rejected THEN 'rejected' ELSE 'suggested' END,
 CASE WHEN rejected THEN 'manual' ELSE 'automatic' END,
 CASE WHEN rejected THEN 'Сохранён отказ от связи с сообщением этой переписки'
 ELSE 'Совпадения сообщений объединены в связь с целой перепиской; требуется подтверждение' END,created_at
 FROM grouped
 ON CONFLICT(left_kind,left_id,right_kind,right_id,relation) DO UPDATE
 SET state='rejected',origin='manual',reason=excluded.reason,updated_at=now()
 WHERE context_links.state='suggested' AND context_links.origin='automatic' AND excluded.state='rejected';
DELETE FROM context_links WHERE origin='automatic' AND state='suggested' AND (left_kind='event' OR right_kind='event');
INSERT INTO context_match_queue(kind,id) SELECT 'task',id FROM tasks WHERE status NOT IN ('COMPLETED','CANCELLED')
 ON CONFLICT(kind,id) DO UPDATE SET retry_at=now(),attempts=0,error=NULL;

-- If a message was processed before its thread was created, revisit it once
-- the real source/thread identity exists. Matching must never invent a thread.
CREATE FUNCTION enqueue_context_new_thread() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO context_match_queue(kind,id)
 SELECT 'event',e.id FROM communication_events e WHERE e.source_id=NEW.source_id AND e.thread_external_id=NEW.thread_external_id
 AND NOT e.is_mailing AND e.analysis_state NOT IN ('IGNORED','SKIPPED')
 ON CONFLICT(kind,id) DO UPDATE SET retry_at=now();
 RETURN NEW;
END $$;
CREATE TRIGGER context_new_thread AFTER INSERT ON conversation_threads FOR EACH ROW EXECUTE FUNCTION enqueue_context_new_thread();

-- Search every message but return its conversation identity before applying
-- candidate limits. A busy chain must not crowd all other conversations out.
CREATE VIEW context_match_materials AS
 SELECT 'thread'::text AS kind,t.id,c.title,c.content,c.status,c.event_id,c.projects,c.updated_at,c.search_vector
 FROM context_entities c JOIN communication_events e ON c.kind='event' AND e.id=c.id
 JOIN conversation_threads t ON t.source_id=e.source_id AND t.thread_external_id=e.thread_external_id
 UNION ALL SELECT * FROM context_entities WHERE kind IN ('thread','result');
