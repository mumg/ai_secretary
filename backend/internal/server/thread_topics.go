package server

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// Bump this revision only when topic extraction rules change. A release with
// unchanged rules must not reprocess every historical conversation.
const threadTopicsRevision = "thread-topics-v1"

// Topic summaries are rebuilt from the original messages, independently of
// task extraction. A changed algorithm revision or analyzed message count
// invalidates the prior summary once.
var threadTopicsClaimSQL = `SELECT t.*, stats.message_count,stats.is_chat,stats.expected_version FROM conversation_threads t
            CROSS JOIN LATERAL (` + threadSummaryStatisticsSQL + `) stats
            WHERE stats.message_count>0 AND
                (t.topic_summary_target_version IS DISTINCT FROM stats.expected_version OR
                 t.topic_summary_target_count IS DISTINCT FROM stats.message_count OR
                 (t.topic_summary_status='READY' AND stats.pending_messages) OR
 (t.topic_summary_status='CANCELLED' AND ` + threadCancelledNewDataSQL("t") + `) OR
                 (t.topic_summary_status IN ('PENDING','FAILED') AND t.topic_summary_attempts<3 AND
                  (t.topic_summary_retry_at IS NULL OR t.topic_summary_retry_at<=now())) OR
                 (t.topic_summary_status='PROCESSING' AND t.updated_at<now()-interval '30 minutes'))
                AND (t.topic_summary_status<>'PROCESSING' OR t.updated_at<now()-interval '30 minutes')
                AND NOT ` + processingActiveSQL("thread_topics", "t.id") + `
                AND NOT EXISTS(SELECT 1 FROM communication_events pending_mail WHERE pending_mail.source_id=t.source_id
 AND pending_mail.thread_external_id=t.thread_external_id AND pending_mail.event_type='email' AND ` + eventBlockingSQL("pending_mail", true) + `)
 AND NOT EXISTS(SELECT 1 FROM communication_sources source WHERE source.id=t.source_id AND source.sync_in_progress)
            ORDER BY ` + processingPrioritySQL("thread_topics", "t.id") + ` t.last_event_at DESC FOR UPDATE OF t SKIP LOCKED LIMIT 1`

func (s *Server) processThreadTopics(ctx context.Context) bool {
	var threadID any
	var attempts int
	var chat bool
	claim, err := s.job(ctx, func(q *request) bool {
		if q.processingPaused() {
			return false
		}
		q.prepareQueuedMail()
		rows := q.rows(threadTopicsClaimSQL)
		if len(rows) == 0 {
			return false
		}
		thread := rows[0]
		threadID = thread["id"]
		count := int(num(thread, "message_count"))
		chat = boolean(thread, "is_chat")
		revision := str(thread, "expected_version")
		attempts = int(num(thread, "topic_summary_attempts")) + 1
		if str(thread, "topic_summary_target_version") != revision || int(num(thread, "topic_summary_target_count")) != count {
			attempts = 1
		}
		q.update("conversation_threads", threadID, M{"topic_summary_status": "PROCESSING", "topic_summary_target_version": revision, "topic_summary_target_count": count, "topic_summary_attempts": attempts, "topic_summary_error": nil, "topic_summary_retry_at": nil})
		q.clearProcessingPriority("thread_topics", threadID)
		q.wfExec(`DELETE FROM wf_sessions WHERE id=$1`, "processing-cancel:thread_topics:"+str(thread, "id"))
		return true
	})
	if err != nil || !claim {
		if err != nil {
			slog.Error("cannot claim thread topic summary", "error_type", fmt.Sprintf("%T", err))
		}
		return false
	}
	var workflowID string
	_, err = s.job(ctx, func(q *request) bool {
		if chat {
			thread := q.one("SELECT * FROM conversation_threads WHERE id=$1 AND topic_summary_status='PROCESSING'", threadID)
			q.summarizeChatThread(thread)
		} else {
			thread := q.one("SELECT * FROM conversation_threads WHERE id=$1 AND topic_summary_status='PROCESSING' FOR UPDATE", threadID)
			workflowID = q.workflowStartBackground("thread_topics.requested", "thread_topics", str(thread, "id"), thread)
		}
		return true
	})
	if err == nil && workflowID != "" {
		s.drainWorkflow(ctx, workflowID)
	}

	if err != nil {
		retryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		var retry any
		if attempts < 3 {
			retry = time.Now().UTC().Add(time.Duration(attempts*attempts) * time.Minute)
		}
		_, updateErr := s.Pool.Exec(retryCtx, "UPDATE conversation_threads SET topic_summary_status='FAILED',topic_summary_error=$2,topic_summary_retry_at=$3,updated_at=now() WHERE id=$1 AND topic_summary_status='PROCESSING'", threadID, "Не удалось обновить резюме переписки", retry)
		if updateErr != nil {
			slog.Error("cannot record thread topic summary failure", "error_type", fmt.Sprintf("%T", updateErr))
		}
		slog.Warn("thread topic summary failed", "thread_id", threadID, "attempt", attempts, "error_type", fmt.Sprintf("%T", err))
	}
	return true
}

