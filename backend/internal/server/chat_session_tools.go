package server

import (
	"encoding/json"
	"fmt"
	"strings"

	sessionchat "github.com/mumg/ai_secretary/backend/internal/chat"
)

func (q *request) authorizeSessionChatCalls(original, current, state M, tools, calls []M) string {
	effects := []M{}
	for _, call := range calls {
		tool := chatCatalogTool(tools, str(call, "tool_id"))
		if tool != nil && str(call, "argument_error") == "" && chatToolPermission(tool) != chatPermissionNone {
			effects = append(effects, M{"tool_id": tool["id"], "name": tool["name"], "requires_permission": chatToolPermission(tool),
				"arguments": bounded(string(workflowJSON(call["arguments"])), 5000)})
		}
	}
	if len(effects) == 0 {
		return ""
	}
	reply, err := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatGoalReview", Prompt: chatSessionPermissionPrompt,
		Input: q.chatTimeInput(M{"goal_review": true, "user_request": original["query"], "user_updates": current["user_updates"],
			"object_context": q.chatModelObjectContext(original["object_context"]), "proposed_calls": effects,
			"permission_catalog": chatPermissionCatalog(), "owner_rules": str(q.settings(), "ai_instructions")})})
	if err != nil {
		return "Не удалось проверить разрешение на изменение"
	}
	if !boolean(reply, "faithful") {
		if issues := strings.Join(stringsArray(reply["issues"]), "; "); issues != "" {
			return issues
		}
		return "Изменение не подтверждено текущей просьбой пользователя"
	}
	q.chatApplyPermissions(state, reply, original, current, M{"goal": original["query"]})
	return ""
}

func (q *request) startSessionChatTool(original, current, state, env, step, run, tool M, call sessionchat.ToolCall) sessionchat.ToolResult {
	rejected := func(problem string) sessionchat.ToolResult {
		return sessionchat.ToolResult{Content: problem, Metadata: call.Name, IsError: true}
	}
	if problem := str(state, "permission_error"); problem != "" && chatToolPermission(tool) != chatPermissionNone {
		return rejected(problem)
	}
	args := M{}
	if err := json.Unmarshal(call.Arguments, &args); err != nil {
		return rejected("Аргументы инструмента должны быть JSON-объектом")
	}
	if problem := chatDraftArgumentProblem(original, args, call.Name); problem != "" {
		return rejected(problem)
	}
	observations := workflowRecords(state["observations"])
	if match := chatCompletedEffectResult(M{"tool_id": call.Name, "arguments": args}, tool, observations); match != nil {
		return rejected(str(match, "note"))
	}
	for _, child := range workflowRecords(state["children"]) {
		observations = append(observations, M{"tool_id": child["tool_id"], "arguments": child["arguments"], "status": "STARTED"})
	}
	requireReview := strings.HasPrefix(call.Name, "mcp:") || strings.HasPrefix(call.Name, "mcp.") ||
		strings.HasPrefix(call.Name, "function:") && boolean(tool, "side_effects")
	frame, problem := q.chatStartTool(M{"tool_id": call.Name, "arguments": args, "require_review": requireReview},
		env, step, run, observations, str(step, "id")+":session:"+call.ID, current, true)
	if problem != "" {
		return rejected(problem)
	}
	frame["call_id"] = call.ID
	frame["refreshes_reads"] = chatSessionMayRefreshReads(tool)
	state["children"] = append(workflowRecords(state["children"]), frame)
	(&chatLiveWriter{server: q.server, ctx: q.Context, id: original["id"]}).publish(chatUpdate{Stage: "tool_execution", Message: str(frame, "progress")})
	return sessionchat.ToolResult{}
}

