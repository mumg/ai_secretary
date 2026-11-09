package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDynamicChatPlanRequiresExecutableAction(t *testing.T) {
	if _, err := parseLLMContent(`{"action":"plan","plan":["Read a synthetic object"]}`, "ChatToolDecision"); err == nil {
		t.Fatal("a plan without an executable action is still accepted")
	}
	if _, err := parseLLMContent(`{"action":"call","tool_id":"core.context.refresh","arguments":{}}`, "ChatToolStart"); err == nil {
		t.Fatal("first action can bypass model interpretation")
	}
	var schema M
	if err := json.Unmarshal(generationSchema("ChatToolDecision", M{"tools": []M{{"id": "core.tools.search"}}}), &schema); err != nil {
		t.Fatal(err)
	}
	if !workflowValidateSchema(schema, M{"action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "synthetic"}}) || workflowValidateSchema(schema, M{"action": "call", "tool_id": "invented.tool", "arguments": M{}}) {
		t.Fatal("generation schema does not restrict calls to the actual available tool identifiers")
	}
}

func TestDynamicChatModelDefinesGoalAndCriteriaAcrossRestart(t *testing.T) {
	for _, tc := range []struct{ query, goal, criterion, result string }{
		{"Прочитай название текущей задачи", "Сообщить название задачи", "Название получено из текущего объекта", "Synthetic title"},
		{"Прочитай описание текущей задачи", "Сообщить описание задачи", "Описание получено из текущего объекта", "Synthetic description"},
	} {
		t.Run(tc.goal, func(t *testing.T) {
			s := testServer(t)
			task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic title", "description": "Synthetic description"}, 201).(map[string]any))
			session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
			understanding := M{"goal": tc.goal, "completion_criteria": []string{tc.criterion}, "scope": []string{"Чтение текущего объекта"}}
			var calls atomic.Int64
			chatWorkflowModel(t, s, func(input M) any {
				n := calls.Add(1)
				if input["user_request"] != tc.query {
					t.Error("application rewrote the original request")
				}
				if n == 1 {
					if input["phase"] != "interpret" || len(obj(input, "understanding")) != 0 {
						t.Error("application supplied its own goal or completion criteria")
					}
					return M{"understanding": understanding, "plan": []string{"Прочитать актуальный объект", "Ответить пользователю"}, "current_step": "Прочитать объект", "action": "call", "tool_id": "core.context.refresh", "arguments": M{}}
				}
				steps := workflowRecords(obj(input, "execution_plan")["steps"])
				if input["phase"] != "execute" || hash(input["understanding"]) != hash(understanding) || len(steps) != 1 || steps[0]["title"] != "Прочитать объект" {
					t.Errorf("model-derived interpretation did not survive restart: phase=%v understanding=%v step=%v", input["phase"], input["understanding"], input["current_step"])
				}
				observations := workflowRecords(input["observations"])
				if len(observations) != 1 || !strings.Contains(string(workflowJSON(observations[0]["result"])), tc.result) {
					t.Error("completion has no real tool result")
				}
				return M{"action": "answer", "answer": tc.result, "completion": M{"status": "achieved", "basis": tc.criterion + ": " + tc.result}}
			})
			turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": tc.query}, 202).(map[string]any))
			s.processChat(context.Background())
			if calls.Load() != 1 {
				t.Fatal("first response did not start the first action immediately", calls.Load())
			}
			restarted := New(s.Pool, s.Config, s.Version)
			pumpToolWorkflow(t, restarted, 20)
			row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
			if row["status"] != "COMPLETED" || row["answer"] != tc.result || calls.Load() != 2 {
				t.Fatal("model-defined criteria did not lead to completion", row["status"], calls.Load())
			}
		})
	}
}

func TestDynamicChatRequiresModelCompletionAssessment(t *testing.T) {
	invalid := []string{
		`{"action":"call","arguments":{"query":"synthetic directory"}}`,
		`{"action":"call","tool_id":"core.tools.search"}`,
		`{"action":"call","tool_id":"","arguments":{}}`,
		`{"action":"answer","answer":"Premature completion"}`,
		`{"action":"call","tool_id":"core.tools.search","arguments":{"query":"synthetic"},"completion":{"status":"blocked","basis":"Not actually blocked"}}`,
	}
	for _, raw := range invalid {
		if _, err := parseLLMContent(raw, "ChatToolDecision"); err == nil {
			t.Fatalf("incomplete or contradictory action is accepted: %s", raw)
		}
	}
	for _, raw := range []string{
		`{"action":"call","tool_id":"core.tools.search","arguments":{"query":"synthetic directory"}}`,
		`{"action":"answer","answer":"Synthetic result","completion":{"status":"achieved","basis":"Actual tool result"}}`,
	} {
		if _, err := parseLLMContent(raw, "ChatToolDecision"); err != nil {
			t.Fatalf("valid action rejected: %v", err)
		}
	}
}

func TestDynamicChatCorrectionRevisesModelUnderstanding(t *testing.T) {
	s := testServer(t)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic title", "description": "Synthetic revised description"}, 201).(map[string]any))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	var revised atomic.Bool
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "execution_control") {
			return M{"action": "update", "reply": "Уточнение принято."}
		}
		switch input["phase"] {
		case "interpret":
			return M{"understanding": M{"goal": "Read title", "completion_criteria": []string{"Title reported"}, "scope": []string{"Read task"}}, "plan": []string{"Read title"}, "current_step": "Ask a synthetic question", "action": "call", "tool_id": "core.review", "arguments": M{"title": "Synthetic clarification", "answer_mode": "text"}}
		case "revise":
			if len(workflowRecords(input["user_updates"])) != 1 || obj(input, "understanding")["goal"] != "Read title" {
				t.Error("reinterpretation lacks correction or prior model understanding")
			}
			revised.Store(true)
			return M{"understanding": M{"goal": "Read description", "completion_criteria": []string{"Description reported"}, "scope": []string{"Read task"}}, "plan": []string{"Read description"}, "current_step": "Refresh object", "action": "call", "tool_id": "core.context.refresh", "arguments": M{}}
		default:
			if obj(input, "understanding")["goal"] != "Read description" {
				t.Error("execution uses obsolete model understanding")
			}
			return M{"action": "answer", "answer": "Synthetic revised description", "completion": M{"status": "achieved", "basis": "Description read from refreshed object"}}
		}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Прочитай название задачи"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 12)
	call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Прочитай описание вместо названия"}, 202)
	if !s.processChatControls(context.Background()) {
		t.Fatal("correction was not interpreted")
	}
	pumpToolWorkflow(t, s, 20)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || !revised.Load() || row["answer"] != "Synthetic revised description" {
		t.Fatal("correction did not revise model-defined criteria", row["status"], revised.Load())
	}
}

