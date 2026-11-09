package server

import "strings"

func chatPlannerContextRead(id string) bool {
	switch id {
	case "core.chat_context.list", "core.chat_context.search", "core.chat_context.read", "core.chat_context.list_messages", "core.chat_context.read_message", "core.chat_context.read_source", "core.chat_context.read_preview", "core.memory.search", "core.memory.read", "core.context.refresh", "core.execution.result":
		return true
	}
	return false
}

func chatContextReadInstruction() string {
	return "Для осмысления читай память и контекст прямыми инструментами через action=prepare_context, calls:[{tool_id,arguments}], вне JavaScript. core.chat_context.read внутри скрипта допустим только для изменения объекта: options.purpose=transform и объявленное сохранение core.chat_context.save/patch."
}

func chatProgramTransformsContext(plan M) bool {
	for _, d := range workflowRecords(plan["declarations"]) {
		if d["tool_id"] == "core.chat_context.save" || d["tool_id"] == "core.chat_context.patch" {
			return true
		}
	}
	return false
}

func chatProgramContextReadProblem(p, call M) string {
	id := str(call, "tool_id")
	if !chatPlannerContextRead(id) {
		return ""
	}
	if id == "core.chat_context.read" && obj(call, "options")["purpose"] == "transform" && chatProgramTransformsContext(obj(p, "plan")) {
		return ""
	}
	return chatContextReadInstruction()
}

// Dispatch the existing scoped read handlers directly. No JavaScript VM or
// child program is created, and write handlers cannot enter this channel.
func (q *request) chatPrepareContext(decision, agent, original M) {
	previous := workflowRecords(agent["context_preparation"])
	defer func() {
		fingerprint := hash(agent["context_preparation"])
		if fingerprint == agent["context_preparation_fingerprint"] {
			agent["context_preparation_repeats"] = num(agent, "context_preparation_repeats") + 1
		} else {
			agent["context_preparation_repeats"] = 0
		}
		agent["context_preparation_fingerprint"] = fingerprint
		if num(agent, "context_preparation_repeats") >= 2 {
			q.chatProgramPause(agent, original, "Чтение контекста повторяется без новых данных")
		}
		// Keep earlier pages for understanding, replacing refreshed reads of
		// exactly the same arguments. A new user input clears this preparation.
		results := workflowRecords(agent["context_preparation"])
		for _, old := range previous {
			replaced := false
			for _, current := range results {
				if old["tool_id"] == current["tool_id"] && hash(old["arguments"]) == hash(current["arguments"]) {
					replaced = true
					break
				}
			}
			if !replaced {
				results = append(results, old)
			}
		}
		agent["context_preparation"] = results
	}()
	calls := workflowRecords(decision["calls"])
	results := []M{}
	agent["turn"] = num(agent, "turn") + 1
	agent["last_action"] = "prepare_context"
	if len(calls) == 0 || len(calls) > 8 {
		agent["context_preparation"] = []M{{"error": "Подготовка содержит от 1 до 8 прямых чтений"}}
		return
	}
	for _, call := range calls {
		tool := chatProgramTool(q.toolCatalog(), str(call, "tool_id"))
		if !chatPlannerContextRead(str(call, "tool_id")) || tool == nil || boolean(tool, "side_effects") {
			agent["context_preparation"] = []M{{"error": "Подготовка контекста разрешает только прямые инструменты чтения памяти и контекста"}}
			return
		}
		if problem := workflowSchemaProblem(obj(tool, "input_schema"), obj(call, "arguments")); problem != "" {
			agent["context_preparation"] = []M{{"tool_id": call["tool_id"], "error": problem}}
			return
		}
	}
	for _, call := range calls {
		value, problem := q.chatPrepareContextCall(call, original)
		result := M{"tool_id": call["tool_id"], "arguments": call["arguments"], "result": value}
		if problem != "" {
			result["error"] = problem
		}
		results = append(results, result)
		q.chatActivity(original["id"], newID(), "context_preparation", "Контекст прочитан прямым инструментом", result)
	}
	agent["context_preparation"] = results
}

func (q *request) chatPrepareContextCall(call, original M) (value M, problem string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if e, ok := recovered.(apiError); ok && e.Status < 500 {
				value = nil
				problem = e.Detail
			} else {
				panic(recovered)
			}
		}
	}()
	id := str(call, "tool_id")
	if !chatPlannerContextRead(id) {
		return nil, "Разрешено только чтение контекста"
	}
	env := M{"original": workflowClone(original), "context": M{}}
	run := M{"object_type": "chat", "object_id": original["id"], "mode": "live"}
	node := workflowNode{Type: id, Parameters: workflowClone(obj(call, "arguments"))}
	var state string
	switch {
	case strings.HasPrefix(id, "core.chat_context."):
		state, _ = q.workflowChatContextTool(node, env, M{}, run)
	case strings.HasPrefix(id, "core.memory."):
		state, _ = q.workflowMemoryTool(node, env, M{}, run)
	default:
		state, _ = q.workflowExecutionTool(node, env, M{}, run)
	}
	if state != "COMPLETED" {
		return nil, "Прямое чтение контекста не завершено"
	}
	return obj(obj(env, "context"), "tool_result"), ""
}
