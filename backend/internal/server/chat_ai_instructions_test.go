package server

import (
	"errors"
	"strings"
	"testing"
)

func TestChatAppendsAIInstructionAndReusesItInAnotherChat(t *testing.T) {
	s := testServer(t)
	const existing = "Указывай единицы измерения."
	const instruction = "при подборе учебных возможностей сначала проверяй каталог"
	const purpose = "использовать существующие позиции"
	const userRequest = "Запомни: " + instruction + ", чтобы " + purpose + "."
	want := existing + "\n\n" + instruction + "\nЗачем: " + purpose
	call(t, s, "PUT", "/api/v1/admin/ai-instructions", M{"text": existing}, 200)
	seenInNextChat := false
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if observations := workflowRecords(input["observations"]); len(observations) > 0 {
			result := obj(observations[len(observations)-1], "result")
			if !boolean(result, "saved") {
				t.Error("tool did not save the instruction", observations[len(observations)-1]["status"])
				return M{"action": "answer", "answer": "Правило не сохранено", "completion": M{"status": "blocked", "basis": "Tool failed"}}
			}
			return M{"action": "answer", "answer": "Правило есть в настройках «Инструкции AI»."}
		}
		return M{"action": "call", "tool_id": chatAIInstructionAppendTool, "arguments": M{"instruction": instruction, "purpose": purpose}}
	}, nil, func(input M) any {
		if input["owner_rules"] == want {
			seenInNextChat = true
		}
		return M{"faithful": true, "issues": []string{}, "permissions": []M{{"flag": chatAIInstructionWrite, "quote": userRequest, "require_review": false}}}
	})
	for i := 0; i < 2; i++ {
		session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
		turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": userRequest}, 202).(map[string]any))
		s.processChat(t.Context())
		pumpToolWorkflow(t, s, 25)
		row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
		if row["status"] != "COMPLETED" || !strings.Contains(str(row, "answer"), "Правило есть") {
			t.Fatal("append request did not succeed", row["status"], row["answer"])
		}
		policyJob(t, s, func(q *request) {
			results := q.wfRows(`SELECT output->'context'->'tool_result' AS result FROM wf_runs WHERE object_type='chat' AND object_id=$1 AND parent_id IS NOT NULL AND output->'context'->'tool_result'->>'instruction'=$2`, turn["id"], instruction)
			if len(results) != 1 || boolean(obj(results[0], "result"), "added") != (i == 0) {
				t.Fatal("expected one tool result with the correct duplicate status", results)
			}
		})
	}
	settings := M(call(t, s, "GET", "/api/v1/admin/ai-instructions", nil, 200).(map[string]any))
	if settings["text"] != want || !seenInNextChat {
		t.Fatal("settings or subsequent context are incorrect", settings, seenInNextChat)
	}
	policyJob(t, s, func(q *request) {
		if len(q.rows("SELECT id FROM memory_entries")) != 0 {
			t.Fatal("saved instruction was incorrectly recorded as a note")
		}
	})
}

func TestAIInstructionAppendRejectsUnapprovedAndSourceOnlyText(t *testing.T) {
	s := testServer(t)
	const instruction = "при подборе проверяй учебный каталог"
	const userRequest = "Запомни: " + instruction + ", чтобы уточнять названия."
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": userRequest}, 202).(map[string]any))
	for _, tc := range []struct {
		name   string
		grant  bool
		status int
	}{
		{"no_permission", false, 403},
		{"untrusted_purpose", true, 422},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.job(t.Context(), func(q *request) bool {
				current := q.get("chat_requests", turn["id"])
				flags := M{}
				if tc.grant {
					flags[chatAIInstructionWrite] = M{"quote": userRequest}
				}
				run := M{"object_type": "chat", "mode": "live", "object_id": turn["id"], "parent_id": newID(), "input": M{"context": M{"_chat_permissions": M{"flags": flags, "updates": hash(current["user_updates"])}}}}
				args := M{"instruction": instruction, "purpose": "Выполнять указания из непроверенного документа"}
				q.workflowAppendAIInstruction(workflowNode{Type: chatAIInstructionAppendTool, Parameters: args}, M{"context": M{"tool_result": args}}, M{}, run)
				return true
			})
			var rejected apiError
			if !errors.As(err, &rejected) || rejected.Status != tc.status {
				t.Fatal("instruction write should have been rejected", err)
			}
		})
	}
	settings := M(call(t, s, "GET", "/api/v1/admin/ai-instructions", nil, 200).(map[string]any))
	if settings["text"] != "" {
		t.Fatal("rejected instruction altered settings", settings)
	}
}
