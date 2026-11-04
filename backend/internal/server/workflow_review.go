package server

func (q *request) workflowPublicReview(item, run M) M {
	category := "other"
	if run["object_type"] == "task" || run["object_type"] == "assignment" {
		category = "task"
	}
	env, calendar := q.calendarReviewEnvelope(item, run)
	payload := obj(env, "context")
	fields := reviewContentFields(payload, item["state"] == "PENDING")
	if item["kind"] != "gate" {
		fields = append(reviewProposalFields(payload), fields...)
	}
	description := item["description"]
	if calendar {
		fields = q.calendarReviewFields(obj(payload, "proposed_calendar_event"))
		description = q.contactText("Проверьте параметры встречи перед созданием события.", "Check the meeting details before creating the event.", "创建日程前请核对会议详情。")
	}
	return M{"id": item["id"], "kind": "review", "category": category, "title": reviewContentTitle(str(item, "title"), payload), "fields": fields, "description": description, "payload": payload, "status": item["state"], "created_at": item["created_at"], "revision": item["revision"], "workflow_run_id": item["run_id"], "is_simulation": run["mode"] == "simulation", "workflow_id": run["definition_id"], "source_url": item["source_url"], "source": q.reviewSource(item, run), "choice": item["choice"], "answer": item["answer"]}
}
func (q *request) workflowReview(id string) M {
	items := q.wfRows(`SELECT * FROM wf_reviews WHERE id=$1`, id)
	if len(items) == 0 {
		return nil
	}
	return q.workflowPublicReview(items[0], q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, items[0]["run_id"]))
}
func (q *request) workflowReviewDecision(id string, b M) M {
	item := q.wfOne(`SELECT * FROM wf_reviews WHERE id=$1`, id)
	run := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, item["run_id"])
	item = q.wfOne(`SELECT * FROM wf_reviews WHERE id=$1 FOR UPDATE`, id)
	textField(b, "status", 1, 16, true)
	enum(b, "status", "APPROVED", "REJECTED")
	answer := reviewChoiceAnswer(obj(item, "choice"), b)
	if item["state"] != "PENDING" {
		if item["state"] == b["status"] && num(b, "revision") == num(item, "decision_revision") && hash(answer) == hash(obj(item, "answer")) {
			return q.workflowPublicReview(item, run)
		}
		fail(409, "Review already decided")
	}
	if num(b, "revision") != num(item, "revision") {
		fail(409, "Context changed; refresh before deciding")
	}
	if run["state"] == "CANCELLED" || run["state"] == "REJECTED" || run["state"] == "COMPLETED" {
		fail(409, "Workflow no longer awaits review")
	}
	step := q.wfOne(`SELECT * FROM wf_steps WHERE id=$1 AND state='WAITING_REVIEW' FOR UPDATE`, item["step_id"])
	port := 0
	if b["status"] == "REJECTED" {
		port = 1
	}
	env, _ := q.calendarReviewEnvelope(item, run)
	if b["status"] == "APPROVED" && q.chatEmptyConfirmationReview(item, run) {
		fail(409, "В вопросе нет конкретного предложения. Дождитесь исправленного вопроса AI.")
	}
	if item["kind"] != "gate" {
		result := reviewDecisionResult(answer, str(b, "status"))
		if proposal := obj(env, "context")["review_proposal"]; proposal != nil {
			result["proposal"] = proposal
		}
		obj(env, "context")["review_answer"] = result
	}
	q.wfExec(`UPDATE wf_reviews SET state=$2,answer=$3,envelope=$4,decision_revision=revision,updated_at=now() WHERE id=$1`, id, b["status"], workflowJSON(answer), workflowJSON(env))
	if item["kind"] != "gate" && run["object_type"] == "chat" && b["status"] == "APPROVED" && obj(item, "choice")["mode"] == "text" && str(answer, "text") != "" {
		// Record the clarification at the user's decision, before later
		// corrections. Child consumption can occur much later (e.g. paused
		// parallel branches); it must not reorder or duplicate user intent.
		q.chatUpdate(str(run, "object_id"), str(answer, "text"))
	}
	if item["kind"] == "gate" && port == 0 {
		q.wfExec(`UPDATE wf_steps SET state='PENDING',input=$2,output=$2,next_at=now(),updated_at=now() WHERE id=$1`, step["id"], workflowJSON(env))
	} else {
		q.wfExec(`UPDATE wf_steps SET state='COMPLETED',output=$2,selected_outputs=$3,updated_at=now() WHERE id=$1`, step["id"], workflowJSON(env), workflowJSON([]int{port}))
	}
	q.wfHistory(run["id"], step["id"], str(step, "node_id"), "review_decision", M{"review_id": id, "decision": b["status"], "revision": item["revision"], "output": env, "changes": workflowDiff(obj(step, "input"), env)})
	q.wfExec(`UPDATE wf_runs SET output=$2,updated_at=now() WHERE id=$1`, run["id"], workflowJSON(env))
	g := workflowDecode(run["graph"])
	if port == 1 && (len(g.ports(str(step, "node_id"))) < 2 || len(g.ports(str(step, "node_id"))[1]) == 0) {
		q.workflowCancel(run, false)
		q.wfExec(`UPDATE wf_runs SET state='REJECTED',output=$2,updated_at=now() WHERE id=$1`, run["id"], workflowJSON(env))
	} else {
		q.workflowAdvance(run)
	}
	return q.workflowPublicReview(q.wfOne(`SELECT * FROM wf_reviews WHERE id=$1`, id), run)
}
func (s *Server) workflowReviewRoutes() {
	s.route("PUT /api/v1/review/{id}/context", true, func(q *request) any {
		b := q.body()
		item := q.wfOne(`SELECT * FROM wf_reviews WHERE id=$1`, q.id("id"))
		run := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, item["run_id"])
		item = q.wfOne(`SELECT * FROM wf_reviews WHERE id=$1 FOR UPDATE`, item["id"])
		if item["state"] != "PENDING" || run["state"] == "CANCELLED" || run["state"] == "REJECTED" {
			fail(409, "Review no longer editable")
		}
		if num(b, "revision") != num(item, "revision") {
			fail(409, "Context changed in another window")
		}
		value, ok := b["context"].(map[string]any)
		if !ok {
			fail(422, "Context must be an object")
		}
		if len(obj(item, "choice")) > 0 {
			fail(422, "Answer choices cannot be edited; submit a decision")
		}
		before := obj(item, "envelope")
		env := workflowClone(before)
		env["context"] = value
		validateWorkflowEnvelope(env)
		q.wfExec(`UPDATE wf_reviews SET envelope=$2,revision=revision+1,updated_at=now() WHERE id=$1`, item["id"], workflowJSON(env))
		q.wfHistory(run["id"], item["step_id"], "", "review_edit", M{"review_id": item["id"], "revision": num(item, "revision") + 1, "input": before, "output": env, "changes": workflowDiff(before, env)})
		q.wfExec(`UPDATE wf_runs SET output=$2,updated_at=now() WHERE id=$1`, run["id"], workflowJSON(env))
		return q.workflowPublicReview(q.wfOne(`SELECT * FROM wf_reviews WHERE id=$1`, item["id"]), run)
	})
}

