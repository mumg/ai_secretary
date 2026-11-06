package server

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

const chatSummaryRevision = "chat-summary-v1:"

// A chat snapshot depends only on the set of message IDs, never on the release,
// model, title, per-message analysis or a rolling series of tiny batches.
// Its initial history is closed at source creation. Live arrivals are analyzed
// together afterwards, always against the entire conversation.
const threadSummaryEventSQL = `e.source_id=t.source_id AND e.thread_external_id=t.thread_external_id
 AND e.event_type IN ('email','message') AND ` + visibleEvent + `
 AND (e.event_type='message' OR e.analysis_state='COMPLETED')
 AND (e.event_type<>'message' OR coalesce(t.topic_summary_version,'') LIKE 'chat-summary-v1:%'
  OR e.occurred_at<=(SELECT created_at FROM communication_sources WHERE id=t.source_id)
  OR NOT EXISTS(SELECT 1 FROM communication_events history JOIN communication_sources source ON source.id=history.source_id
   WHERE history.source_id=t.source_id AND history.thread_external_id=t.thread_external_id AND history.event_type='message'
   AND history.occurred_at<=source.created_at AND history.analysis_state NOT IN ('SKIPPED','IGNORED') AND NOT history.is_mailing AND upper(coalesce(history.raw_headers::jsonb->>'Calendar-Method',''))<>'REPLY'))`

const threadSummaryStatisticsSQL = `SELECT count(*) AS message_count,coalesce(bool_or(e.event_type='message'),false) AS is_chat,
 coalesce(bool_or(e.event_type='message' AND e.analysis_state<>'COMPLETED'),false) AS pending_messages,
 CASE WHEN bool_or(e.event_type='message') THEN 'chat-summary-v1:'||md5(string_agg(e.id::text,',' ORDER BY e.id))
 ELSE 'thread-topics-v1' END AS expected_version
 FROM communication_events e WHERE ` + threadSummaryEventSQL

func chatSummarySnapshot(events []M) string {
	ids := make([]string, 0, len(events))
	for _, event := range events {
		ids = append(ids, str(event, "id"))
	}
	sort.Strings(ids)
	sum := md5.Sum([]byte(strings.Join(ids, ",")))
	return chatSummaryRevision + hex.EncodeToString(sum[:])
}

