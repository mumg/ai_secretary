package server

import "strings"

// Object context is loaded server-side. Client content cannot impersonate an object.
func (q *request) chatObject(kind, id string) M {
	return q.chatObjectPage(kind, id, 0, 30)
}

func (q *request) chatScopedObjectPage(kind, id string, original M, offset, limit int) M {
	object := q.chatObjectPage(kind, id, offset, limit)
	if contextKindValid(kind) {
		page := q.relatedContextPage(kind, str(object, "id"), q.contextScope(original))
		data := obj(object, "data")
		data["related_context"] = page["items"]
		data["related_context_has_more"] = page["has_more"]
		data["related_context_reader"] = "core.links.list"
		data["related_context_read"] = M{"tool_id": "core.links.list", "arguments": M{"kind": kind, "id": object["id"], "offset": 0}}
	}
	return object
}

func (q *request) chatObjectPage(kind, id string, offset, limit int) M {
	if kind == "" {
		return M{}
	}
	if !validUUID(id) {
		fail(422, "Invalid object ID")
	}
	tables := map[string]string{"result": "meeting_results", "task": "tasks", "delegation": "delegations", "review": "wf_reviews", "thread": "conversation_threads"}
	table := tables[kind]
	if table == "" {
		fail(422, "Unsupported chat object")
	}
	var row M
	requestedID := id
	var mergedFrom M
	if kind == "review" {
		rows := q.wfRows(`SELECT * FROM wf_reviews WHERE id=$1`, id)
		if len(rows) > 0 {
			row = rows[0]
		} else {
			row = q.one(`SELECT * FROM review_items WHERE id=$1`, id)
		}
	} else {
		row = q.get(table, id)
		if kind == "task" && str(row, "merged_into_id") != "" {
			mergedFrom = pick(row, "id", "title")
			row = q.primaryTask(id)
			id = str(row, "id")
		}
	}
	data := pick(row, "id", "title", "subject", "description", "summary", "content", "decisions", "agreements", "starts_at", "ends_at", "meeting_url", "calendar_meeting_id", "tasks", "participants", "attendees", "organizer", "assignee_name", "assignee_email", "expected_result", "status", "state", "due_at", "source_event_id", "updated_at", "choice", "answer")

	if kind == "thread" {
		data = pick(row, "id", "title", "summary", "participants", "topics", "topic_changes", "topic_summary_status", "summarized_at", "first_event_at", "last_event_at", "updated_at", "source_id", "source_type")
		condition := "e.source_id=$1 AND e.thread_external_id=$2 AND " + visibleEvent
		events := q.rows("SELECT id,external_id,source_id,source_type,subject,author,participants,body,direction,event_type,occurred_at,source_url FROM communication_events e WHERE "+condition+" ORDER BY e.occurred_at DESC,e.id DESC OFFSET $3 LIMIT $4", row["source_id"], row["thread_external_id"], offset, limit)
		for _, event := range events {
			people := []M{}
			for _, person := range roster(event) {
				people = append(people, q.enrichLocalDirectoryPerson(str(event, "source_id"), person))
			}
			event["participants"] = people
			event["sender"] = conversationSender(str(event, "author"), people)
		}
		total := q.one("SELECT count(*) AS n FROM communication_events e WHERE "+condition, row["source_id"], row["thread_external_id"])["n"]
		data["events"], data["event_count"], data["events_offset"], data["events_limit"] = events, total, offset, limit
		data["has_more_events"] = num(M{"n": total}, "n") > float64(offset+len(events))
		data["next_offset"] = nil
		if boolean(data, "has_more_events") {
			data["next_offset"] = offset + len(events)
		}
		data["history_instruction"] = "Сообщения идут от новых к старым. Для продолжения истории вызови core.context.refresh с events_offset=next_offset и events_limit (1–100). Резюме может отставать от сообщений: учитывай topic_summary_status и summarized_at."
	}
	if kind == "review" {
		data["context"] = obj(obj(row, "envelope"), "context")
		if row["payload"] != nil {
			data["context"] = row["payload"]
		}
	}
	if eventID := str(row, "source_event_id"); validUUID(eventID) {
		events := q.rows(`SELECT id,subject,author,participants,body,raw_headers,source_url,updated_at FROM communication_events WHERE id=$1`, eventID)
		if len(events) > 0 {
			events[0]["body"] = bounded(str(events[0], "body"), 32000)
			data["source"] = events[0]
		}
	}
	if meetingID := str(row, "calendar_meeting_id"); validUUID(meetingID) {
		data["meeting"] = pick(q.get("meetings", meetingID), "id", "title", "participants", "attendees", "organizer", "starts_at", "ends_at", "location", "meeting_url")
	}
	object := M{"type": kind, "id": id, "data": data}
	if kind == "task" {
		data["sources"] = q.taskSourceCards(id)
	}
	if requestedID != id {
		object["merged_from"] = mergedFrom
		object["instruction"] = "Исходная задача объединена как дубликат. id и data относятся к актуальной основной задаче; её CANCELLED-дубликат не означает отмену задания. Используй id основной для чтения связей и дальнейших действий; историю чата считай историческими данными."
	}
	return object
}
func (q *request) chatActivity(id any, key, kind, title string, details M) {
	if !validUUID(toString(id)) {
		return
	}
	q.historyEvent(id, "chat.activity", M{"key": key, "kind": kind, "title": title, "details": details})
	if len(workflowJSON(details)) > 32000 {
		size := len(workflowJSON(details))
		details = pick(details, "state", "tool_id", "review_id", "revision")
		details["summary"], details["bytes"] = "Результат сохранён в процессе", size
	}
	q.chatStateExec(`INSERT INTO chat_activity(request_id,event_key,kind,title,details) SELECT $1,$2,$3,$4,$5 WHERE EXISTS(SELECT 1 FROM chat_requests WHERE id=$1) ON CONFLICT(request_id,event_key) DO NOTHING`, id, key, kind, title, workflowJSON(details))
}
func toString(v any) string { s, _ := v.(string); return s }
func (q *request) chatExecution(id string) M {
	row := q.get("chat_requests", id)
	const owned = `WITH RECURSIVE owned(id) AS (
		SELECT id FROM wf_runs WHERE object_type='chat' AND object_id=$1
		UNION SELECT r.id FROM wf_runs r JOIN owned o ON r.parent_id=o.id
	) `
	steps := q.wfRows(owned+`SELECT s.id,s.node_id,s.state,s.next_at,r.graph FROM owned
		JOIN wf_runs r ON r.id=owned.id JOIN wf_steps s ON s.run_id=r.id
		WHERE r.state NOT IN ('COMPLETED','FAILED','REJECTED','CANCELLED')
		AND s.state NOT IN ('COMPLETED','FAILED','REJECTED','SKIPPED','CANCELLED')
		ORDER BY s.created_at,s.id`, id)
	active := []M{}
	for _, step := range steps {
		node, _ := workflowDecode(step["graph"]).node(str(step, "node_id"))
		if node.Type == "builtin.chat.answer" || node.Type == "core.finish" || node.Type == "core.trigger" {
			continue
		}
		item := pick(step, "id", "state", "next_at")
		item["title"] = node.Name
		item["tool_id"] = node.Type
		if node.Type == "core.calendar.find_time" {
			op := q.wfOne(`SELECT operation FROM wf_steps WHERE id=$1`, step["id"])
			item["progress"] = obj(op, "operation")["progress"]
		}
		if node.Type == "core.people.wait" {
			if op := q.wfOne(`SELECT operation FROM wf_steps WHERE id=$1`, step["id"]); len(obj(op, "operation")) > 0 {
				item["waiting"] = obj(op, "operation")["waiting"]
			}
		}
		active = append(active, item)
	}
	reviews := q.wfRows(owned+`SELECT w.id,w.title,w.description,w.choice,w.revision,w.state FROM wf_reviews w JOIN owned o ON o.id=w.run_id WHERE w.state='PENDING' ORDER BY w.created_at`, id)
	return M{"control_state": row["control_state"], "status": row["status"], "plan": row["agent_plan"], "activity": q.rows(`SELECT id,kind,title,details,created_at FROM chat_activity WHERE request_id=$1 ORDER BY id`, id), "active": active, "reviews": reviews, "updates": row["user_updates"]}
}
func (q *request) cancelChatRequest(id string) {
	q.get("chat_requests", id)
	check(q.server.stopChat(q.Context, id))
	q.server.revokeSystemDiagnostics("chat:" + id)
	for _, run := range q.wfRows(`SELECT * FROM wf_runs WHERE object_type='chat' AND object_id=$1 AND parent_id IS NULL`, id) {
		q.workflowCancel(run, true)
	}
	q.chatActivity(id, "user-stop", "control", "cancel", M{})
}