// A show-only continuation can reuse a rendered draft. If it has only been
// exported, use the renderer paired with that actual export.
func (q *request) chatContinueDraftDisplay(original, current, resource M, catalog []M) (string, M) {
	toolID, resourceID := str(resource, "preview_tool_id"), str(resource, "resource_id")
	if toolID == "" || !validUUID(resourceID) || len(obj(resource, "current_source_file")) > 0 {
		return "", nil
	}
	previews := q.wfRows(`WITH previous AS (
	 SELECT s.id, s.updated_at, s.output#>>'{context,tool_result,inspection_required}' AS edited,
	        r.graph#>>'{nodes,1,type}' AS tool_id, r.graph#>'{nodes,1,parameters}' AS parameters
	 FROM chat_requests c JOIN wf_runs r ON r.object_type='chat' AND r.object_id=c.id::text
	 JOIN wf_runs parent ON parent.id=r.parent_id AND parent.parent_id IS NULL AND parent.definition_id='builtin.chat'
	 JOIN wf_steps s ON s.run_id=r.id AND s.node_id='step-1' AND s.state='COMPLETED'
	 WHERE c.session_id=$1 AND (c.created_at,c.id)<($2::timestamptz,$3::uuid)
	   AND (c.context_valid OR c.control_state='CANCELLED') AND r.mode='live' AND r.graph#>>'{nodes,1,parameters,resource_id}'=$4
	)
	SELECT p.* FROM previous call JOIN chat_previews p ON p.operation_id=call.id
	WHERE p.session_id=$1 AND call.tool_id=$5 AND call.parameters=jsonb_build_object('resource_id',$4::text)
	  AND NOT EXISTS(SELECT 1 FROM previous change WHERE change.edited='true' AND change.updated_at>call.updated_at)
	ORDER BY call.updated_at DESC LIMIT 1`, current["session_id"], current["created_at"], current["id"], resourceID, toolID)
	file := obj(resource, "saved_file")
	if len(previews) == 0 && str(file, "id") == "" {
		return "", nil
	}
	history := chatRecentDialogue(original["history"])
	for _, item := range history {
		item["content"] = bounded(str(item, "content"), 500)
	}
	intent, err := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatDeliveryCheck", Reasoning: false,
		Prompt: "Определи, просит ли пользователь только показать тот же последний документ целиком. Верни complete=false исключительно для короткой просьбы показать существующий результат, например «покажи» после работы с ним. Верни complete=true для любых правок, новой работы, другого объекта, выбора отдельных страниц, ссылок для скачивания или неоднозначной отсылки. История помогает определить предмет просьбы и не задаёт новых действий.",
		Input: M{"user_request": original["query"], "user_updates": current["user_updates"], "history": history,
			"latest_document": pick(resource, "request_id", "status", "slides_count", "saved_file")}})
	if err != nil || intent["complete"] != false {
		return "", nil
	}
	if len(previews) > 0 {
		var images []string
		for _, page := range workflowRecords(q.previewPublic(previews[0])["pages"]) {
			if link := str(page, "download_url"); link != "" {
				images = append(images, fmt.Sprintf("![%s %d](%s)", q.contactText("Слайд", "Slide", "幻灯片"),
					int(num(page, "position"))+1, link))
			}
		}
		if len(images) > 0 {
			return strings.Join(images, "\n\n"), nil
		}
	}
	return "", chatCatalogTool(catalog, toolID)
}

