package server

// Only chat input and human review answers invalidate execution. Ordinary tool
// results remain data for the accepted script, not a reason to restart it.
func (q *request) chatReplanForUserInput(agent, original, current M) bool {
	revision := hash(pick(current, "user_updates", "attachments"))
	previous := str(agent, "chat_input_revision")
	changed := previous != "" && previous != revision
	p := obj(agent, "program")
	if previous == "" {
		// Upgrade an existing checkpoint without missing a pending user reply.
		if p["updates"] != nil && p["updates"] != hash(current["user_updates"]) {
			changed = true
		} else if agent["understanding_updates"] != nil && agent["understanding_updates"] != hash(current["user_updates"]) {
			changed = true
		}
	}
	agent["chat_input_revision"] = revision
	reason := str(agent, "chat_replan_reason")
	delete(agent, "chat_replan_reason")
	if !changed && reason == "" {
		return len(obj(agent, "replan_request")) > 0
	}
	if len(p) == 0 && len(obj(agent, "execution_plan")) == 0 && len(obj(agent, "understanding")) == 0 {
		return false // First interpretation already uses the latest chat input.
	}
	if reason == "" {
		reason = "Получен ответ пользователя или дополнительные данные в чате"
	}
	request := M{"reason": reason, "input_revision": revision, "previous_program_source": p["source_artifact"]}
	if len(p) > 0 {
		// Retire the VM and its queue. Already dispatched calls still report
		// their factual outcome through this ledger, without resuming the VM.
		retired := pick(p, "revision", "ledger", "source_artifact", "result_bytes")
		retired["plan"] = pick(obj(p, "plan"), "execution_step_id")
		agent["retired_program"] = retired
		agent["program_ledger"] = obj(p, "ledger")
		delete(agent, "program")
	}
	if plan := obj(agent, "execution_plan"); len(plan) > 0 {
		history := append(workflowRecords(agent["execution_plan_history"]), workflowClone(plan))
		agent["execution_plan_history"] = history[max(0, len(history)-16):]
	}
	for _, key := range []string{"execution_plan", "understanding_updates", "goal_reviewed", "goal_review_cache", "completion_review", "completion_review_revision", "delivery_decision", "decision_error", "program_pending_corrections", "program_static_attempts", "program_completion_retries", "context_preparation"} {
		delete(agent, key)
	}
	chatResetPermissions(agent)
	agent["replan_request"] = request
	agent["program_in_progress"] = true
	agent["stalled_turns"] = 0
	q.chatActivity(original["id"], newID(), "chat_replan_requested", "Новые данные чата: требуется новый план", request)
	return true
}

// Human answers come only from completed review records, never arbitrary tool
// text. They ground the revised task without changing permission quote rules.
func chatUserReviewAnswers(agent M) []M {
	answers := []M{}
	for _, observation := range workflowRecords(agent["observations"]) {
		result := obj(observation, "result")
		if observation["tool_id"] == "core.review" && validUUID(str(observation, "run_id")) && (result["status"] == "APPROVED" || result["status"] == "REJECTED") {
			answers = append(answers, pick(observation, "run_id", "result"))
		}
	}
	return answers
}
