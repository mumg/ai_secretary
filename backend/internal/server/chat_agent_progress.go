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
	if feedback := obj(agent, "completion_feedback"); len(feedback) > 0 && feedback["valid"] == false {
		message += "\n\n" + q.contactText("Не удалось подтвердить итог по источникам. Найденные материалы и рабочие результаты сохранены.", "The result could not be verified against its sources. Found materials and working results were saved.", "未能根据来源确认最终结果。已保留找到的资料和工作结果。")
	} else if reason != "" {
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

// Rejections of earlier decisions stay in the activity history, but once a
// corrected plan or batch is accepted they no longer describe the current
// state. Keeping them would let the model "fix" errors that are already gone.
var chatRejectedDecisionStatuses = map[string]bool{"invalid_decision": true, "invalid_response": true, "invalid_plan": true, "invalid_initial_assessment": true, "invalid_program": true, "invalid_program_response": true, "program_error": true}

func chatResolveRejectedDecisions(agent M) {
	kept := []M{}
	resolved := 0
	for _, observation := range workflowRecords(agent["observations"]) {
		if chatRejectedDecisionStatuses[str(observation, "status")] {
			resolved++
			continue
		}
		if str(observation, "status") == "program_stage_interrupted" && observation["error"] != nil {
			observation = workflowClone(observation)
			delete(observation, "error")
			observation["superseded"] = true
			resolved++
		}
		kept = append(kept, observation)
	}
	if resolved > 0 {
		agent["observations"] = kept
		agent["resolved_rejections"] = int(num(agent, "resolved_rejections")) + resolved
	}
}
