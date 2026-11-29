package server

import "log/slog"

func (s *Server) externalRoutes() {
	s.route("GET /api/v1/external-task-sources", false, func(q *request) any {
		out := []M{}
		for _, m := range q.rows("SELECT * FROM communication_sources WHERE source_type='external_tasks' AND NOT configuration_deleted ORDER BY label") {
			out = append(out, q.sourceRead(m, true))
		}
		return out
	})
	s.route("PUT /api/v1/external-task-sources/{source}", true, func(q *request) any {
		id := q.r.PathValue("source")
		if !sourceID.MatchString(id) {
			fail(422, "Invalid source_id")
		}
		m := q.body()
		m["label"] = clean(str(m, "label"))
		textField(m, "label", 1, 255, true)
		if _, ok := m["enabled"]; !ok {
			m["enabled"] = true
		}
		if _, ok := m["enabled"].(bool); !ok {
			fail(422, "Invalid enabled")
		}
		rows := q.rows("SELECT * FROM communication_sources WHERE id=$1 FOR UPDATE", id)
		var row M
		if len(rows) > 0 {
			if rows[0]["source_type"] != "external_tasks" {
				fail(409, "Source ID belongs to another source type")
			}
			row = q.update("communication_sources", id, M{"label": m["label"], "enabled": m["enabled"], "last_error": nil})
		} else {
			row = q.insert("communication_sources", M{"id": id, "label": m["label"], "enabled": m["enabled"], "source_type": "external_tasks"})
		}
		ids, ok := m["tag_ids"]
		if !ok {
			ids = []any{}
		}
		q.tags(id, ids)
		return q.sourceRead(row, true)
	})
	s.route("POST /api/v1/external-task-sources/{source}/tasks:batch", true, func(q *request) any {
		id := q.r.PathValue("source")
		if !sourceID.MatchString(id) {
			fail(422, "Invalid source_id")
		}
		source := q.one("SELECT * FROM communication_sources WHERE id=$1 AND source_type='external_tasks' FOR UPDATE", id)
		if !boolean(source, "enabled") || boolean(source, "configuration_deleted") {
			fail(409, "External task source is disabled")
		}
		if len(q.rows("SELECT id FROM plugin_installations WHERE source_id=$1", id)) != 0 {
			fail(409, "External task source is managed by a plugin")
		}
		return q.ingestExternalTasks(source, q.body(), false)
	})
}

