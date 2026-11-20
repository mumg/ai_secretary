package server

import (
	"strings"
	"unicode/utf8"
)

const (
	chatAIInstructionAppendTool = "core.ai_instructions.append"
	chatAIInstructionWrite      = "ai_instructions_write"
	aiInstructionsLimit         = 32000
)

func chatAIInstructionComponent() M {
	return M{
		"id": chatAIInstructionAppendTool, "name": "Добавить в Инструкции AI", "version": 1,
		"description":      "Запоминает постоянное правило поведения AI и его назначение в настройках приложения для следующих чатов и процессов.",
		"llm_instructions": "Только по явной просьбе пользователя запомнить правило поведения AI на будущее или добавить его в «Инструкции AI». Передай instruction (что делать и когда) и purpose (зачем), используя точные фрагменты слов пользователя из запроса или его уточнений. Не дописывай смысл от себя. Уточни недостающую часть, если пользователь явно просит записать инструкцию. Факты, заметки, справочники и явно адресованные памяти записи сохраняй через core.memory.save. Вызывай запись отдельным шагом. saved=true означает, что правило уже есть в настройках и будет применяться при следующих обращениях к модели.",
		"parameters_schema": toolObject(M{
			"instruction": M{"type": "string", "minLength": 1, "maxLength": aiInstructionsLimit},
			"purpose":     M{"type": "string", "minLength": 1, "maxLength": aiInstructionsLimit},
		}, "instruction", "purpose"),
		"output_schema": toolObject(M{
			"saved": M{"type": "boolean"}, "added": M{"type": "boolean"},
			"instruction": M{"type": "string"}, "purpose": M{"type": "string"},
		}, "saved", "added", "instruction", "purpose"),
		"outputs": []string{"Далее"}, "writes": []string{"context.tool_result"},
		"tool": true, "builtin": true, "side_effects": true, "idempotent": true,
		"icon": "/admin/assets/workflow-icons/core.review.svg",
	}
}

func (q *request) workflowAppendAIInstruction(n workflowNode, env, step, run M) (string, []int) {
	args := workflowNodeParameters(n)
	instruction, purpose := strings.TrimSpace(str(args, "instruction")), strings.TrimSpace(str(args, "purpose"))
	if instruction == "" || purpose == "" || strings.ContainsRune(instruction, 0) || strings.ContainsRune(purpose, 0) {
		fail(422, "Укажите правило и его назначение")
	}
	requireReview := false
	if !q.isMCPAgentInvocation(run, chatAIInstructionAppendTool) {
		if run["mode"] != "live" || run["object_type"] != "chat" || !validUUID(str(run, "parent_id")) || !validUUID(str(run, "object_id")) {
			fail(403, "Инструкции AI можно добавить по просьбе пользователя в активном чате или прямым вызовом MCP")
		}
		current := q.get("chat_requests", run["object_id"])
		permissions := obj(obj(obj(run, "input"), "context"), "_chat_permissions")
		var problem string
		problem, requireReview = chatPermissionProblem(M{"permissions": permissions}, current, chatAIInstructionComponent())
		if problem != "" {
			fail(403, problem)
		}
		if !chatUserTextContains(current, instruction) || !chatUserTextContains(current, purpose) {
			fail(422, "Передайте правило и его назначение словами пользователя из текущего запроса или его уточнений")
		}
	}
	entry := instruction + "\nЗачем: " + purpose
	if utf8.RuneCountInString(entry) > aiInstructionsLimit {
		fail(422, "Правило и назначение превышают допустимый размер инструкций AI")
	}

	// Serialize appends with each other and with the settings editor. The
	// workflow commits the settings update and step result in one transaction.
	q.exec(`INSERT INTO system_settings(id,payload) VALUES(1,'{}') ON CONFLICT(id) DO NOTHING`)
	q.exec(`SELECT id FROM system_settings WHERE id=1 FOR UPDATE`)
	existing := str(q.settings(), "ai_instructions")
	added := !strings.Contains("\n\n"+existing+"\n\n", "\n\n"+entry+"\n\n")
	if added {
		if requireReview {
			n.Settings = workflowClone(n.Settings)
			if n.Settings == nil {
				n.Settings = M{}
			}
			n.Settings["require_review"] = true
		}
		if !q.workflowInternalToolApproved(n, env, step, run) {
			return "WAITING_REVIEW", nil
		}
		text := entry
		if existing != "" {
			text = existing + "\n\n" + entry
		}
		if utf8.RuneCountInString(text) > aiInstructionsLimit {
			fail(422, "В настройках «Инструкции AI» нет места для нового правила")
		}
		q.saveAIInstructions(text)
	}
	obj(env, "context")["tool_result"] = M{"saved": true, "added": added, "instruction": instruction, "purpose": purpose}
	return "COMPLETED", []int{0}
}

func chatUserTextContains(current M, text string) bool {
	quote := chatPermissionText(text)
	if quote == "" || strings.ContainsRune(text, 0) {
		return false
	}
	if strings.Contains(chatPermissionText(str(current, "query")), quote) {
		return true
	}
	for _, update := range workflowRecords(current["user_updates"]) {
		if strings.Contains(chatPermissionText(str(update, "text")), quote) {
			return true
		}
	}
	return false
}
