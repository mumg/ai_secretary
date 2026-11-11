package server

import "testing"

func TestChatDeliveryCheckpointIgnoresReadsAndFailedEffects(t *testing.T) {
	s, plugin, _, turn := previewFixture(t)
	run := previewRun(t, s, turn, "core.chat_context.save", M{"title": "Учебный объект", "value": previewSpec()})
	checks := 0
	chatWorkflowModel(t, s, nil, nil, nil, nil, func(input M) any {
		checks++
		return M{"complete": false, "answer": "", "basis": "Результат ещё не получен", "remaining": "Выполни оставшееся действие"}
	})
	policyJob(t, s, func(q *request) {
		observations := []M{{"run_id": run, "tool_id": "core.chat_context.save", "status": "COMPLETED", "result": M{"revision": 1}, "execution": M{"request_id": turn["id"], "user_updates_revision": hash([]M{})}}}
		agent := M{"understanding": M{"goal": turn["query"]}}
		if q.chatDeliveryDecision(turn, M{}, agent, observations) != nil || checks != 1 {
			t.Fatal("The actual save did not receive its first completion check", checks)
		}
		observations = append(observations, M{"run_id": newID(), "tool_id": str(plugin, "id") + ":preview", "status": "FAILED", "error": "Synthetic input error"})
		if q.chatDeliveryDecision(turn, M{}, agent, observations) != nil || checks != 1 {
			t.Fatal("A failed action restarted completion without a new result", checks)
		}
		observations = append(observations, M{"run_id": newID(), "tool_id": "core.chat_context.read", "status": "COMPLETED", "result": M{"value": "Учебные данные"}})
		if q.chatDeliveryDecision(turn, M{}, agent, observations) != nil || checks != 1 || agent["delivery_remaining"] != "Выполни оставшееся действие" {
			t.Fatal("An ordinary read restarted completion or lost the remaining work", checks, agent)
		}
		observations = append(observations, M{"run_id": newID(), "tool_id": "core.chat_context.remember", "status": "COMPLETED", "result": M{"status": "saved"}})
		if q.chatDeliveryDecision(turn, M{}, agent, observations) != nil || checks != 2 {
			t.Fatal("A new verified write failed to invalidate the checkpoint", checks)
		}
		q.exec("UPDATE chat_context_items SET revision=revision+1 WHERE session_id=$1", turn["session_id"])
		if q.chatDeliveryDecision(turn, M{}, agent, observations) != nil || checks != 3 {
			t.Fatal("A newer working version failed to invalidate completion", checks)
		}
	})
}