func TestDynamicChatChecksActionScopeWithoutOwnerRules(t *testing.T) {
	var sent, checks atomic.Int64
	s, _, _ := workflowMailTestSetup(t, "", []any{}, func(w http.ResponseWriter, r *http.Request) {
		sent.Add(1)
		w.WriteHeader(500)
	})
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if len(workflowRecords(input["observations"])) == 0 {
			return M{"understanding": M{"goal": "Explain the synthetic address", "completion_criteria": []string{"Explanation is provided"}, "scope": []string{"Explanation only"}}, "plan": []string{"Explain the address"}, "current_step": "Explain", "action": "call", "tool_id": "core.people.request", "arguments": M{"to": []string{"recipient@example.test"}, "subject": "Unrequested synthetic mail", "body": "Do not send", "deadline": time.Now().Add(time.Hour).Format(time.RFC3339)}}
		}
		return M{"action": "answer", "answer": "Это синтетический адрес. Сообщение не отправлено.", "completion": M{"status": "achieved", "basis": "Address explained without additional actions"}}
	}, nil, func(input M) any {
		checks.Add(1)
		if str(input, "owner_rules") != "" || !strings.Contains(str(input, "user_request"), "Объясни") {
			t.Error("scope check did not use the original request with empty owner rules")
		}
		// An explanation request grants no flag to send mail.
		return M{"faithful": true, "issues": []string{}, "permissions": []M{}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Объясни адрес recipient@example.test"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 20)
	s.dispatchWorkflowMail(context.Background())
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || checks.Load() < 1 || sent.Load() != 0 {
		t.Fatal("unrequested external action was not blocked", row["status"], checks.Load(), sent.Load())
	}
}