func (q *request) summarizeChatThread(thread M) {
	acquired := false
	check(q.db.QueryRow(q.Context, "SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))", "chat-summary:"+str(thread, "id")).Scan(&acquired))
	if !acquired {
		return
	}

	events := q.rows(`SELECT e.* FROM communication_events e JOIN conversation_threads t ON t.id=$1
 WHERE `+threadSummaryEventSQL+` ORDER BY e.occurred_at,e.id`, thread["id"])
	if len(events) == 0 {
		return
	}
	first := events[0]
	accepted := make([]M, 0, len(events))
	for _, event := range events {
		if filter := q.filtered(event); filter != nil {
			q.update("communication_events", event["id"], M{"analysis_state": filter["state"], "analysis_error": nil, "next_analysis_at": nil, "analyzed_at": q.now(), "analysis_result": M{"skipped": true, "filter": pick(filter, "kind", "value")}})
		} else {
			accepted = append(accepted, event)
		}
	}
	events = accepted
	if len(events) == 0 {
		q.rebuildThread(first, M{})
		return
	}
	snapshot := chatSummarySnapshot(events)
	settings := q.settings()
	names, addresses := q.identity()
	records, contextRecords := []M{}, []M{}
	batch := map[string]M{}
	firstPass := !strings.HasPrefix(str(thread, "topic_summary_version"), chatSummaryRevision)
	for _, event := range events {
		resolved := q.enrichDirectoryEvent(event)
		sender := conversationSender(str(event, "author"), workflowRecords(resolved["participants"]))
		direction := event["direction"]
		for _, key := range []string{"address", "email", "login"} {
			address := directoryEmail(str(sender, key))
			if address == "" {
				continue
			}
			for _, own := range addresses {
				if strings.EqualFold(address, own) {
					sender["is_user"] = true
					direction = "OUTGOING"
				}
			}
		}
		processing := copyMap(event)
		processing["direction"] = direction
		record := M{"message_id": event["external_id"], "occurred_at": event["occurred_at"], "author": event["author"], "sender": sender, "direction": direction, "participants": resolved["participants"], "body": event["body"]}
		if firstPass || event["analysis_state"] != "COMPLETED" || str(obj(event, "analysis_result"), "conversation_summary_id") != str(thread, "id") {
			records = append(records, record)
			batch[str(event, "external_id")] = processing
		} else {
			contextRecords = append(contextRecords, record)
		}
	}
	source := M{"created_at": thread["created_at"]}
	if rows := q.rows("SELECT created_at FROM communication_sources WHERE id=$1", thread["source_id"]); len(rows) > 0 {
		source = rows[0]
	}
	backfill := !strings.HasPrefix(str(thread, "topic_summary_version"), chatSummaryRevision)
	if latest, added := timestamp(events[len(events)-1]["occurred_at"]), timestamp(source["created_at"]); latest == nil || added == nil || latest.After(*added) {
		backfill = false
	}
	input := M{"title": thread["title"], "messages": records, "context_messages": contextRecords, "conversation_id": thread["thread_external_id"], "source_id": thread["source_id"], "source_added_at": source["created_at"], "initial_history": backfill, "user_identity": M{"names": names, "addresses": addresses}, "relationships": settings["relationships"], "current_datetime": q.now(), "timezone": str(obj(settings, "server"), "timezone"), "work_role": settings["work_role"], "workday": analysisWorkday(obj(settings, "calendar"), q.now())}
	input["active_tasks"] = q.rows(`SELECT task.id,task.title,task.status,task.evidence FROM tasks task JOIN communication_events e ON e.id=task.source_event_id WHERE e.source_id=$1 AND e.thread_external_id=$2 AND task.status NOT IN ('CANCELLED','COMPLETED') AND `+visibleEvent, thread["source_id"], thread["thread_external_id"])
	input["existing_delegations"] = q.rows(`SELECT d.id,d.title,d.status,d.assignee_name,d.assignee_email FROM delegations d JOIN communication_events e ON e.id=d.source_event_id WHERE e.source_id=$1 AND e.thread_external_id=$2 AND d.status NOT IN ('COMPLETED','CANCELLED')`, thread["source_id"], thread["thread_external_id"])
	response := must(q.analyze(AnalysisRequest{Purpose: "conversation_summary", Schema: "ChatThreadSummary", Prompt: str(obj(llmDefinitions, "prompts"), "conversation_summary"), Input: compactLLMInput(compactConversationParticipants(input)), Scope: &AnalysisScope{ID: thread["id"], Key: snapshot}}))
	summary := formatChatSummary(str(response.Value, "summary"))
	if summary == "" {
		panic(fmt.Errorf("empty chat summary"))
	}
	// A malformed verdict must be regenerated on the next bounded retry, not
	// replayed forever from the successful JSON-response checkpoint.
	reviewScope := fmt.Sprintf("%s:attempt-%d", snapshot, int(num(thread, "topic_summary_attempts")))
	reviews := q.reviewConversationTasks(workflowRecords(response.Value["tasks"]), batch, events, input, thread["id"], reviewScope)
	// Identity and content guards make results safe when import or editing
	// continues during the request. New arrivals remain queued for the next pass.
	current := q.one("SELECT * FROM conversation_threads WHERE id=$1 FOR UPDATE", thread["id"])
	if current["topic_summary_status"] != "PROCESSING" || current["topic_summary_target_version"] != thread["topic_summary_target_version"] {
		fail(409, "Conversation analysis superseded")
	}
	for _, event := range events {
		now := q.one("SELECT content_hash FROM communication_events WHERE id=$1 FOR NO KEY UPDATE", event["id"])
		if now["content_hash"] != event["content_hash"] {
			fail(409, "Conversation message changed during analysis")
		}
	}
	for i := range reviews {
		review := &reviews[i]
		if !review.allowed {
			continue
		}
		candidate := copyMap(obj(review.item, "task"))
		candidate["evidence"], candidate["assignment_evidence"] = review.proof.Quote, review.proof.Quote
		candidate["assignee"] = review.record["assignee"]
		context := q.messageAnalysisContext(review.proof.Event)
		if !boolean(context.Assignment, "eligible") {
			continue
		}
		task := q.taskCandidate(review.proof.Event, candidate, context.Assignment, context.Addresses, context.Names, response.Model.settings(obj(settings, "llm")), context.Previous...)
		if task != nil {
			q.linkConversationSources("task", task["id"], review.sources)
			review.record["outcome"], review.record["task_id"] = "applied", task["id"]
		}
	}
	for _, item := range workflowRecords(response.Value["delegations"]) {
		sources, valid := conversationSources(item, batch, events)
		if !valid {
			continue
		}
		known := q.rows(`SELECT d.* FROM delegations d JOIN communication_events e ON e.id=d.source_event_id WHERE e.source_id=$1 AND e.thread_external_id=$2`, thread["source_id"], thread["thread_external_id"])
		for _, source := range sources {
			candidate := copyMap(obj(item, "delegation"))
			candidate["evidence"] = source.Quote
			if boolean(candidate, "is_new") && (source.Event["direction"] != "OUTGOING" || !explicitDelegationEvidence.MatchString(source.Quote)) {
				continue
			}
			applied := false
			q.applyDelegationAnalysis(source.Event, M{"items": []any{map[string]any(candidate)}}, known, str(source.Event, "body"), func(delegation M) { q.linkConversationSources("delegation", delegation["id"], sources); applied = true })
			if applied {
				break
			}
		}
	}

	for _, completion := range workflowRecords(response.Value["completion_candidates"]) {
		event := batch[str(completion, "message_id")]
		quote := clean(str(completion, "evidence"))
		if event == nil || event["direction"] != "OUTGOING" || num(completion, "confidence") < response.Model.PossibleCompletionConfidence || quote == "" || !strings.Contains(clean(str(event, "body")), quote) {
			continue
		}
		known := q.rows(`SELECT task.id FROM tasks task JOIN communication_events e ON e.id=task.source_event_id
         WHERE task.id::text=$1 AND e.source_id=$2 AND e.thread_external_id=$3 AND task.status NOT IN ('COMPLETED','CANCELLED') AND `+visibleEvent, str(completion, "task_id"), thread["source_id"], thread["thread_external_id"])
		if len(known) > 0 {
			q.updateTask(known[0]["id"], M{"status": "POSSIBLY_COMPLETED", "evidence": completion["evidence"]})
		}
	}

	for _, event := range events {
		if event["analysis_state"] == "COMPLETED" && str(obj(event, "analysis_result"), "conversation_summary_id") == str(thread, "id") {
			continue
		}
		trace := []M{}
		for _, review := range reviews {
			for _, source := range review.sources {
				if source.Event["id"] == event["id"] {
					trace = append(trace, review.record)
					break
				}
			}
		}
		q.update("communication_events", event["id"], M{"analysis_state": "COMPLETED", "analysis_error": nil, "next_analysis_at": nil, "analysis_model": response.Model.Name, "analyzed_at": q.now(), "semantic_version": currentSemanticVersion, "analysis_result": M{"conversation_summary_id": thread["id"], "conversation_snapshot": snapshot, "task_assignment_reviews": trace}})
	}
	q.rebuildThread(events[len(events)-1], M{})
	q.update("conversation_threads", thread["id"], M{"summary": summary, "summary_model": response.Model.Name, "summarized_at": q.now(), "topics": []any{}, "topic_changes": []any{}, "topic_summary_status": "READY", "topic_summary_version": snapshot, "topic_summary_target_version": snapshot, "topic_summary_event_count": len(events), "topic_summary_target_count": len(events), "topic_summary_error": nil, "topic_summary_retry_at": nil, "topic_summary_attempts": 0})
	q.rebuildPlan()
}