func TestChatDeliveryCheckpointCompletesSavedEditWithoutPreview(t *testing.T) {
	s, _, session, turn := previewFixture(t)
	policySQL(t, s, "UPDATE chat_requests SET query='Измени название второй части без показа и файла' WHERE id=$1", turn["id"])
	saved := contextSave(t, s, turn, M{"title": "Учебный объект", "value": previewSpec()})
	checkpoints, reviews, assessments := 0, 0, 0
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if len(workflowRecords(input["observations"])) == 0 {
			return M{"action": "call", "tool_id": "core.chat_context.patch", "arguments": M{"id": saved["id"], "revision": 1, "operations": []M{{"op": "replace", "path": "/slides/1/title", "value": "Уточнённый раздел"}}}}
		}
		if !(input["pipeline_phase"] == "assessment") {
			t.Error("Open planner resumed after the requested edit was completed")
		}
		assessments++
		return M{"action": "answer", "answer": "Название изменено."}
	}, nil, nil, func(input M) any { reviews++; return M{"valid": true, "issues": []string{}} }, func(input M) any {
		checkpoints++
		changes := workflowRecords(input["confirmed_working_changes"])
		if len(workflowRecords(input["delivered_previews"])) != 0 || len(changes) != 1 || num(obj(changes[0], "result"), "revision") != 2 {
			t.Error("Checkpoint confused a save with a preview", input)
		}
		return M{"complete": true, "answer": "Название второй части изменено.", "basis": "Подтверждена версия 2 рабочего объекта.", "remaining": ""}
	})
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 25)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || checkpoints != 0 || assessments != 1 || reviews != 1 {
		t.Fatal("Saved edit did not complete through independent review", row["status"], checkpoints, reviews)
	}
	policyJob(t, s, func(q *request) {
		if num(q.chatContextRecord(str(saved, "id"), session, false), "revision") != 2 || num(q.one("SELECT count(*) n FROM chat_previews WHERE session_id=$1", session), "n") != 0 {
			t.Fatal("Completion repeated the edit or rendered unsolicited pages")
		}
		agent := obj(q.wfOne("SELECT output#>'{context,tool_agent}' AS agent FROM wf_runs WHERE object_id=$1 AND output#>'{context,tool_agent}' IS NOT NULL ORDER BY updated_at DESC LIMIT 1", turn["id"]), "agent")
		fresh := M{"user_updates": []M{{"text": "Теперь измени другую часть", "at": "2026-01-01T10:00:00Z"}}}
		if q.chatDeliveryDecision(turn, fresh, M{"understanding": agent["understanding"]}, workflowRecords(agent["observations"])) != nil || checkpoints != 0 {
			t.Fatal("A newer correction reused the old completion")
		}
	})
}

func TestChatDeliveryCheckpointEndsPreviewAndRetainsIndependentReview(t *testing.T) {
	for _, rejectFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "delivered", true: "review-rejects-description"}[rejectFirst], func(t *testing.T) {
			s, plugin, session, turn := previewFixture(t)
			saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": previewSpec()})
			checkpoints, reviews, assessments := 0, 0, 0
			chatWorkflowModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				if len(workflowRecords(input["observations"])) == 0 {
					return M{"action": "call", "tool_id": str(plugin, "id") + ":preview", "arguments": M{"context_id": saved["id"], "context_revision": 1, "page": 2}}
				}
				if !(input["pipeline_phase"] == "assessment") {
					t.Error("Open planner resumed after a complete public delivery")
				}
				assessments++
				return M{"action": "answer", "answer": "Показана только вторая страница, файл не собран."}
			}, nil, nil, func(input M) any {
				reviews++
				if rejectFirst && reviews == 1 {
					return M{"valid": false, "issues": []string{"Уточни, что показана только вторая страница."}}
				}
				return M{"valid": true, "issues": []string{}}
			}, func(input M) any {
				checkpoints++
				if len(workflowRecords(input["delivered_previews"])) != 1 || input["tools"] != nil {
					t.Error("Checkpoint lost the actual delivery or received action tools")
				}
				return M{"complete": true, "answer": "Страница показана. Какие правки нужны?", "basis": "Рендеринг запрошенной страницы завершён.", "remaining": ""}
			})
			s.processChat(t.Context())
			pumpToolWorkflow(t, s, 10)
			step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
			ragReaderInvoke(t, s, plugin, "workflow:component-complete", previewBody(step), 200)
			pumpToolWorkflow(t, s, 25)
			row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
			if row["status"] != "COMPLETED" || checkpoints != 0 || assessments != map[bool]int{false: 1, true: 2}[rejectFirst] || reviews != map[bool]int{false: 1, true: 2}[rejectFirst] {
				t.Fatal("Delivery did not complete through the independent review", row["status"], checkpoints, reviews)
			}
			previewGet(t, s, session)
			policyJob(t, s, func(q *request) {
				if num(q.one("SELECT revision FROM chat_context_items WHERE id=$1", saved["id"]), "revision") != 1 || num(q.one("SELECT count(*) n FROM plugin_files WHERE filename='overview.pptx'"), "n") != 0 {
					t.Fatal("Completion mutated the shown draft or assembled a file")
				}
			})
		})
	}
}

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
