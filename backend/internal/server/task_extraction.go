package server

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// Focused extraction is a separate, retryable stage. The message summary and
// other analysis stay committed even when the model gateway times out here.
func (s *Server) processTaskExtraction(ctx context.Context) bool {
	var eventID any
	worked, err := s.job(ctx, func(q *request) bool {
		rows := q.rows(`SELECT * FROM communication_events
			WHERE analysis_state='COMPLETED'
			AND analysis_result::jsonb->'task_extraction'->>'status'='PENDING'
			AND COALESCE((analysis_result::jsonb->'task_extraction'->>'next_at')::timestamptz,now())<=now()
			ORDER BY COALESCE((analysis_result::jsonb->'task_extraction'->>'attempts')::integer,0),occurred_at,id
			FOR NO KEY UPDATE SKIP LOCKED LIMIT 1`)
		if len(rows) == 0 {
			return false
		}
		event := rows[0]
		eventID = event["id"]
		q.completeTaskExtraction(event)
		return true
	})
	if err == nil || eventID == nil {
		return worked
	}
	message := "Проверка задач будет повторена"
	var failure *llmFailure
	if errors.As(err, &failure) {
		message = failure.Error()
	}
	retryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, updateErr := s.job(retryCtx, func(q *request) bool {
		event := q.get("communication_events", eventID)
		analysis := obj(event, "analysis_result")
		state := obj(analysis, "task_extraction")
		if str(state, "status") != "PENDING" {
			return false
		}
		attempts := int(num(state, "attempts")) + 1
		delay := time.Duration(min(3600, 60*(1<<min(attempts-1, 6)))) * time.Second
		analysis["task_extraction"] = M{"status": "PENDING", "attempts": attempts, "next_at": time.Now().Add(delay), "error": message}
		q.update("communication_events", eventID, M{"analysis_result": analysis})
		return true
	})
	if updateErr != nil {
		slog.Error("cannot schedule focused task extraction retry", "event_id", eventID)
	} else {
		slog.Warn("focused task extraction retry scheduled", "event_id", eventID, "reason", message)
	}
	return true
}

func (q *request) completeTaskExtraction(event M) {
	q.llmRetryKind, q.llmRetryID = "task_extraction", event["id"]
	previousRows := q.rows("SELECT body,semantic_summary FROM communication_events WHERE source_id=$1 AND thread_external_id=$2 AND (occurred_at,id)<($4,$3) AND analysis_state NOT IN ('IGNORED','SKIPPED') ORDER BY occurred_at DESC,id DESC LIMIT 1", event["source_id"], event["thread_external_id"], event["id"], event["occurred_at"])
	previous := M{}
	if len(previousRows) != 0 {
		previous = previousRows[0]
	}
	delta := emailDelta(str(event, "body"), str(previous, "body"))
	event["analysis_delta"] = delta
	contextRows := q.rows("SELECT id,occurred_at,author,direction,subject,body,participants FROM communication_events WHERE source_id=$1 AND thread_external_id=$2 AND (occurred_at,id)<($4,$3) AND analysis_state NOT IN ('IGNORED','SKIPPED') ORDER BY occurred_at DESC,id DESC LIMIT 8", event["source_id"], event["thread_external_id"], event["id"], event["occurred_at"])
	for _, row := range contextRows {
		row["body"] = bounded(str(row, "body"), 4000)
	}
	assignment := q.assignment(event, contextRows...)
	names, addresses := q.identity()
	settings := q.settings()
	llm := obj(settings, "llm")
	analysis := obj(event, "analysis_result")
	priorContext := []M{}
	for _, row := range contextRows[:min(len(contextRows), 3)] {
		priorContext = append(priorContext, pick(row, "occurred_at", "author", "direction", "subject", "participants"))
	}
	attachments := []string{}
	for _, value := range q.attachmentTexts(event) {
		attachments = append(attachments, value)
	}
	payload := M{
		"current_datetime": q.now(), "timezone": obj(settings, "server")["timezone"],
		"user_identity": M{"names": names, "addresses": addresses}, "assignment_signals": assignment,
		"workday": obj(settings, "calendar"), "relationships": settings["relationships"], "work_role": settings["work_role"],
		"source_type": event["source_type"], "event_type": event["event_type"], "direction": event["direction"],
		"subject": event["subject"], "author": event["author"], "participants": event["participants"],
		"body": delta, "attachments_text": attachments,
		"previous_thread_summary":   bounded(str(previous, "semantic_summary"), 2000),
		"previous_events_in_thread": priorContext,
		"current_analysis_summary":  bounded(str(analysis, "summary"), 1200),
	}
	prompt := q.mailMemoryPrompt(event, payload, "task_extraction", str(obj(llmDefinitions, "prompts"), "extract_tasks"))
	focused := must(q.structuredAnalysis(event["id"], "task_extraction", "0", prompt, "TaskExtractionResult", payload))
	if candidates, ok := focused["tasks"].([]any); ok {
		for _, value := range candidates {
			candidate, ok := value.(map[string]any)
			if !ok {
				continue
			}
			q.taskCandidate(event, candidate, assignment, addresses, names, llm, contextRows...)
		}
	}
	analysis["task_extraction"] = M{"status": "COMPLETED", "attempts": num(obj(analysis, "task_extraction"), "attempts"), "completed_at": q.now()}
	q.update("communication_events", event["id"], M{"analysis_result": analysis})
	q.rebuildPlan()
}