func (q *request) threadTopicsCurrent(thread M) bool {
	return boolean(q.one(`SELECT EXISTS(SELECT 1 FROM conversation_threads t
 CROSS JOIN LATERAL (`+threadSummaryStatisticsSQL+`) stats
 WHERE t.id=$1 AND t.topic_summary_status IN ('PROCESSING','FAILED','PENDING')
 AND t.topic_summary_target_version=stats.expected_version AND t.topic_summary_target_count=stats.message_count
 AND stats.expected_version=$2 AND stats.message_count=$3) AS current`,
		thread["id"], thread["topic_summary_target_version"], thread["topic_summary_target_count"]), "current")
}

func (q *request) requireCurrentThreadTopics(thread M) {
	if !q.threadTopicsCurrent(thread) {
		fail(409, "Набор писем изменился во время анализа переписки")
	}
}

func (q *request) retireThreadTopicsWorkflow(run, thread M) {
	q.workflowCancel(run, true)
	// Do not reset a successor snapshot or undo a user cancellation.
	q.exec(`UPDATE conversation_threads SET topic_summary_status='PENDING',topic_summary_attempts=0,
 topic_summary_error=NULL,topic_summary_retry_at=NULL,updated_at=now() WHERE id=$1
 AND topic_summary_status IN ('PROCESSING','FAILED')
 AND topic_summary_target_version=$2 AND topic_summary_target_count=$3`,
		thread["id"], thread["topic_summary_target_version"], thread["topic_summary_target_count"])
	q.exec("SELECT pg_notify('improver_processing_wake','')")
}

func threadMessageParts(events []M) ([]M, map[string]string) {
	parts := []M{}
	bodies := map[string]string{}
	for _, event := range events {
		body := cleanEmail(str(event, "body"))
		if body == "" {
			body = str(event, "body")
		}
		id := str(event, "id")
		bodies[id] = body
		runes := []rune(body)
		if len(runes) == 0 {
			parts = append(parts, M{"event_id": id, "occurred_at": event["occurred_at"], "author": event["author"], "subject": event["subject"], "body": ""})
			continue
		}
		for start := 0; start < len(runes); start += 1800 {
			end := min(start+1800, len(runes))
			parts = append(parts, M{"event_id": id, "occurred_at": event["occurred_at"], "author": event["author"], "subject": event["subject"], "body": string(runes[start:end])})
		}
	}
	return parts, bodies
}

func threadMessageBatches(parts []M) [][]M {
	batches := [][]M{}
	batch := []M{}
	size := 0
	for _, part := range parts {
		if len(batch) > 0 && (size+len([]rune(str(part, "body"))) > 3500 || len(batch) == 2) {
			batches = append(batches, batch)
			batch, size = []M{}, 0
		}
		batch = append(batch, part)
		size += len([]rune(str(part, "body")))
	}
	if len(batch) > 0 {
		batches = append(batches, batch)
	}
	return batches
}