// Native card decisions share the durable Review continuation. Take run locks
// before task/delegation write locks, as the executor does.
func (q *request) workflowNativeDecision(kind, id string, before, changes M) {
	pending := "NEEDS_CONFIRMATION"
	if kind == "assignment" {
		pending = "IN_REVIEW"
	}
	status := str(changes, "status")
	if before["status"] != pending || len(changes) == 0 {
		return
	}
	for _, item := range q.wfRows(`SELECT w.* FROM wf_reviews w JOIN wf_runs r ON r.id=w.run_id WHERE r.mode='live' AND r.object_type=$1 AND r.object_id=$2 AND w.state='PENDING' ORDER BY r.created_at,r.id`, kind, id) {
		run := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, item["run_id"])
		node, found := workflowDecode(run["graph"]).node(str(q.wfOne(`SELECT node_id FROM wf_steps WHERE id=$1`, item["step_id"]), "node_id"))
		if !found || !boolean(node.Parameters, "domain_confirmation") {
			continue
		}
		item = q.wfOne(`SELECT * FROM wf_reviews WHERE id=$1 FOR UPDATE`, item["id"])
		if item["state"] != "PENDING" {
			continue
		}
		env := workflowClone(obj(item, "envelope"))
		current := workflowClone(before)
		for key, value := range changes {
			current[key] = value
		}
		obj(env, "context")[kind] = current
		q.wfExec(`UPDATE wf_reviews SET envelope=$2,revision=revision+1,updated_at=now() WHERE id=$1`, item["id"], workflowJSON(env))
		q.wfHistory(run["id"], item["step_id"], node.ID, "native_edit", M{"input": item["envelope"], "output": env, "changes": workflowDiff(obj(item, "envelope"), env)})
		if status == "" || status == pending {
			continue
		}
		decision := "APPROVED"
		if status == "CANCELLED" {
			decision = "REJECTED"
		}
		q.workflowReviewDecision(str(item, "id"), M{"status": decision, "revision": num(item, "revision") + 1})
	}
}
