package server

import "fmt"

// Count decisions, never polling or asynchronous waits. The persisted counter
// bounds planning, repeated discovery and invalid calls across worker restarts.
func (q *request) chatAgentProgress(id, stepID any, agent M, progressed bool, live *chatLiveWriter) {
	if progressed {
		agent["stalled_turns"] = 0
		delete(agent, "progress_warning")
		delete(agent, "last_problem")
		return
	}
	count := int(num(agent, "stalled_turns")) + 1
	agent["stalled_turns"] = count
	agent["progress_warning"] = "Предыдущий шаг не продвинул выполнение: повтор плана, поиск без новых инструментов или недопустимый вызов. Выполни доступный следующий шаг либо объясни препятствие; не повторяй решение."
	if count < 3 {
		return
	}
	// An explicit user continuation gets another bounded attempt. Keep the
	// warning so resuming does not silently forget why execution was paused.
	agent["stalled_turns"] = 0
	q.exec(`UPDATE chat_requests SET control_state='PAUSED',updated_at=now() WHERE id=$1`, id)
	message := q.contactText("Выполнение приостановлено: AI повторяет шаги без продвижения. Напишите уточнение или попросите продолжить в чате.", "Execution paused: AI is repeating steps without progress. Clarify or ask to continue in the chat.", "执行已暂停：AI 重复步骤但未取得进展。请在聊天中补充说明或要求继续。")
	reason := bounded(str(agent, "last_problem"), 2000)
	if reason != "" {
		message += "\n\n" + q.contactText("Причина: ", "Reason: ", "原因：") + reason
	}
	q.chatActivity(id, toString(stepID)+":stalled:"+fmt.Sprint(agent["turn"]), "assistant", message, M{"reason": reason})
	live.publish(chatUpdate{Stage: "tools", Message: message})
	live.flush() // A pause has no later polling step to flush a throttled update.
}

func chatAgentFoundNewTools(agent M, found []M) bool {
	known := map[string]bool{}
	ids := stringsArray(agent["discovered_tools"])
	for _, id := range ids {
		known[id] = true
	}
	for _, tool := range workflowRecords(agent["loaded"]) {
		if id := str(tool, "id"); !known[id] {
			known[id] = true
			ids = append(ids, id)
		}
	}
	changed := false
	for _, tool := range found {
		if id := str(tool, "id"); !known[id] {
			known[id], changed = true, true
			ids = append(ids, id)
		}
	}
	agent["discovered_tools"] = ids
	return changed
}