func (q *request) analyzeThreadTopics(thread M) M {
	events := q.rows(`SELECT id,occurred_at,author,subject,body FROM communication_events e
		WHERE source_id=$1 AND thread_external_id=$2 AND event_type IN ('email','message')
		AND analysis_state='COMPLETED' AND NOT is_mailing
		AND upper(coalesce(raw_headers::jsonb->>'Calendar-Method',''))<>'REPLY'
		ORDER BY `+mailQueuePositionSQL("e")+`,occurred_at,id`, thread["source_id"], thread["thread_external_id"])
	if len(events) == 0 {
		return M{"overview": "", "topics": []any{}, "changes": []any{}}
	}
	parts, bodies := threadMessageParts(events)
	known := map[string]bool{}
	topics, changes := []any{}, []any{}
	overview := ""
	seen := map[string]bool{}
	for batchIndex, batch := range threadMessageBatches(parts) {
		q.requireCurrentThreadTopics(thread)
		current := map[string]bool{}
		for _, part := range batch {
			current[str(part, "event_id")] = true
			known[str(part, "event_id")] = true
		}
		input := M{"subject": thread["title"], "rules_revision": threadTopicsRevision, "previous_overview": overview, "previous_topics": topics, "messages": batch}
		result := must(q.analysisValue(AnalysisRequest{Scope: &AnalysisScope{ID: thread["id"], Key: fmt.Sprint(batchIndex)}, Purpose: AnalysisPurpose("thread_topics"), Prompt: str(obj(llmDefinitions, "prompts"), "thread_topics"), Schema: "ThreadTopicAnalysis", Input: input}))
		overview = strings.TrimSpace(str(result, "overview"))
		if overview == "" {
			panic(fmt.Errorf("empty thread topic overview"))
		}
		values, ok := result["topics"].([]any)
		if !ok {
			panic(fmt.Errorf("invalid thread topics"))
		}
		topics = []any{}
		for _, value := range values {
			topic, ok := value.(map[string]any)
			if !ok || clean(str(topic, "title")) == "" || clean(str(topic, "current_state")) == "" {
				continue
			}
			for _, field := range []string{"decisions", "open_questions", "next_steps"} {
				refs, _ := topic[field].([]any)
				verified := []any{}
				for _, ref := range refs {
					item, ok := ref.(map[string]any)
					if ok && known[str(item, "event_id")] && clean(str(item, "text")) != "" {
						verified = append(verified, item)
					}
				}
				topic[field] = verified
			}
			topics = append(topics, topic)
		}
		updates, ok := result["changes"].([]any)
		if !ok {
			panic(fmt.Errorf("invalid thread topic changes"))
		}
		for _, value := range updates {
			change, ok := value.(map[string]any)
			if !ok || !current[str(change, "event_id")] || clean(str(change, "topic")) == "" || clean(str(change, "text")) == "" ||
				clean(str(change, "evidence")) == "" || !strings.Contains(clean(bodies[str(change, "event_id")]), clean(str(change, "evidence"))) {
				continue
			}
			key := str(change, "event_id") + "\x00" + str(change, "topic") + "\x00" + str(change, "kind") + "\x00" + str(change, "text")
			if !seen[key] {
				change["occurred_at"] = eventTime(events, str(change, "event_id"))
				changes = append(changes, change)
				seen[key] = true
			}
		}
	}
	q.requireCurrentThreadTopics(thread)
	return M{"overview": bounded(overview, 8000), "topics": topics, "changes": changes}
}

func eventTime(events []M, id string) any {
	for _, event := range events {
		if str(event, "id") == id {
			return event["occurred_at"]
		}
	}
	return nil
}
