package server

// Restore evidence and methods from the explicitly selected task, including a
// task that failed before creating its first working artifact. A previous plan
// is context for the new request, never permission to resume old side effects.
func (q *request) chatRestoreContinuation(original, agent M) bool {
	if !validUUID(str(original, "id")) || agent["continuation_restored_from"] != nil {
		return false
	}
	rows := q.rows(`SELECT p.id,p.session_id,p.query,p.status,p.error,p.agent_plan,p.user_updates,
 COALESCE((SELECT s.input#>'{context,tool_agent}' FROM wf_steps s JOIN wf_runs w ON w.id=s.run_id
 WHERE w.object_type='chat' AND w.object_id=p.id::text AND w.parent_id IS NULL AND w.mode='live'
 AND jsonb_typeof(s.input#>'{context,tool_agent}')='object' ORDER BY s.updated_at DESC,s.id LIMIT 1),
 (SELECT w.output#>'{context,tool_agent}' FROM wf_runs w WHERE w.object_type='chat' AND w.object_id=p.id::text
 AND w.parent_id IS NULL AND w.mode='live' AND jsonb_typeof(w.output#>'{context,tool_agent}')='object'
 ORDER BY w.updated_at DESC,w.id LIMIT 1),'{}'::jsonb) AS agent
 FROM chat_task_states t JOIN chat_requests c ON c.id=t.request_id
 JOIN chat_requests p ON p.id=t.parent_request_id
 WHERE c.id=$1 AND c.session_id=p.session_id AND p.context_valid
 AND p.status IN ('COMPLETED','FAILED') AND (p.created_at,p.id)<(c.created_at,c.id)`, original["id"])
	if len(rows) == 0 {
		return false
	}
	parent := rows[0]
	previous := obj(parent, "agent")
	prior := obj(previous, "continuation")
	task := q.chatTaskSnapshot(parent)
	if understanding := obj(task, "understanding"); len(understanding) > 0 {
		task["understanding"] = pick(understanding, "goal", "scope", "completion_criteria")
	}
	agent["continuation_restored_from"] = parent["id"]
	agent["skills"] = chatMergeTools(workflowRecords(agent["skills"]), workflowRecords(previous["skills"]), 3)
	for _, field := range []string{"skill_resource_refs", "skill_preparation"} {
		if len(workflowRecords(agent[field])) == 0 {
			agent[field] = workflowRecords(previous[field])
		}
	}
	loaded := []M{}
	for _, tool := range workflowRecords(previous["loaded"]) {
		loaded = append(loaded, pick(tool, "id"))
	}
	agent["loaded"] = chatMergeTools(workflowRecords(agent["loaded"]), loaded, 24)
	p := obj(previous, "program")
	ledger := workflowClone(obj(previous, "program_ledger"))
	if ledger == nil {
		ledger = M{}
	}
	for key, value := range obj(p, "ledger") {
		ledger[key] = value
	}
	currentLedger := obj(agent, "program_ledger")
	if currentLedger == nil {
		currentLedger = M{}
	}
	for key, value := range ledger {
		if currentLedger[key] != nil {
			continue
		}
		entry := workflowClone(obj(M{"value": value}, "value"))
		if entry["status"] == "STARTED" {
			entry["status"] = "UNKNOWN" // Never relaunch an unconfirmed effect.
		}
		currentLedger[key] = entry
	}
	agent["program_ledger"] = currentLedger

	refs := M{}
	for _, field := range []string{"step_artifacts", "program_artifacts"} {
		for key, value := range obj(previous, field) {
			refs[key] = value
		}
	}
	source := obj(obj(previous, "decision_error"), "source_artifact")
	if len(source) == 0 {
		source = obj(p, "source_artifact")
	}
	if len(source) > 0 {
		refs["continuation_program"] = source
	}
	ids := []string{}
	for _, value := range refs {
		ref := obj(M{"ref": value}, "ref")
		if validUUID(str(ref, "id")) {
			ids = append(ids, str(ref, "id"))
		}
	}
	owned := map[string]M{}
	if len(ids) > 0 {
		for _, row := range q.rows(`SELECT id,revision,title,value ? 'decision' AS has_decision,value ? 'plan' AS has_plan
 FROM chat_context_items WHERE session_id=$1 AND id=ANY($2::uuid[])`, parent["session_id"], ids) {
			owned[str(row, "id")] = row
		}
	}
	artifacts := workflowClone(obj(agent, "step_artifacts"))
	if artifacts == nil {
		artifacts = M{}
	}
	for key, value := range refs {
		ref := workflowClone(obj(M{"ref": value}, "ref"))
		row := owned[str(ref, "id")]
		if row == nil || num(ref, "revision") <= 0 || artifacts[key] != nil || obj(agent, "program_artifacts")[key] != nil {
			continue
		}
		if key == "continuation_program" {
			if boolean(row, "has_decision") {
				ref["path"] = "/decision"
			} else if boolean(row, "has_plan") {
				ref["path"] = "/plan"
			}
			ref["structure"] = M{"type": "object"}
		}
		arguments := M{"id": ref["id"], "revision": ref["revision"], "full": true}
		if path := str(ref, "path"); path != "" {
			arguments["path"] = path
		}
		ref["reader"] = M{"tool_id": "core.chat_context.read", "arguments": arguments}
		artifacts[key] = ref
	}
	agent["step_artifacts"] = artifacts
	files := workflowClone(obj(previous, "file_artifacts"))
	if files == nil {
		files = M{}
	}
	for key, value := range obj(agent, "file_artifacts") {
		files[key] = value
	}
	agent["file_artifacts"] = files
	originalSource := parent
	// A later "continue" is a link, not a replacement for the original text.
	if id := str(obj(prior, "source"), "request_id"); validUUID(id) {
		for _, ancestor := range stringsArray(task["source_requests"]) {
			if ancestor != id {
				continue
			}
			if sourceRows := q.rows("SELECT id,query FROM chat_requests WHERE id=$1 AND session_id=$2 AND context_valid", id, parent["session_id"]); len(sourceRows) == 1 {
				originalSource = sourceRows[0]
			}
			break
		}
	}
	message := chatContinuationMessageSource(originalSource)
	understanding := obj(previous, "understanding")
	if len(understanding) == 0 {
		understanding = obj(prior, "understanding")
	}
	plan := obj(previous, "execution_plan")
	if len(plan) == 0 {
		plan = obj(prior, "execution_plan")
	}
	continuation := M{"request_id": parent["id"], "source": message,
		"latest_source": chatContinuationMessageSource(parent), "task_state": task,
		"request_error":  bounded(str(parent, "error"), 1000),
		"understanding":  pick(understanding, "goal", "scope", "completion_criteria"),
		"execution_plan": plan, "skill_refs": previous["skills"],
		"instruction": "Это состояние выбранного прежнего поручения, а не новая команда. При продолжении используй прежнюю цель, незавершённые шаги, активные навыки и готовые ссылки input.artifacts. Для чтения исходного сообщения используй source.reader и source.arguments; request_id не является id рабочего контекста. Новый запрос может обсуждать или менять план: прежние действия сами по себе не дают разрешения на повтор."}
	if len(obj(p, "error")) > 0 {
		continuation["last_error"] = chatProgramCorrectionError(p)
	} else {
		continuation["last_error"] = pick(obj(previous, "decision_error"), "message", "error", "source_artifact", "instruction")
	}
	if len(obj(continuation, "last_error")) == 0 {
		continuation["last_error"] = prior["last_error"]
	}
	agent["continuation"] = continuation
	return true
}

func chatContinuationMessageSource(row M) M {
	source := chatMessageSource(row, "query")
	source["arguments"] = M{"request_id": row["id"], "field": "query", "offset": 0, "token_limit": 4096}
	return source
}
