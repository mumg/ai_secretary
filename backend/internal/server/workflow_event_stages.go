package server

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Each stage can be committed independently by the workflow executor. The old
// entry point above uses these same stages, keeping all domain rules in one place.
func (q *request) workflowEventStage(stage string, env M) bool {
	c := obj(env, "context")
	event := obj(c, "event")
	if len(event) == 0 {
		event = obj(env, "original")
		c["event"] = event
	}
	q.historicalNotifications = boolean(event, "notification_history") || event["analyzed_at"] != nil
	originEvent := event
	if q.workflowRun != nil {
		initial := obj(q.workflowRun, "input")
		expected := obj(obj(initial, "context"), "event")
		if len(expected) == 0 {
			expected = obj(initial, "original")
		}
		if expected["id"] != event["id"] || expected["source_id"] != event["source_id"] {
			fail(422, "The event identity cannot be changed through context")
		}
		sql := "SELECT id,content_hash,raw_headers,direction,analysis_state,analysis_result FROM communication_events WHERE id=$1"
		if stage != "analyze" && stage != "meeting_summary" {
			sql += " FOR NO KEY UPDATE"
		}
		current := q.one(sql, event["id"])
		if current["content_hash"] != expected["content_hash"] {
			fail(409, "The source event changed; start a new execution with the current revision")
		}
		originEvent = copyMap(event)
		for _, key := range []string{"raw_headers", "direction", "analysis_state", "analysis_result"} {
			originEvent[key] = current[key]
		}
	}
	if filter := q.secretaryMailFilter(originEvent); filter != nil {
		event = q.update("communication_events", event["id"], M{"analysis_state": "SKIPPED", "analysis_error": nil, "next_analysis_at": nil, "analysis_result": filteredEventAnalysis(originEvent, filter), "analyzed_at": q.now()})
		c["event"] = event
		env["context"] = c
		q.rebuildThread(event, M{})
		return true
	}
	now := q.now()
	analysis := obj(c, "analysis")
	llm := obj(c, "model")
	assignment := obj(c, "assignment")
	names, addresses := stringsArray(c["names"]), stringsArray(c["addresses"])
	contextRows, tasks := workflowRecords(c["previous"]), workflowRecords(c["existing_tasks"])
	isMailing := boolean(c, "is_mailing")
	switch stage {
	case "prepare":
		q.historicalNotifications = boolean(event, "notification_history") || event["analyzed_at"] != nil
		now := q.now()
		if str(event, "thread_external_id") == "" {
			event = q.update("communication_events", event["id"], M{"thread_external_id": event["external_id"]})
		}
		if event["event_type"] == "meeting_invitation" {
			q.upsertMeeting(event)
			q.update("communication_events", event["id"], M{"analysis_state": "COMPLETED", "analysis_error": nil, "next_analysis_at": nil, "analysis_result": M{"calendar_event": true}, "analyzed_at": now, "semantic_version": currentSemanticVersion, "semantic_summary": event["subject"]})
			q.rebuildPlan()
			return true
		}
		if filter := q.filtered(event); filter != nil {
			q.update("communication_events", event["id"], M{"analysis_state": filter["state"], "analysis_error": nil, "next_analysis_at": nil, "analysis_result": filteredEventAnalysis(event, filter), "analyzed_at": now, "semantic_summary": bounded(str(event, "subject"), 8000), "semantic_categories": []string{"Исключено из автоматического анализа"}, "semantic_version": currentSemanticVersion})
			q.rebuildThread(event, M{})
			return true
		}
		event = q.reconcileThread(event)
		waitingForResource, externalRows := q.prepareExternalContext(event)
		if waitingForResource && q.workflowRun["mode"] == "simulation" {
			// Source workers run only against live data. A simulation uses its
			// cached snapshot and records missing reads instead of waiting on
			// jobs that deliberately cannot be dispatched from this sandbox.
			gaps := []M{}
			for _, row := range externalRows {
				if str(row, "state") != "READY" {
					row["state"], row["detail"] = "SIMULATION_UNAVAILABLE", "Связанные данные отсутствуют в снимке симуляции"
					gaps = append(gaps, pick(row, "reference", "state", "detail"))
				}
			}
			c["simulation_gaps"] = gaps
			waitingForResource = false
		}
		if waitingForResource {
			c["waiting_resources"] = true
			env["context"] = c
			return true
		}

		if q.workflowRun == nil || q.workflowRun["mode"] != "simulation" {
			q.observeDirectoryEvent(event)
		}
		if event["event_type"] == "meeting_transcript" {
			event["person_checks"] = q.transcriptPersonChecks(event)
		}
		event = q.enrichDirectoryEvent(event)
		event = q.correctedTranscript(event)
		c["event"] = event
		c["external_rows"] = externalRows
		env["title"], env["participants"] = str(event, "subject"), workflowParticipants(event["participants"])
	case "analyze":
		externalRows := workflowRecords(c["external_rows"])
		context := q.messageAnalysisContext(event)
		contextRows, tasks := context.Previous, context.Tasks
		settings := q.settings()
		llm := obj(settings, "llm")
		readyResources, resourceGaps := externalContextPayload(externalRows, 8000)
		q.analyzeLongExternalResources(event["id"], externalRows, readyResources)
		payload := context.Payload
		payload["external_resources"] = readyResources
		payload["external_resource_gaps"] = resourceGaps
		prompt := q.mailMemoryPrompt(event, payload, "message_analysis", str(obj(llmDefinitions, "prompts"), "analyze")) + "\n\n" + directoryPromptPolicy
		response := must(q.analyze(AnalysisRequest{Scope: &AnalysisScope{ID: event["id"], Key: "0"}, Purpose: "message_analysis", Prompt: prompt, Schema: "AnalysisResult", Input: compactLLMInput(payload)}))
		analysis := response.Value
		llm = response.Model.settings(llm)
		analysis["external_context"] = M{"resources": readyResources, "gaps": resourceGaps}
		if str(analysis, "summary") == "" || str(analysis, "thread_summary") == "" {
			panic(fmt.Errorf("invalid semantic analysis"))
		}

		c["analysis"], c["model"], c["analysis_input"] = analysis, llm, payload
		c["assignment"], c["names"], c["addresses"] = context.Assignment, context.Names, context.Addresses
		c["previous"], c["existing_tasks"] = contextRows, tasks
	case "tasks":
		mailing := obj(analysis, "mailing")
		isMailing := event["event_type"] == "email" && boolean(mailing, "detected") && num(mailing, "confidence") >= 0.8
		candidates, _ := analysis["tasks"].([]any)
		completions := workflowRecords(analysis["completion_candidates"])
		ownOutgoing := event["direction"] == "OUTGOING" && boolean(assignment, "user_is_author")
		checkNew := len(candidates) == 0 && q.initialAssignmentAllowed(event) && (ownOutgoing || needsFocusedTaskCheck(str(event, "subject"), str(event, "analysis_delta")))
		checkCompleted := ownOutgoing && len(tasks) > 0 && len(completions) == 0
		if !isMailing && event["event_type"] == "email" && boolean(assignment, "eligible") && (checkNew || checkCompleted) {
			analysis["task_extraction"] = M{"status": "PENDING", "attempts": 0, "next_at": now}
		}
		if !isMailing && event["event_type"] != "external_task" && boolean(assignment, "eligible") {
			for _, value := range candidates {
				candidate, ok := value.(map[string]any)
				if !ok {
					panic(fmt.Errorf("invalid task candidate"))
				}
				q.taskCandidate(event, candidate, assignment, addresses, names, llm, contextRows...)
			}
		}
		if !isMailing {
			q.applyTaskCompletions(event, analysis, assignment, tasks, llm)
		}

		c["is_mailing"] = isMailing
	case "meeting_summary":
		if event["event_type"] == "meeting_transcript" {
			meetingSummary := q.summarizeMeeting(event, int(num(llm, "context_length")))
			analysis["summary"] = meetingSummary["summary"]
			analysis["thread_summary"] = meetingSummary["summary"]
			analysis["decisions"] = meetingSummary["decisions"]
			analysis["agreements"] = meetingSummary["agreements"]
			analysis["meeting_summary_version"] = currentMeetingSummaryVersion
		}

	case "save":
		mailing := obj(analysis, "mailing")
		if event["event_type"] == "external_task" {
			previous := obj(originEvent, "analysis_result")
			for _, key := range []string{"plugin_state", "manual_analysis_requested_at", "manual_analysis_result"} {
				if value, present := previous[key]; present {
					analysis[key] = value
				}
			}
			analysis["external_task"] = true
		}
		update := M{"analysis_state": "COMPLETED", "analysis_error": nil, "next_analysis_at": nil, "analysis_model": llm["model"], "analysis_result": analysis, "analyzed_at": now, "semantic_version": currentSemanticVersion, "semantic_summary": bounded(str(analysis, "thread_summary"), 8000)}
		analysis["assignment_signals"] = assignment
		analysis["task_extraction_version"] = currentTaskExtractionVersion
		analysis["delegation_extraction_version"] = currentDelegationExtractionVersion
		index := []string{str(update, "semantic_summary")}
		for key, limit := range map[string]int{"categories": 12, "keywords": 30, "people": 30, "organizations": 20, "decisions": 20, "agreements": 20} {
			values := stringsArray(analysis[key])
			if len(values) > limit {
				values = values[:limit]
			}
			update["semantic_"+key] = values
			index = append(index, values...)
		}
		update["semantic_index"] = strings.ToLower(strings.Join(index, "\n"))
		if event["event_type"] == "email" {
			update["is_mailing"] = isMailing
			update["mailing_confidence"] = mailing["confidence"]
			update["mailing_kind"] = mailing["kind"]
			update["mailing_version"] = currentMailingVersion
			update["mailing_analyzed_at"] = now
			q.copyAnalyzedImportance(update, analysis)
		}
		if q.workflowRun != nil {
			update["analysis_state"] = "PROCESSING"
		}
		event = q.update("communication_events", event["id"], update)
		if event["event_type"] == "meeting_transcript" {
			importance := M{}
			q.copyAnalyzedImportance(importance, analysis)
			q.exec("UPDATE meeting_results SET summary=$2,decisions=$3,agreements=$4,analyzed_at=now(),updated_at=now() WHERE source_event_id=$1 AND edited_at IS NULL", event["id"], analysis["summary"], must(json.Marshal(update["semantic_decisions"])), must(json.Marshal(update["semantic_agreements"])))
			if important, ok := importance["ai_important"]; ok {
				q.exec("UPDATE meeting_results SET ai_important=$2,updated_at=now() WHERE source_event_id=$1 AND ai_important IS DISTINCT FROM $2", event["id"], important)
			}
			for _, result := range q.rows("SELECT * FROM meeting_results WHERE source_event_id=$1", event["id"]) {
				q.linkTranscript(result, event, q.calendarCandidates())
			}
			q.consolidateResults()
			for _, result := range q.rows("SELECT * FROM meeting_results WHERE source_event_id=$1", event["id"]) {
				q.queueMeetingMail(result, true)
			}
		} else {
			if event["event_type"] != "external_task" && !isMailing {
				q.recordEmailResult(event, analysis)
			}
			if event["event_type"] == "external_task" {
				importance := M{}
				q.copyAnalyzedImportance(importance, analysis)
				if important, ok := importance["ai_important"]; ok {
					q.exec("UPDATE tasks SET ai_important=$2,updated_at=now() WHERE source_event_id=$1 AND merged_into_id IS NULL AND ai_important IS DISTINCT FROM $2", event["id"], important)
				}
			}
			q.rebuildThread(event, analysis)
		}

		c["event"] = q.correctedTranscript(event)
	case "delegations":
		if !isMailing && event["event_type"] != "external_task" {
			payload := workflowClone(obj(c, "analysis_input"))
			payload["active_tasks_in_thread"] = workflowRecords(payload["active_tasks_in_thread"])
			q.analyzeDelegations(event, payload)
		}
		q.update("communication_events", event["id"], M{"analyzed_at": q.now()})
	case "plan":
		if q.workflowRun != nil {
			q.update("communication_events", event["id"], M{"analysis_state": "COMPLETED", "analysis_error": nil, "analyzed_at": q.now()})
		}
		q.rebuildPlan()
	}
	env["context"] = c
	return false
}
