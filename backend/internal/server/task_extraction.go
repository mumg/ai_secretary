package server

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
)

// Focused extraction is a separate, retryable stage. The message summary and
// other analysis stay committed even when the model gateway times out here.
func (s *Server) processTaskExtraction(ctx context.Context) bool {
	var eventID any
	var workflowID string
	worked, err := s.job(ctx, func(q *request) bool {
		if q.processingPaused() {
			return false
		}
		q.prepareQueuedMail()
		rows := q.rows(`SELECT * FROM communication_events e
			WHERE analysis_state='COMPLETED' AND ` + eventSourceReadySQL("e") + ` AND ` + mailQueueReadySQL("e") + `
			AND analysis_result::jsonb->'task_extraction'->>'status'='PENDING'
			AND COALESCE((analysis_result::jsonb->'task_extraction'->>'next_at')::timestamptz,now())<=now()
 AND NOT EXISTS(SELECT 1 FROM communication_events earlier WHERE earlier.source_id=e.source_id
 AND earlier.thread_external_id=e.thread_external_id AND earlier.analysis_state='COMPLETED'
 AND earlier.analysis_result::jsonb->'task_extraction'->>'status'='PENDING'
 AND (` + mailQueuePositionSQL("earlier") + `,earlier.occurred_at,earlier.id)<(` + mailQueuePositionSQL("e") + `,e.occurred_at,e.id))
			ORDER BY ` + processingPrioritySQL("task_extraction", "e.id") + ` ` + mailQueueActivitySQL("e") + ` DESC,COALESCE((analysis_result::jsonb->'task_extraction'->>'attempts')::integer,0),occurred_at,id
			FOR NO KEY UPDATE SKIP LOCKED LIMIT 1`)
		if len(rows) == 0 {
			return false
		}
		event := rows[0]
		eventID = event["id"]
		workflowID = q.workflowStartBackground("task_extraction.requested", "focused_tasks", str(event, "id"), event)
		q.clearProcessingPriority("task_extraction", eventID)
		return true
	})
	if err == nil && workflowID != "" {
		s.drainWorkflow(ctx, workflowID)
	}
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
	context := q.messageAnalysisContext(event)
	contextRows, assignment := context.Previous, context.Assignment
	names, addresses := context.Names, context.Addresses
	settings := q.settings()
	llm := obj(settings, "llm")
	analysis := obj(event, "analysis_result")
	payload := context.Payload
	schema, promptName := "TaskExtractionResult", "extract_tasks"
	if event["direction"] == "OUTGOING" && boolean(assignment, "user_is_author") {
		schema, promptName = "OutgoingTaskActions", "outgoing_task_actions"
	} else {
		payload["current_analysis_summary"] = bounded(str(analysis, "summary"), 1200)
	}
	prompt := q.mailMemoryPrompt(event, payload, "task_extraction", str(obj(llmDefinitions, "prompts"), promptName)) + "\n\n" + directoryPromptPolicy
	response := must(q.analyze(AnalysisRequest{Scope: &AnalysisScope{ID: event["id"], Key: "0"}, Purpose: "task_extraction", Prompt: prompt, Schema: schema, Input: compactLLMInput(payload)}))
	focused := response.Value
	llm = response.Model.settings(llm)
	if candidates, ok := focused["tasks"].([]any); ok {
		for _, value := range candidates {
			candidate, ok := value.(map[string]any)
			if !ok {
				continue
			}
			q.taskCandidate(event, candidate, assignment, addresses, names, llm, contextRows...)
		}
	}
	q.applyTaskCompletions(event, focused, assignment, context.Tasks, llm)
	analysis["task_extraction"] = M{"status": "COMPLETED", "attempts": num(obj(analysis, "task_extraction"), "attempts"), "completed_at": q.now()}
	q.update("communication_events", event["id"], M{"analysis_result": analysis})
	q.rebuildPlan()
}

// Only current, attributable evidence may suggest completion. The model chooses
// the matching action; this boundary validates identity, scope and provenance.
func (q *request) applyTaskCompletions(event, result, assignment M, tasks []M, llm M) {
	if event["direction"] != "OUTGOING" || !boolean(assignment, "user_is_author") {
		return
	}
	_, addresses := q.identity()
	author := setOf(parseAddresses(str(event, "author")))
	if len(author) > 0 && !author.overlaps(setOf(addresses)) {
		return
	}
	body := currentEmailText(event, str(event, "body"))
	normalize := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	body = normalize(body)
	for _, candidate := range workflowRecords(result["completion_candidates"]) {
		evidence := normalize(str(candidate, "evidence"))
		if evidence == "" || !strings.Contains(body, evidence) || num(candidate, "confidence") < num(llm, "possible_completion_confidence") {
			continue
		}
		for _, task := range tasks {
			if str(task, "id") != str(candidate, "task_id") {
				continue
			}
			current := q.get("tasks", task["id"])
			if current["status"] == "COMPLETED" || current["status"] == "CANCELLED" || current["status"] == "POSSIBLY_COMPLETED" {
				continue
			}
			q.updateTask(task["id"], M{"status": "POSSIBLY_COMPLETED", "evidence": candidate["evidence"]})
		}
	}
}
