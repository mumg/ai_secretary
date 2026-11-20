package server

import "testing"

func TestChatDeliveryCheckpointIsScopedAndNewUpdatesInvalidateIt(t *testing.T) {
	s, plugin, _, turn := previewFixture(t)
	saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": previewSpec()})
	previewRun(t, s, turn, str(plugin, "id")+":preview", M{"context_id": saved["id"], "context_revision": 1, "page": 2})
	step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", previewBody(step), 200)
	checks := 0
	chatWorkflowModel(t, s, nil, nil, nil, nil, func(input M) any {
		checks++
		if str(input, "user_request") == "Собери готовый файл" {
			return M{"complete": false, "answer": "", "basis": "Нет файла", "remaining": "Нужна сборка файла"}
		}
		return M{"complete": true, "answer": "Страница показана", "basis": "Рендер завершён", "remaining": ""}
	})
	foreign := chatContextFixture(t, s, "", "Другой учебный разговор", false)
	policyJob(t, s, func(q *request) {
		agent := M{"understanding": M{"goal": turn["query"]}}
		if q.chatDeliveryDecision(foreign, M{}, agent, nil) != nil || checks != 0 {
			t.Fatal("Foreign preview affected another request")
		}
		if q.chatDeliveryDecision(turn, M{}, agent, nil) == nil || q.chatDeliveryDecision(turn, M{}, agent, nil) == nil || checks != 1 {
			t.Fatal("Delivered answer was lost or checked repeatedly", checks)
		}
		updates := M{"user_updates": []M{{"text": "Теперь измени страницу", "at": workflowDate()}}}
		if q.chatDeliveryDecision(turn, updates, agent, nil) != nil {
			t.Fatal("A new correction reused an old delivery answer")
		}
		file := workflowClone(turn)
		file["query"] = "Собери готовый файл"
		if q.chatDeliveryDecision(file, M{}, M{"understanding": M{"goal": file["query"]}}, nil) != nil {
			t.Fatal("A preview was treated as the requested final file")
		}
	})
}

func TestChatDeliveryCheckpointRecordsDeliveredSourcePages(t *testing.T) {
	s := testServer(t)
	source := chatContextFixture(t, s, "", "Исходное условие: 12 этапов, срок 8 дней.\nПереносы строк сохранены.", true)
	current := chatContextFixture(t, s, str(source, "session_id"), "Покажи результат прошлого задания", false)
	policyJob(t, s, func(q *request) {
		q.chatRememberTaskSelection(current, M{"continuation_request_id": source["id"]})
		q.workflowRun = M{"id": newID(), "object_type": "chat", "object_id": current["id"], "mode": "live"}
		page := q.chatReadMessage(current, M{"request_id": source["id"], "field": "query", "offset": 0, "limit": 16000})
		q.chatRecordContext(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatDeliveryCheck"}, M{
			"context_window": M{"context_tokens": 16384}, "user_request": current["query"], "request_source": chatMessageSource(current, "query"),
			"observations": []M{{"tool_id": "core.chat_context.read_message", "status": "COMPLETED", "server_read": true, "arguments": M{"request_id": source["id"], "field": "query", "offset": 0}, "result": page}},
		})
		if missing := q.chatMissingSources(current, M{}); len(missing) != 0 {
			t.Fatal("Delivery did not register pages actually supplied to its model", missing)
		}
	})
}