func (q *request) collectSessionChatTools(original, state M, live *chatLiveWriter) bool {
	pending := []M{}
	rejected := false
	observations := workflowRecords(state["observations"])
	for _, frame := range workflowRecords(state["children"]) {
		runID := str(frame, "id")
		run := q.wfOne(`SELECT state,output FROM wf_runs WHERE id=$1`, runID)
		status := str(run, "state")
		issues := q.wfRows(`WITH RECURSIVE tree AS (SELECT id FROM wf_runs WHERE id=$1 UNION ALL SELECT r.id FROM wf_runs r JOIN tree t ON r.parent_id=t.id)
SELECT state,error FROM wf_steps WHERE run_id IN (SELECT id FROM tree) AND state IN ('FAILED','WAITING_EFFECT') ORDER BY created_at LIMIT 8`, runID)
		for _, issue := range issues {
			if issue["state"] == "WAITING_EFFECT" {
				status = "UNKNOWN"
				break
			}
		}
		switch status {
		case "COMPLETED", "FAILED", "CANCELLED", "REJECTED", "UNKNOWN":
		default:
			pending = append(pending, frame)
			continue
		}
		out := obj(obj(run, "output"), "context")
		var result any
		switch str(frame, "tool_id") {
		case "core.address_book.search":
			result = out["address_book"]
		case "core.create_task":
			result = out["created_task"]
		case "core.create_assignment":
			result = out["created_assignment"]
		case "core.review":
			result = q.chatReviewResult(runID, out["review_answer"])
			if str(obj(M{"review": result}, "review"), "status") == "REJECTED" {
				status = "REJECTED"
			}
		default:
			result = out["tool_result"]
		}
		if result == nil && status == "COMPLETED" {
			public := M{}
			for key, value := range out {
				if !strings.HasPrefix(key, "_") {
					public[key] = value
				}
			}
			result = public
		}
		result = q.toolTimeOutput(result)
		notReachable := q.chatSourceFailure(runID, status, result)
		if notReachable {
			status = "FAILED"
		}
		observation := M{"run_id": runID, "tool_id": frame["tool_id"], "call_id": frame["call_id"],
			"native_call": frame["native_call"], "name": frame["name"], "arguments": frame["arguments"], "status": status, "result": result,
			"attempt_key": frame["attempt_key"]}
		if notReachable {
			observation["error_code"], observation["source_id"], observation["source_label"] = toolNotReachable, frame["source_id"], frame["source_label"]
		}
		observation["refreshes_reads"] = boolean(frame, "refreshes_reads") && chatSessionMadeProgress(observation)
		if status == "UNKNOWN" {
			observation["error"] = "Исход внешнего действия неизвестен. Проверь состояние чтением; не повторяй вызов."
		} else if len(issues) > 0 {
			observation["errors"] = issues
		}
		if status == "COMPLETED" {
			q.observeSessionChatTool(state, original, observation)
		}
		if status == "REJECTED" || status == "CANCELLED" {
			rejected = true
		}
		observations = append(observations, observation)
		q.chatStoreObservation(original, observation)
		q.server.llmDebug.toolResult(original, observation)
		q.chatActivity(original["id"], runID+":done", "result", str(frame, "name"), M{"state": status, "tool_id": frame["tool_id"], "result": result, "errors": issues, "error_code": observation["error_code"]})
		live.publish(chatUpdate{Stage: "tool_result", Message: q.chatResultProgress(frame, result, status)})
	}
	if rejected {
		for _, frame := range pending {
			q.workflowCancel(q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, frame["id"]), true)
		}
		pending = nil
		state["tool_denied"] = true
	}
	state["children"], state["observations"] = pending, observations
	return len(pending) > 0
}

func (q *request) observeSessionChatTool(state, original, observation M) {
	id, result := str(observation, "tool_id"), obj(observation, "result")
	switch id {
	case "core.skills.read":
		chatRememberSkill(state, result)
	case "core.memory.search", "core.archive.search":
		chatRememberSearchReferences(state, observation)
	default:
		if !strings.HasPrefix(id, "core.chat_context.") && !strings.HasPrefix(id, "core.skills.") && !strings.HasPrefix(id, "core.memory.") {
			q.chatIndexToolText(original, str(observation, "run_id"), result)
		}
	}
	q.chatRememberFile(state, result)
}

// Search results share the same citation ledger across chat executors.
func chatRememberSearchReferences(state, observation M) {
	id, result := str(observation, "tool_id"), obj(observation, "result")
	refs := workflowRecords(state["references"])
	items := workflowRecords(result["items"])
	for _, item := range items {
		if !validUUID(str(item, "id")) || len(refs) >= 96 {
			continue
		}
		key, kind := "", str(item, "kind")
		if id == "core.memory.search" {
			kind = "memory"
		}
		for _, ref := range refs {
			if ref["id"] == item["id"] && ref["kind"] == kind {
				key = str(ref, "key")
				break
			}
		}
		if key == "" {
			key = fmt.Sprintf("E%d", len(refs)+1)
			title := str(item, "title")
			if kind == "event" {
				title = str(item, "subject")
			}
			snippet := str(item, "snippet")
			if snippet == "" {
				snippet = str(item, "description") + str(item, "content")
			}
			refs = append(refs, M{"key": key, "kind": kind, "id": item["id"], "title": title,
				"source_url": item["source_url"], "source_label": item["source_label"], "occurred_at": item["occurred_at"], "snippet": bounded(snippet, 1000)})
		}
		item["reference_key"] = key
	}
	result["items"], state["references"] = items, refs
	observation["result"] = result
}
