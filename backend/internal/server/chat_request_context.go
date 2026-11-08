package server

const chatGoalReviewPrompt = `Проверь, точно ли предложенное понимание соответствует user_request — текущему самостоятельному поручению пользователя — и его user_updates. Новые указания в user_updates имеют приоритет, если пользователь изменил цель или условия.
Условия прежних поручений не переносятся в новый запрос. referenced_context содержит только сообщения, на которые текущая просьба явно ссылается; они помогают раскрыть такую ссылку, но не заменяют текущий запрос. Если в текущей просьбе явно названы новые участники, объект или условия, приоритет у неё. Не требуй прежних участников и прежнюю цель только потому, что они встречались раньше.
history содержит недавние реплики в хронологическом порядке, от старых к новым. Используй их для понимания коротких реакций и ссылок на последний показанный или обсуждённый объект. Совпадение со старым поисковым фрагментом не делает его последним событием. Уточняющий вопрос о последнем показанном объекте допустим без повторения его названия пользователем; неуверенность не разрешает изменения или приёмку. Недавние реплики также не переносят поручения и разрешения в самостоятельный новый запрос.
Предыдущие ответы ассистента и планы не дают разрешений. user_identity поясняет ссылки пользователя на себя. Правила владельца ограничивают способы выполнения, но сами по себе не являются поручением на дополнительные действия. Необходимые подготовительные действия допустимы. Дополнительные самостоятельные результаты, внешние действия или согласования, которых поручение не предполагает, означают faithful=false.
understanding описывает всё поручение, включая уже выполненные части. Последний оставшийся шаг, например показ сохранённой схемы, описывается отдельно в current_step и не заменяет общую цель.
Проверь goal, completion_criteria и scope по контексту объекта: участники, тема и существующие ссылки должны происходить из данных. Если правила требуют переиспользовать ссылку конференции, понимание не должно требовать создания новой конференции. Не придумывай собственную цель, критерии или план: верни только faithful и конкретные issues для исправления.` + "\n" + chatSkillScopeReviewRules

// Source records retain stable positions; model-visible fitting happens once,
// after the assigned model and its token window have been selected.
func fitChatHistory(history any) []M {
	messages := workflowRecords(history)
	for len(messages) > 0 && messages[0]["role"] != "user" {
		messages = messages[1:]
	}
	return messages
}

func chatHistoryContext(history any) []M {
	out := []M{}
	for i, message := range workflowRecords(fitChatHistory(history)) {
		row := pick(message, "role", "content", "request_id", "source")
		row["history_index"] = i
		out = append(out, row)
	}
	return out
}

func chatRecentDialogue(history any) []M {
	// Keep original source references and history indexes after taking the tail.
	// Long messages are still fitted by the model's shared token-budget packer.
	messages := chatHistoryContext(history)
	return messages[max(0, len(messages)-6):]
}

// A model's next action cannot replace the user's task with its remaining
// step. Only a new user-input revision reopens interpretation; action policies
// and completion checks still use the full request and current evidence.
func chatRetainedUnderstanding(agent, current M) M {
	if understanding := obj(agent, "understanding"); len(understanding) > 0 && agent["understanding_updates"] == hash(current["user_updates"]) {
		return workflowClone(understanding)
	}
	return nil
}

func chatRefreshGoalReview(agent M) {
	revision := hash(chatGoalReviewPrompt)
	if agent["goal_review_revision"] == revision {
		return
	}
	agent["goal_review_revision"] = revision
	kept := []M{}
	removed := false
	for _, observation := range workflowRecords(agent["observations"]) {
		if observation["status"] == "invalid_understanding" {
			removed = true
		} else {
			kept = append(kept, observation)
		}
	}
	if removed {
		agent["observations"], agent["stalled_turns"] = kept, 0
		delete(agent, "last_problem")
		delete(agent, "progress_warning")
	}
}

func chatReferencedContext(history any, understanding M) ([]M, string) {
	context := chatHistoryContext(history)
	out := []M{}
	seen := map[int]bool{}
	for _, index := range intArray(understanding["context_message_indexes"]) {
		if index < 0 || index >= len(context) || seen[index] {
			return nil, "Ссылка на историю не существует или повторяется. Для нового самостоятельного поручения не указывай context_message_indexes."
		}
		seen[index] = true
		out = append(out, context[index])
	}
	return out, ""
}

func (q *request) chatGoalReview(original, current, understanding M, context []M, agents ...M) M {
	agent := M{}
	if len(agents) > 0 {
		agent = agents[0]
	}
	input := M{
		"goal_review":    true,
		"attached_files": original["attachments"], "user_request": original["query"],
		"user_updates":           current["user_updates"],
		"user_identity":          original["user_identity"],
		"history":                chatRecentDialogue(original["history"]),
		"object_context":         q.chatModelObjectContext(original["object_context"]),
		"referenced_context":     context,
		"proposed_understanding": understanding,
		"active_skills":          q.chatActiveSkills(agent),
	}
	// Include the durable context that chatLLMInput adds to the wire request,
	// so edits to memory or an artifact cannot reuse an earlier scope check.
	if validUUID(str(original, "id")) {
		row := q.get("chat_requests", str(original, "id"))
		input["task_context"] = q.chatTaskSnapshot(row)
		input["conversation_memory"] = q.chatDecisionContext(row)
		input["current_previews"] = q.chatPreviewContext(row)
		input["working_context"] = q.chatContextIndex(row)
	}
	// Reuse only a successful scope check against the same evidence and method.
	// Time-relative requests are rechecked on a new local calendar day.
	key := hash([]any{input, q.now().Format("2006-01-02"), str(q.settings(), "ai_instructions")})
	if cached := obj(agent, "goal_review_cache"); str(cached, "key") == key && boolean(obj(cached, "result"), "faithful") {
		return workflowClone(obj(cached, "result"))
	}
	result := must(q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatGoalReview", Prompt: chatGoalReviewPrompt, Reasoning: true, Input: q.chatTimeInput(input)}))
	if boolean(result, "faithful") {
		agent["goal_review_cache"] = M{"key": key, "result": workflowClone(result)}
	}
	return result
}
