package support

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"
)

var mtsLinkMetrics = metric(
	"sources", "enabled_sources", "source_errors", "enabled_plugins", "tracked_chats",
	"chats_with_messages", "messages", "messages_pending", "messages_processing", "messages_failed", "messages_completed", "eligible_messages",
	"threads", "missing_threads", "threads_without_summary", "threads_with_completed_messages", "threads_without_completed_messages",
	"topics_ready", "topics_pending", "topics_processing", "topics_failed", "topics_exhausted", "topics_stale", "topics_due",
	"topic_workflows_active", "topic_workflows_failed", "builtin_summary_enabled", "paused",
)

// Only fixed aggregate columns leave the database. The source/chat identifiers
// used in joins remain local; neither bodies nor catalog titles are selected.
// A tracked chat is a selected group/channel, including the common project.
const mtsLinkSQL = `WITH sources AS (
 SELECT s.id,s.enabled,coalesce(s.last_error,'')<>'' AS failed FROM communication_sources s
 WHERE s.source_type='mts_link' OR EXISTS (SELECT 1 FROM plugin_installations p WHERE p.source_id=s.id AND p.package_id='mts_link_meetings' AND NOT p.is_template AND NOT p.is_adapter)
), tracked AS (
 SELECT c.source_id,c.thread_external_id FROM communication_thread_projects c JOIN sources s ON s.id=c.source_id
 WHERE c.tracked AND c.thread_external_id LIKE 'mts-chat:%'
), events AS (
 SELECT e.source_id,e.thread_external_id,e.analysis_state,
  e.analysis_state='COMPLETED' AND NOT e.is_mailing AND upper(coalesce(e.raw_headers::jsonb->>'Calendar-Method',''))<>'REPLY' AS eligible
 FROM communication_events e JOIN sources s ON s.id=e.source_id
 WHERE e.event_type='message' AND e.thread_external_id LIKE 'mts-chat:%'
 AND ($1::integer=0 OR EXISTS (SELECT 1 FROM tracked c WHERE c.source_id=e.source_id AND c.thread_external_id=e.thread_external_id))
), counts AS (
 SELECT source_id,thread_external_id,count(*) AS messages,count(*) FILTER (WHERE eligible) AS eligible FROM events GROUP BY source_id,thread_external_id
), threads AS (
 SELECT t.id,t.source_id,t.thread_external_id,t.topic_summary_status,t.topic_summary_attempts,t.topic_summary_retry_at,t.updated_at,
  t.topic_summary_target_version,t.topic_summary_target_count,coalesce(c.eligible,0) AS eligible,
  btrim(coalesce(t.summary,''))<>'' AS has_summary
 FROM conversation_threads t JOIN sources s ON s.id=t.source_id
 LEFT JOIN counts c ON c.source_id=t.source_id AND c.thread_external_id=t.thread_external_id
 WHERE t.thread_external_id LIKE 'mts-chat:%'
 AND ($1::integer=0 OR EXISTS (SELECT 1 FROM tracked c WHERE c.source_id=t.source_id AND c.thread_external_id=t.thread_external_id))
), runs AS (
 SELECT r.state FROM wf_runs r JOIN threads t ON r.object_id=t.id::text
 WHERE r.object_type='thread_topics' AND r.mode='live'
)
SELECT
 (SELECT count(*) FROM sources),
 (SELECT count(*) FROM sources WHERE enabled),
 (SELECT count(*) FROM sources WHERE failed),
 (SELECT count(*) FROM plugin_installations p JOIN sources s ON s.id=p.source_id WHERE p.enabled AND p.package_id='mts_link_meetings' AND NOT p.is_template AND NOT p.is_adapter),
 (SELECT count(*) FROM tracked),
 (SELECT count(*) FROM counts),
 (SELECT count(*) FROM events),
 (SELECT count(*) FROM events WHERE analysis_state='PENDING'),
 (SELECT count(*) FROM events WHERE analysis_state='PROCESSING'),
 (SELECT count(*) FROM events WHERE analysis_state='FAILED'),
 (SELECT count(*) FROM events WHERE analysis_state='COMPLETED'),
 (SELECT count(*) FROM events WHERE eligible),
 (SELECT count(*) FROM threads),
 (SELECT count(*) FROM counts c WHERE NOT EXISTS (SELECT 1 FROM threads t WHERE t.source_id=c.source_id AND t.thread_external_id=c.thread_external_id)),
 (SELECT count(*) FROM threads WHERE NOT has_summary),
 (SELECT count(*) FROM threads WHERE eligible>0),
 (SELECT count(*) FROM threads WHERE eligible=0),
 (SELECT count(*) FROM threads WHERE topic_summary_status='READY' AND has_summary),
 (SELECT count(*) FROM threads WHERE topic_summary_status='PENDING'),
 (SELECT count(*) FROM threads WHERE topic_summary_status='PROCESSING'),
 (SELECT count(*) FROM threads WHERE topic_summary_status='FAILED'),
 (SELECT count(*) FROM threads WHERE topic_summary_status='FAILED' AND topic_summary_attempts>=3),
 (SELECT count(*) FROM threads WHERE topic_summary_status='PROCESSING' AND updated_at<now()-interval '30 minutes'),
 (SELECT count(*) FROM threads WHERE eligible>0 AND
  (topic_summary_target_version IS DISTINCT FROM 'thread-topics-v1' OR topic_summary_target_count IS DISTINCT FROM eligible OR
   (topic_summary_status IN ('PENDING','FAILED') AND topic_summary_attempts<3 AND (topic_summary_retry_at IS NULL OR topic_summary_retry_at<=now())) OR
   (topic_summary_status='PROCESSING' AND updated_at<now()-interval '30 minutes'))
  AND (topic_summary_status<>'PROCESSING' OR updated_at<now()-interval '30 minutes')),
 (SELECT count(*) FROM runs WHERE state IN ('PENDING','RUNNING')),
 (SELECT count(*) FROM runs WHERE state='FAILED'),
 (SELECT count(*) FROM wf_definitions WHERE id='builtin.thread_topics' AND enabled AND deleted_at IS NULL AND published_version>0),
 (SELECT count(*) FROM system_settings WHERE id=1 AND payload::jsonb->'worker'->>'processing_paused'='true')`

