package server

// Approval gates bind the effective fields read by an external-action component.
// A later transformation of those fields requires another asynchronous decision.
func (q *request) workflowEffectApproved(n workflowNode, env, step, run, component M) bool {
	fields := stringsArray(component["reads"])
	if len(fields) == 0 {
		fields = []string{"context"}
	}
	g := workflowDecode(run["graph"])
	ancestors := map[string]bool{}
	var visit func(string)
	visit = func(id string) {
		if ancestors[id] {
			return
		}
		ancestors[id] = true
		for _, p := range g.incoming(id) {
			visit(p)
		}
	}
	visit(n.ID)
	reviews := q.wfRows(`SELECT w.*,s.node_id FROM wf_reviews w JOIN wf_steps s ON s.id=w.step_id WHERE w.run_id=$1 AND w.state='APPROVED' AND w.choice='{}'::jsonb ORDER BY w.updated_at DESC`, run["id"])
	var approved M
	for _, review := range reviews {
		if ancestors[str(review, "node_id")] {
			approved = review
			break
		}
	}
	required := boolean(workflowNodeOptions(n), "require_review")
	if approved == nil && !required {
		return true
	}
	if approved != nil {
		same := true
		for _, path := range fields {
			before, after := workflowPath(obj(approved, "envelope"), path), workflowPath(env, path)
			if n.Type == "core.calendar.event_create" && path == "context.proposed_calendar_event" {
				before = q.calendarDeliveryArgs(obj(M{"value": before}, "value"))
				after = q.calendarDeliveryArgs(obj(M{"value": after}, "value"))
			}
			same = same && string(workflowJSON(before)) == string(workflowJSON(after))
		}
		if same {
			return true
		}
	}
	existing := q.wfRows(`SELECT * FROM wf_reviews WHERE step_id=$1`, step["id"])
	if len(existing) > 0 {
		fail(409, "Approved action changed; create a fresh review before continuing")
	}
	q.wfExec(`INSERT INTO wf_reviews(id,run_id,step_id,title,description,envelope,kind) VALUES($1,$2,$3,$4,$5,$6,'gate')`, newID(), run["id"], step["id"], "Подтвердите действие: "+n.Name, "Проверьте текущий контекст перед выполнением внешнего действия.", workflowJSON(env))
	q.wfHistory(run["id"], step["id"], n.ID, "approval_required", M{"fields": fields})
	return false
}

// The immutable input is authoritative even if a step edits source/original.
func (q *request) workflowActionFresh(run M) bool {
	if run["object_type"] == "chat" {
		c := obj(obj(run, "input"), "context")
		if revision := str(c, "_ai_rules_revision"); revision != "" && revision != hash(str(q.settings(), "ai_instructions")) {
			return false
		}
		if revision := str(c, "_ai_updates_revision"); revision != "" {
			rows := q.rows(`SELECT user_updates FROM chat_requests WHERE id::text=$1`, run["object_id"])
			if len(rows) > 0 && revision != hash(rows[0]["user_updates"]) {
				return false
			}
		}
	}
	source := obj(obj(run, "input"), "source")
	if run["mode"] != "live" || source["kind"] != "action" {
		return true
	}
	current := q.workflowInput(str(run, "object_type"), str(run, "object_id"))
	return string(workflowJSON(obj(current, "original")["updated_at"])) == string(workflowJSON(source["revision"]))
}

func (q *request) workflowInternalToolApproved(n workflowNode, env, step, run M) bool {
	if run["object_type"] != "chat" {
		return true
	}
	if !q.workflowActionFresh(run) {
		fail(409, "Условия действия изменились")
	}
	if !boolean(workflowNodeOptions(n), "require_review") {
		return true
	}
	obj(env, "context")["proposed_action"] = M{"tool": n.Name, "arguments": n.Parameters}
	return q.workflowEffectApproved(n, env, step, run, M{"reads": []string{"context.proposed_action"}})
}