func (s *Server) chatExecutionRoutes() {
	s.route("GET /api/v1/chat/requests/{id}/execution", false, func(q *request) any { return q.chatExecution(q.id("id")) })
	s.route("POST /api/v1/chat/requests/{id}/control", true, func(q *request) any {
		id := q.id("id")
		b := q.body()
		action := str(b, "action")
		if action == "cancel" {
			q.cancelChatRequest(id)
			return q.chatExecution(id)
		}
		row := q.one(`SELECT * FROM chat_requests WHERE id=$1 FOR UPDATE`, id)
		q.grantSystemDiagnostics("chat:" + id)
		if row["status"] == "COMPLETED" || row["status"] == "FAILED" {
			fail(409, "Execution has finished")
		}
		switch action {
		case "pause", "resume":
			value := "PAUSED"
			if action == "resume" {
				value = "RUNNING"
			}
			q.exec(`UPDATE chat_requests SET control_state=$2,updated_at=now() WHERE id=$1`, id, value)
		case "update":
			text := strings.TrimSpace(str(b, "text"))
			if text == "" || len(text) > 16000 {
				fail(422, "Invalid clarification")
			}
			q.chatUpdate(id, text)
		default:
			fail(422, "Unknown execution control")
		}
		q.chatActivity(id, newID(), "control", action, pick(b, "text"))
		return q.chatExecution(id)
	})
	s.route("GET /api/v1/admin/ai-instructions", false, func(q *request) any { return q.aiInstructionSettings() })
	s.route("PUT /api/v1/admin/ai-instructions", true, func(q *request) any {
		b := q.body()
		delta := M{}
		if _, supplied := b["text"]; supplied {
			textField(b, "text", 0, aiInstructionsLimit, true)
			delta["ai_instructions"] = b["text"]
		}
		if value, supplied := b["important_enabled"]; supplied {
			enabled, valid := value.(bool)
			if !valid {
				fail(422, "Invalid important_enabled")
			}
			delta["analysis_importance"] = M{"enabled": enabled}
		}
		if len(delta) == 0 {
			fail(422, "No instruction settings supplied")
		}
		q.saveAIInstructionSettings(delta)
		return q.aiInstructionSettings()
	})
}

func (q *request) aiInstructionSettings() M {
	settings := q.settings()
	return M{"text": str(settings, "ai_instructions"), "important_enabled": importanceEnabled(settings)}
}

func (q *request) saveAIInstructions(text string) {
	q.saveAIInstructionSettings(M{"ai_instructions": text})
}

func (q *request) saveAIInstructionSettings(delta M) {
	q.exec(`INSERT INTO system_settings(id,payload) VALUES(1,$1) ON CONFLICT(id) DO UPDATE SET payload=system_settings.payload::jsonb || $1::jsonb,updated_at=now()`, workflowJSON(delta))
}

func (q *request) chatUpdate(id, text string) {
	q.exec(`UPDATE chat_requests SET user_updates=user_updates || $2::jsonb,updated_at=now() WHERE id=$1`, id, workflowJSON([]M{{"text": text, "at": workflowDate()}}))
	q.wfExec(`UPDATE wf_steps SET next_at=now() WHERE state='WAITING_CHILDREN' AND run_id IN (SELECT id FROM wf_runs WHERE object_type='chat' AND object_id=$1)`, id)
	q.exec("SELECT pg_notify('improver_processing_wake','')")
}
