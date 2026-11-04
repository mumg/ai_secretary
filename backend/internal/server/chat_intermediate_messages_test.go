package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestChatInterruptedPublicMessagesStayInHistory(t *testing.T) {
	s := testServer(t)
	wanted := []string{"Ищу учебные материалы.", "Проверяю учебные варианты."}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		messages := workflowRecords(body["messages"])
		prefix := regexp.MustCompile(`(?m)^(---------------[0-9a-f]{32}-)MESSAGE$`).FindStringSubmatch(str(messages[0], "content"))
		if len(prefix) != 2 {
			t.Error("missing section framing")
			w.WriteHeader(400)
			return
		}
		content := prefix[1] + "INTENT\n" + `{"category":"tools","continuation_request_id":null}` + "\n" + prefix[1] + "MESSAGE\n" + wanted[0] + "\n" + prefix[1] + "MESSAGE\n" + wanted[1]
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"reasoning_content": "Private synthetic reasoning", "content": content}}}}))
		// Disconnect after showing public text, without END or a finish marker.
	}))
	t.Cleanup(model.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-interrupted-messages", "context_length": 32768}}}, 200)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Проверь учебные материалы"}, 202).(map[string]any))
	_, err := s.job(t.Context(), func(q *request) bool {
		q.workflowRun = M{"id": newID(), "mode": "live", "object_type": "chat", "object_id": row["id"]}
		live := &chatLiveWriter{server: s, ctx: q.Context, id: row["id"]}
		q.chatManageWorkflow(row, live.publish)
		return true
	})
	if err == nil {
		t.Fatal("interrupted generation was accepted as a completed response")
	}
	policyJob(t, s, func(q *request) {
		(&chatLiveWriter{server: s, ctx: q.Context, id: row["id"]}).publish(chatUpdate{Stage: "failed", Message: "Ошибка учебного потока"})
		q.exec(`UPDATE chat_requests SET status='FAILED',error='Ошибка учебного потока' WHERE id=$1`, row["id"])
	})
	restarted := New(s.Pool, s.Config, s.Version)
	result := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(row, "id"), nil, 200).(map[string]any))
	messages := workflowRecords(result["messages"])
	if len(messages) != len(wanted) {
		t.Fatalf("public text disappeared after error and restart: %v", messages)
	}
	for i, text := range wanted {
		if messages[i]["role"] != "assistant" || messages[i]["content"] != text {
			t.Fatal("public message changed or internal text leaked", messages[i])
		}
	}
}

func TestChatIntermediateActionsAppendWithoutInternalDetails(t *testing.T) {
	s := testServer(t)
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Проверь учебную задачу"}, 202).(map[string]any))
	policyJob(t, s, func(q *request) {
		q.chatActivity(row["id"], "step-1", "decision", "Ищу учебный документ.", M{})
		q.chatActivity(row["id"], "call-1", "tool", "Учебный поиск", M{"arguments": M{"hidden": "synthetic-private-value"}})
		q.chatActivity(row["id"], "result-1", "result", "Учебный поиск", M{"state": "COMPLETED", "result": M{"hidden": "synthetic-private-value"}})
		q.chatActivity(row["id"], "step-2", "decision", "Проверяю найденные сведения.", M{})
		q.chatActivity(row["id"], "step-2", "decision", "Проверяю найденные сведения.", M{})
		q.chatActivity(row["id"], "internal", "interpretation", "INTERNAL", M{"secret": "synthetic-private-value"})
		q.exec(`UPDATE chat_requests SET status='COMPLETED',answer='Учебная проверка завершена' WHERE id=$1`, row["id"])
	})
	restarted := New(s.Pool, s.Config, s.Version)
	result := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(row, "id"), nil, 200).(map[string]any))
	wanted := []string{"Ищу учебный документ.", "Выполняю: Учебный поиск", "Получен результат: Учебный поиск", "Проверяю найденные сведения."}
	messages := workflowRecords(result["messages"])
	if len(messages) != len(wanted) {
		t.Fatalf("missing or duplicated intermediate messages: %v", messages)
	}
	for i, text := range wanted {
		if messages[i]["content"] != text || messages[i]["role"] != "assistant" {
			t.Fatal("intermediate message order changed", messages)
		}
		if !boolean(messages[i], "is_operation") {
			t.Fatal("operation was not marked for the compact status view")
		}
	}
	policyJob(t, restarted, func(q *request) {
		internal := q.chatDialogue(row["id"])
		for _, message := range internal {
			if _, exists := message["is_operation"]; exists {
				t.Fatal("display metadata changed the model dialogue")
			}
		}
	})
	if serialized := string(workflowJSON(messages)); strings.Contains(serialized, "synthetic-private-value") || strings.Contains(serialized, "INTERNAL") {
		t.Fatal("internal activity was exposed as public messages")
	}
}

func TestChatPublicPlannerProgressSurvivesFailedDecision(t *testing.T) {
	s := testServer(t)
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		return `{"current_step":"Проверяю учебный документ.","arguments":{"hidden":"INTERNAL"},"summary":"Сопоставляю учебные варианты.",`
	})
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Проверь учебный документ"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 4)
	restarted := New(s.Pool, s.Config, s.Version)
	result := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(row, "id"), nil, 200).(map[string]any))
	visible := string(workflowJSON(result["messages"]))
	if !strings.Contains(visible, "Проверяю учебный документ.") || !strings.Contains(visible, "Сопоставляю учебные варианты.") || strings.Contains(visible, "INTERNAL") {
		t.Fatal("public planner progress disappeared with the failed decision or leaked tool input", visible)
	}
	if result["status"] == "COMPLETED" {
		t.Fatal("provisional progress was treated as a valid final answer")
	}
}
