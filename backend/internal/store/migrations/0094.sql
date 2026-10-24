-- Recover messages imported before conversation-level processing existed.
UPDATE communication_events SET thread_external_id=external_id WHERE event_type='message' AND coalesce(thread_external_id,'')='';
INSERT INTO conversation_threads(id,source_id,source_type,thread_external_id,title,participants,event_count,first_event_at,last_event_at,latest_event_id)
 SELECT gen_random_uuid(),source_id,source_type,thread_external_id,subject,participants,message_count,first_at,last_at,id FROM (
  SELECT e.*,count(*) OVER w AS message_count,min(occurred_at) OVER w AS first_at,max(occurred_at) OVER w AS last_at,
   row_number() OVER(PARTITION BY source_id,thread_external_id ORDER BY occurred_at DESC,id DESC) AS latest
  FROM communication_events e WHERE event_type='message' AND analysis_state NOT IN ('SKIPPED','IGNORED') AND NOT is_mailing
  WINDOW w AS(PARTITION BY source_id,thread_external_id)
 ) ranked WHERE latest=1 ON CONFLICT(source_id,thread_external_id) DO NOTHING;

-- Chat messages are now summarized as a conversation, without automatic
-- per-message workflows. Preserve completed history, tasks and original data.
WITH RECURSIVE retired AS (
 SELECT r.id FROM wf_runs r WHERE r.mode='live' AND r.state NOT IN ('COMPLETED','CANCELLED','REJECTED') AND (
  (r.object_type='event' AND EXISTS(SELECT 1 FROM communication_events e WHERE e.id::text=r.object_id AND e.event_type='message')) OR
  (r.object_type='thread_topics' AND EXISTS(SELECT 1 FROM conversation_threads t JOIN communication_events e ON e.source_id=t.source_id AND e.thread_external_id=t.thread_external_id WHERE t.id::text=r.object_id AND e.event_type='message')))
 UNION SELECT child.id FROM wf_runs child JOIN retired parent ON child.parent_id=parent.id
), stopped AS (
 UPDATE wf_runs SET state='CANCELLED',error='',updated_at=now() WHERE id IN(SELECT id FROM retired) RETURNING id
), stopped_steps AS (
UPDATE wf_steps SET state='CANCELLED',lease_token=NULL,lease_until=NULL,updated_at=now()
 WHERE run_id IN(SELECT id FROM stopped) AND state NOT IN ('COMPLETED','SKIPPED','CANCELLED') RETURNING id
)
UPDATE wf_reviews SET state='CANCELLED',updated_at=now() WHERE run_id IN(SELECT id FROM stopped) AND state='PENDING';
UPDATE communication_events SET analysis_state='PENDING',analysis_error=NULL,next_analysis_at=NULL,wf_run_id=NULL
 WHERE event_type='message' AND analysis_state IN ('PROCESSING','FAILED');
UPDATE conversation_threads t SET topic_summary_status='PENDING',topic_summary_target_version='chat-summary-v1:pending',
 topic_summary_retry_at=NULL,topic_summary_attempts=0,topic_summary_error=NULL,topics='[]',topic_changes='[]'
 WHERE EXISTS(SELECT 1 FROM communication_events e WHERE e.source_id=t.source_id AND e.thread_external_id=t.thread_external_id AND e.event_type='message');

UPDATE llm_analysis_runs r SET status='cancelled',updated_at=now()
 WHERE status='running' AND purpose<>'conversation_summary' AND (
  EXISTS(SELECT 1 FROM communication_events e WHERE e.id=r.scope_id AND e.event_type='message') OR
  (purpose='thread_topics' AND EXISTS(SELECT 1 FROM conversation_threads t JOIN communication_events e ON e.source_id=t.source_id AND e.thread_external_id=t.thread_external_id WHERE t.id=r.scope_id AND e.event_type='message')));

-- One task/assignment can be supported by several messages from its batch.
CREATE TABLE IF NOT EXISTS conversation_action_sources (
 task_id UUID REFERENCES tasks(id) ON DELETE CASCADE,
 delegation_id UUID REFERENCES delegations(id) ON DELETE CASCADE,
 event_id UUID NOT NULL REFERENCES communication_events(id) ON DELETE CASCADE,
 evidence TEXT NOT NULL,
 CHECK ((task_id IS NOT NULL)::integer+(delegation_id IS NOT NULL)::integer=1),
 UNIQUE(task_id,event_id),UNIQUE(delegation_id,event_id)
);
CREATE INDEX IF NOT EXISTS ix_conversation_action_source_event ON conversation_action_sources(event_id);