func (h *LocalHost) mtsLinkProbe(ctx context.Context, target int) Result {
	if target < 0 || target > 1 {
		return Result{Status: "invalid_request"}
	}
	conn, err := h.db(ctx)
	if err != nil {
		return Result{Status: "unavailable"}
	}
	defer conn.Close(context.Background())
	return mtsLinkAggregate(ctx, conn, target)
}

func mtsLinkAggregate(ctx context.Context, conn *pgx.Conn, target int) Result {
	var revision string
	if conn.QueryRow(ctx, "SELECT version_num FROM alembic_version").Scan(&revision) != nil {
		return Result{Status: "failed"}
	}
	number, err := strconv.Atoi(revision)
	if err != nil || number != 92 {
		return Result{Status: "unsupported"}
	}
	values := make([]int64, len(mtsLinkMetrics))
	destinations := make([]any, len(values))
	for i := range values {
		destinations[i] = &values[i]
	}
	if conn.QueryRow(ctx, mtsLinkSQL, target).Scan(destinations...) != nil {
		return Result{Status: "failed"}
	}
	m := make(map[string]int64, len(values))
	for i, key := range mtsLinkMetrics {
		m[key] = values[i]
	}
	r := report(m)
	if m["paused"] > 0 || m["source_errors"] > 0 || m["messages_failed"] > 0 || m["topics_failed"] > 0 || m["topics_stale"] > 0 {
		r.Status = "warning"
	}
	return r
}
