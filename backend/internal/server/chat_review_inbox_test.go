package server

import "testing"

func TestChatReviewsStayInChat(t *testing.T) {
	for _, mode := range []string{"confirmation", "single", "gate"} {
		t.Run(mode, func(t *testing.T) {
			s := testServer(t)
			chatWorkflowModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				if boolean(input, "execution_control") {
					review := workflowRecords(input["reviews"])[0]
					decision := M{"action": "review", "review_id": review["id"], "revision": review["revision"], "status": "APPROVED", "reply": "Учебное предложение подтверждено."}
					if mode == "single" {
						decision["selected_ids"] = []string{"one"}
					}
					return decision
				}
				if len(workflowRecords(input["observations"])) > 0 {
					return M{"action": "answer", "answer": "Учебное действие завершено."}
				}
				if mode == "gate" {
					return M{"action": "call", "tool_id": "core.create_task", "arguments": M{"title": "Учебная задача после согласия"}, "require_review": true}
				}
				args := M{"title": "Учебный вопрос", "answer_mode": mode, "proposal": syntheticReviewProposal()}
				if mode == "single" {
					args["options"] = []M{{"id": "one", "label": "Учебный вариант", "value": "one"}}
				}
				return M{"action": "call", "tool_id": "core.review", "arguments": args}
			}, nil, func(input M) any {
				return M{"faithful": true, "issues": []string{}, "permissions": []M{{"flag": "task_write", "quote": input["user_request"], "require_review": true}}}
			})
			session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
			query := "Подготовь учебное действие и дождись моего ответа"
			if mode == "gate" {
				query = "Создай учебную задачу после моего подтверждения"
			}
			turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": query}, 202).(map[string]any))
			s.processChat(t.Context())
			pumpToolWorkflow(t, s, 20)
			// Existing pending questions must stay out of the inbox after restart too.
			restarted := New(s.Pool, s.Config, s.Version)
			inbox := M(call(t, restarted, "GET", "/api/v1/review", nil, 200).(map[string]any))
			counts := M(call(t, restarted, "GET", "/api/v1/ui/new-counts", nil, 200).(map[string]any))
			if len(workflowRecords(inbox["items"])) != 0 || num(counts, "review") != 0 {
				t.Fatal("chat question leaked into the review inbox or its badge", inbox, counts)
			}
			progress := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id")+"/execution", nil, 200).(map[string]any))
			if len(workflowRecords(progress["reviews"])) != 1 {
				t.Fatal("hiding the inbox entry removed the pending chat question")
			}
			ordinary := M(call(t, restarted, "POST", "/api/v1/review", M{"category": "other", "title": "Самостоятельная учебная рецензия"}, 201).(map[string]any))
			inbox = M(call(t, restarted, "GET", "/api/v1/review?limit=1", nil, 200).(map[string]any))
			counts = M(call(t, restarted, "GET", "/api/v1/ui/new-counts", nil, 200).(map[string]any))
			items := workflowRecords(inbox["items"])
			if len(items) != 1 || items[0]["id"] != ordinary["id"] || boolean(inbox, "has_more") || num(counts, "review") != 1 {
				t.Fatal("chat question affected ordinary review pagination or count", inbox, counts)
			}
			call(t, restarted, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Подтверждаю учебное предложение"}, 202)
			if !restarted.processChatControls(t.Context()) {
				t.Fatal("chat reply was not handled")
			}
			pumpToolWorkflow(t, restarted, 20)
			row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
			if row["status"] != "COMPLETED" {
				t.Fatal("chat approval did not continue processing", row["status"], row["error"])
			}
		})
	}
}