func (q *request) ingestExternalTasks(source, body M, createOnly bool) M {
	id := str(source, "id")
	assignedSnapshot := createOnly && str(body, "mode") == "assigned_snapshot"
	assignedDelta := createOnly && str(body, "mode") == "assigned_delta"
	items, ok := body["tasks"].([]any)
	if !ok {
		if _, present := body["tasks"]; present {
			fail(422, "tasks must be an array")
		}
		items = []any{}
	}
	if len(items) > 500 {
		fail(422, "Too many tasks")
	}
	seen := map[string]bool{}
	result := M{"source_id": id, "created": 0, "updated": 0, "unchanged": 0, "closed_missing": 0, "items": []M{}}
	now := q.now()
	markImportant := importanceEnabled(q.settings())
	changed := false
	for _, value := range items {
		raw, ok := value.(map[string]any)
		if !ok {
			fail(422, "Invalid task")
		}
		m := M(raw)
		validateTask(m, true)
		m["external_id"] = clean(str(m, "external_id"))
		textField(m, "external_id", 1, 512, true)
		for k, max := range map[string]int{"description": 20000, "source_url": 4000, "evidence": 2000} {
			if m[k] != nil {
				textField(m, k, 0, max, false)
			}
		}
		for _, k := range []string{"occurred_at", "source_updated_at"} {
			dateField(m, k, false)
		}
		if m["status"] == nil {
			m["status"] = "NEW"
		}
		if m["priority"] == nil {
			m["priority"] = "NORMAL"
		}
		external := str(m, "external_id")
		if seen[external] {
			fail(422, "external_id values must be unique within a batch")
		}
		seen[external] = true
		digest := hash(m)
		events := q.rows("SELECT * FROM communication_events WHERE source_id=$1 AND external_id=$2 AND event_type='external_task'", id, external)
		var event, task M
		if len(events) > 0 {
			event = events[0]
			tasks := q.rows("SELECT * FROM tasks WHERE source_event_id=$1 ORDER BY created_at,id LIMIT 1", event["id"])
			if len(tasks) > 0 {
				task = tasks[0]
			}
		}
		if createOnly && task != nil && !(m["object_type"] == "merge_request" && len(obj(m, "workflow_input")) > 0) {
			assignment := obj(obj(event, "raw_headers"), "External-Task")
			if assignedDelta && str(m, "status") == "COMPLETED" {
				if str(task, "status") != "COMPLETED" || assignment["assignment_active"] != false {
					task = q.updateTask(task["id"], M{"status": "COMPLETED", "completed_at": m["source_updated_at"]})
					q.update("communication_events", event["id"], M{"raw_headers": M{"External-Task": M{"source_updated_at": m["source_updated_at"], "assignment_active": false, "object_type": assignment["object_type"]}}})
					slog.Info("assigned task completed after Jira status change", "source_id", id, "external_id", external, "task_id", task["id"])
					changed = true
					result["updated"] = result["updated"].(int) + 1
					result["items"] = append(result["items"].([]M), M{"external_id": external, "task_id": task["id"], "action": "updated", "status": "COMPLETED", "active": false})
					continue
				}
			} else if (assignedSnapshot || assignedDelta) && (str(task, "status") == "CANCELLED" ||
				str(task, "status") == "COMPLETED" && assignment["assignment_active"] == false) {
				task = q.updateTask(task["id"], M{"status": "NEW", "completed_at": nil,
					"title": m["title"], "description": m["description"], "priority": m["priority"],
					"due_at": m["due_at"]})
				q.update("communication_events", event["id"], M{"raw_headers": M{"External-Task": M{"source_updated_at": m["source_updated_at"], "assignment_active": true, "object_type": assignment["object_type"]}}})
				slog.Info("assigned task reactivated after Jira status change", "source_id", id, "external_id", external, "task_id", task["id"])
				changed = true
				result["updated"] = result["updated"].(int) + 1
				result["items"] = append(result["items"].([]M), M{"external_id": external, "task_id": task["id"],
					"action": "updated", "status": "NEW", "active": true})
				continue
			} else if assignedDelta && str(task, "status") != "COMPLETED" {
				if markImportant && (task["title"] != m["title"] || task["description"] != m["description"]) && assignment["object_type"] != "merge_request" {
					description := str(m, "description")
					if description == "" {
						description = str(m, "title")
					}
					q.update("communication_events", event["id"], M{"subject": m["title"], "body": description,
						"content_hash": digest, "analysis_state": "PENDING", "analysis_error": nil, "analysis_attempts": 0, "next_analysis_at": nil})
				}
				task = q.updateTask(task["id"], M{"title": m["title"], "description": m["description"],
					"due_at": m["due_at"]})
				changed = true
				result["updated"] = result["updated"].(int) + 1
				result["items"] = append(result["items"].([]M), M{"external_id": external, "task_id": task["id"],
					"action": "updated", "status": task["status"], "active": true})
				continue
			}
			result["unchanged"] = result["unchanged"].(int) + 1
			status := str(task, "status")
			result["items"] = append(result["items"].([]M), M{"external_id": external, "task_id": task["id"], "action": "unchanged", "status": status, "active": status != "CANCELLED" && status != "COMPLETED"})
			continue
		}
		if assignedDelta && str(m, "status") == "COMPLETED" {
			result["unchanged"] = result["unchanged"].(int) + 1
			result["items"] = append(result["items"].([]M), M{"external_id": external, "action": "unchanged", "status": "COMPLETED", "active": false})
			continue
		}
		stale := false
		if event != nil {
			previous := timestamp(obj(obj(event, "raw_headers"), "External-Task")["source_updated_at"])
			incoming := timestamp(m["source_updated_at"])
			stale = previous != nil && incoming != nil && incoming.Before(*previous)
		}
		action := "unchanged"
		if event == nil || (!stale && (task == nil || event["content_hash"] != digest)) {
			action = "updated"
			occurred := m["occurred_at"]
			if occurred == nil {
				occurred = now
				if event != nil {
					occurred = event["occurred_at"]
				}
			}
			description := m["description"]
			if description == nil || description == "" {
				description = m["title"]
			}
			ev := M{"subject": m["title"], "body": description, "source_url": m["source_url"], "occurred_at": occurred, "raw_headers": M{"External-Task": M{"source_updated_at": m["source_updated_at"], "assignment_active": assignedSnapshot || assignedDelta, "object_type": m["object_type"]}}, "content_hash": digest, "analysis_state": "SKIPPED", "analysis_result": M{"external_task": true}, "analysis_error": nil, "analysis_attempts": 0, "next_analysis_at": nil, "semantic_summary": description, "semantic_categories": []any{source["label"]}, "semantic_keywords": []any{}, "semantic_people": []any{}, "semantic_organizations": []any{}, "semantic_decisions": []any{}, "semantic_agreements": []any{}}
			if event != nil {
				if previous := obj(obj(event, "analysis_result"), "plugin_state"); len(previous) > 0 {
					obj(ev, "analysis_result")["plugin_state"] = previous
				}
				if requested := str(obj(event, "analysis_result"), "manual_analysis_requested_at"); requested != "" {
					obj(ev, "analysis_result")["manual_analysis_requested_at"] = requested
				}
				if result := str(obj(event, "analysis_result"), "manual_analysis_result"); result != "" {
					obj(ev, "analysis_result")["manual_analysis_result"] = result
				}
			}
			if !assignedSnapshot && !assignedDelta &&
				len(extractResourceReferences(str(m, "title")+"\n"+str(ev, "body")+"\n"+str(m, "source_url"), q.activeResourceRules())) > 0 {
				ev["analysis_state"] = "PENDING"
				ev["analysis_result"] = M{"external_task": true, "context_pending": true}
			}
			if markImportant && !boolean(m, "defer_task") && m["object_type"] != "merge_request" && m["status"] != "COMPLETED" && m["status"] != "CANCELLED" {
				ev["analysis_state"] = "PENDING"
			}
			if event == nil {
				action = "created"
				ev["source_id"] = id
				ev["source_type"] = source["source_type"]
				ev["external_id"] = external
				ev["event_type"] = "external_task"
				ev["direction"] = "INTERNAL"
				ev["thread_external_id"] = external
				ev["author"] = source["label"]
				event = q.createEvent(ev)
			} else {
				event = q.update("communication_events", event["id"], ev)
			}
			if createOnly && m["object_type"] == "merge_request" && len(obj(m, "workflow_input")) > 0 {
				input := obj(m, "workflow_input")
				revision := str(m, "revision")
				if revision == "" || len(revision) > 128 {
					fail(422, "Укажите ревизию MR")
				}
				plugin := q.one(`SELECT * FROM plugin_installations WHERE source_id=$1`, source["id"])
				q.workflowSubmitOptionalMR(plugin, M{"workflow_id": "mr_request_workflow", "external_id": external, "revision": revision, "input": input})
			}
			if createOnly && boolean(m, "defer_task") {
				result[action] = result[action].(int) + 1
				result["items"] = append(result["items"].([]M), M{"external_id": external, "event_id": event["id"], "action": action, "active": true})
				changed = true
				continue
			}
			tv := M{"title": m["title"], "description": m["description"], "status": m["status"], "priority": m["priority"], "priority_source": "SOURCE", "due_at": m["due_at"], "evidence": m["evidence"], "confidence": 1.0, "manually_created": false, "completed_at": nil}
			if m["status"] == "COMPLETED" {
				tv["completed_at"] = now
				if m["source_updated_at"] != nil {
					tv["completed_at"] = m["source_updated_at"]
				}
			}
			if task == nil || !sameTime(task["due_at"], m["due_at"]) {
				tv["due_reminder_sent_at"] = nil
				tv["overdue_notification_date"] = nil
			}
			if task == nil {
				tv["source_event_id"] = event["id"]
				task = q.createTask(tv)
			} else {
				task = q.updateTask(task["id"], tv)
			}
			changed = true
		}
		result[action] = result[action].(int) + 1
		status := str(task, "status")
		result["items"] = append(result["items"].([]M), M{"external_id": external, "task_id": task["id"], "action": action, "status": status, "active": status != "CANCELLED" && status != "COMPLETED"})
	}
	if assignedSnapshot && boolean(body, "close_missing") {
		active, ok := body["active_external_ids"].([]any)
		if !ok || len(active) > 20000 {
			fail(422, "Invalid active_external_ids")
		}
		seen = map[string]bool{}
		for _, raw := range active {
			external, ok := raw.(string)
			if !ok || len(external) == 0 || len(external) > 512 || seen[external] {
				fail(422, "Invalid active_external_ids")
			}
			seen[external] = true
		}
		for _, t := range q.rows("SELECT t.id,e.id AS event_id,e.external_id,e.raw_headers,t.status FROM tasks t JOIN communication_events e ON e.id=t.source_event_id WHERE e.source_id=$1 AND e.event_type='external_task' AND t.status!='CANCELLED' AND coalesce(e.raw_headers->'External-Task'->>'assignment_active','true')='true'", id) {
			if !seen[str(t, "external_id")] {
				if str(t, "status") != "COMPLETED" {
					q.updateTask(t["id"], M{"status": "COMPLETED", "completed_at": now})
				}
				assignment := obj(obj(t, "raw_headers"), "External-Task")
				assignment["assignment_active"] = false
				q.update("communication_events", t["event_id"], M{"raw_headers": M{"External-Task": assignment}})
				slog.Info("assigned task completed after Jira reconciliation", "source_id", id, "external_id", t["external_id"], "task_id", t["id"])
				result["closed_missing"] = result["closed_missing"].(int) + 1
				changed = true
			}
		}
	} else if !createOnly && boolean(body, "close_missing") {
		for _, t := range q.rows("SELECT t.id,e.external_id FROM tasks t JOIN communication_events e ON e.id=t.source_event_id WHERE e.source_id=$1 AND e.event_type='external_task' AND t.status NOT IN ('COMPLETED','CANCELLED')", id) {
			if !seen[str(t, "external_id")] {
				q.updateTask(t["id"], M{"status": "CANCELLED", "completed_at": nil})
				result["closed_missing"] = result["closed_missing"].(int) + 1
				changed = true
			}
		}
	}
	if changed {
		q.rebuildPlan()
	}
	return result
}
func sameTime(a, b any) bool {
	first, second := timestamp(a), timestamp(b)
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return first.Equal(*second)
}
