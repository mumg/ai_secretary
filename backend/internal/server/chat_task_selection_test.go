package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatIntentWireUsesServerScopedTaskCandidates(t *testing.T) {
	for _, provider := range []string{"openai_compatible", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			s := testServer(t)
			prior := chatContextFixture(t, s, "", "Подготовь учебный документ.", true)
			foreign := chatContextFixture(t, s, "", "FOREIGN-CONTEXT-731", true)
			current := chatContextFixture(t, s, str(prior, "session_id"), "Почему четвёртая страница пока пустая? Только объясни.", false)
			seen := false
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					writeJSON(w, 200, M{"data": []M{{"id": "synthetic-task-selector"}}})
					return
				}
				var body M
				check(json.NewDecoder(r.Body).Decode(&body))
				wire := obj(obj(body, "response_format"), "json_schema")
				wire = obj(wire, "schema")
				if provider == "ollama" {
					wire = obj(body, "format")
				}
				var input M
				for _, message := range workflowRecords(body["messages"]) {
					if message["role"] == "user" {
						check(json.Unmarshal([]byte(str(message, "content")), &input))
					}
				}
				tasks := workflowRecords(input["previous_tasks"])
				if len(tasks) != 1 || !strings.HasPrefix(str(tasks[0], "request_id"), "ref_") || !strings.Contains(str(tasks[0], "goal"), "учебный документ") {
					t.Error("Caller-supplied candidates replaced scoped model references", tasks)
				}
				parent := str(tasks[0], "request_id")
				property := obj(obj(wire, "properties"), "continuation_request_id")
				if len(property["enum"].([]any)) != 2 {
					t.Error("Wire did not receive the server-scoped candidates", property)
				}
				for _, tc := range []struct {
					parent any
					valid  bool
				}{{nil, true}, {parent, true}, {prior["id"], false}, {foreign["id"], false}, {current["id"], false}, {newID(), false}, {"ref_unknown", false}} {
					if workflowValidateSchema(wire, M{"category": "tools", "continuation_request_id": tc.parent}) != tc.valid {
						t.Error("Invalid continuation wire constraint", tc, property)
					}
				}
				seen = true
				content := string(workflowJSON(M{"category": "tools", "continuation_request_id": parent}))
				if provider == "ollama" {
					writeJSON(w, 200, M{"message": M{"content": content}, "done": true})
				} else {
					writeJSON(w, 200, M{"choices": []M{{"message": M{"content": content}, "finish_reason": "stop"}}})
				}
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": provider, "base_url": upstream.URL, "model": "synthetic-task-selector"}}}, 200)
			policyJob(t, s, func(q *request) {
				q.workflowRun = M{"object_type": "chat", "object_id": current["id"], "mode": "live"}
				answer, err := q.analysisValue(AnalysisRequest{Purpose: "chat_intent", Schema: "ChatIntent", Prompt: chatIntentPrompt, Input: M{"classification_only": true, "user_request": current["query"], "previous_tasks": []M{{"request_id": foreign["id"]}}}})
				if err != nil || answer["continuation_request_id"] != prior["id"] || !seen {
					t.Fatal("Scoped classification failed", answer, err, seen)
				}
			})
		})
	}
}

func TestChatInvalidTaskSelectionKeepsCurrentMessageAndIsolation(t *testing.T) {
	s := testServer(t)
	prior := chatContextFixture(t, s, "", "Сохрани учебный документ с четырьмя страницами.", true)
	foreign := chatContextFixture(t, s, "", "FOREIGN-SECRET-842", true)
	reset := chatContextFixture(t, s, str(prior, "session_id"), "Сброшенное поручение.", true)
	policySQL(t, s, "UPDATE chat_requests SET context_valid=false WHERE id=$1", reset["id"])
	for _, invalid := range []string{str(foreign, "id"), str(reset, "id"), newID(), "not-a-request-id"} {
		current := chatContextFixture(t, s, str(prior, "session_id"), "Поясни, почему страница пока пустая. Ничего не меняй.", false)
		policyJob(t, s, func(q *request) {
			q.chatRememberTaskSelection(current, M{"continuation_request_id": invalid})
			task := q.one("SELECT parent_request_id,inherited_goal FROM chat_task_states WHERE request_id=$1", current["id"])
			if task["parent_request_id"] != nil || str(task, "inherited_goal") != "" {
				t.Fatal("Invalid model reference inherited a goal", task)
			}
			if q.get("chat_requests", current["id"])["query"] != current["query"] || strings.Contains(string(workflowJSON(q.chatTaskSnapshot(current))), "FOREIGN-SECRET") {
				t.Fatal("Fallback rewrote the request or leaked another conversation")
			}
			activity := q.one("SELECT details FROM chat_activity WHERE request_id=$1 AND kind='task_context'", current["id"])
			if str(obj(activity, "details"), "selection_status") != "invalid_reference_ignored" {
				t.Fatal("Rejected model selection was not recorded", activity)
			}
		})
	}
	valid := chatContextFixture(t, s, str(prior, "session_id"), "Продолжи исходное поручение.", false)
	policyJob(t, s, func(q *request) {
		q.chatRememberTaskSelection(valid, M{"continuation_request_id": prior["id"]})
		task := q.one("SELECT parent_request_id,inherited_goal FROM chat_task_states WHERE request_id=$1", valid["id"])
		if task["parent_request_id"] != prior["id"] || task["inherited_goal"] != prior["query"] {
			t.Fatal("Valid continuation no longer inherits its source", task)
		}
	})
}

func TestChatClarificationSurvivesInventedContinuation(t *testing.T) {
	s := testServer(t)
	prior := chatContextFixture(t, s, "", "Сохрани учебный документ.", true)
	foreign := chatContextFixture(t, s, "", "FOREIGN-CONTEXT-731", true)
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			// Simulate a provider ignoring the enum. The host must still recover.
			return M{"category": "tools", "continuation_request_id": foreign["id"]}
		}
		return M{"action": "answer", "answer": "Страница пока не оформлена; исходное содержание сохранено отдельно."}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": prior["session_id"], "query": "Поясни, почему страница пустая. Ничего не меняй."}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 25)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || !strings.Contains(str(row, "answer"), "пока не оформлена") {
		t.Fatal("Ordinary clarification still failed on an invalid model reference", row["status"], row["error"])
	}
}
