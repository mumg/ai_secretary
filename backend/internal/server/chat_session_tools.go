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
		observation := M{"run_id": runID, "tool_id": frame["tool_id"], "call_id": frame["call_id"],
			"native_call": frame["native_call"], "name": frame["name"], "arguments": frame["arguments"], "status": status, "result": result,
			"attempt_key": frame["attempt_key"]}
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
		q.chatActivity(original["id"], runID+":done", "result", str(frame, "name"), M{"state": status, "tool_id": frame["tool_id"], "result": result, "errors": issues})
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
	default:
		if !strings.HasPrefix(id, "core.chat_context.") && !strings.HasPrefix(id, "core.skills.") && !strings.HasPrefix(id, "core.memory.") {
			q.chatIndexToolText(original, str(observation, "run_id"), result)
		}
	}
	q.chatRememberFile(state, result)
}
