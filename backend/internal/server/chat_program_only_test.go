package server

import (
	"encoding/json"
	"testing"
)

func TestChatProgramCannotBeDisabledByLegacyEnvironment(t *testing.T) {
	for _, legacy := range []string{"", "off", "read", "full", "stepwise"} {
		t.Run("legacy="+legacy, func(t *testing.T) {
			t.Setenv("AI_CHAT_PROGRAM_MODE", legacy)
			for _, inProgress := range []bool{false, true} {
				var schema M
				input := M{"program_in_progress": inProgress, "tools": []M{{"id": "core.application.capabilities"}}}
				if inProgress {
					input["execution_plan"] = syntheticChatExecutionState()
				}
				check(json.Unmarshal(generationSchema("ChatProgramPlan", input), &schema))
				for _, branch := range workflowRecords(schema["anyOf"]) {
					action := str(obj(obj(branch, "properties"), "action"), "const")
					if action != "program" && action != "prepare_skills" && action != "prepare_context" && action != "plan" && (action != "answer" || inProgress) {
						t.Fatal("legacy setting enabled a non-program action", action)
					}
				}
			}
			if _, err := parseLLMContent(`{"action":"call","tool_id":"core.application.capabilities","arguments":{}}`, "ChatProgramPlan"); err == nil {
				t.Fatal("wire contract accepts direct tool calls")
			}
			s := testServer(t)
			plans, finals := 0, 0
			chatWorkflowProgramModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				if boolean(input, "program_verified") {
					finals++
					return M{"action": "answer", "answer": "Каталог прочитан.", "completion": M{"status": "achieved", "basis": "Program executed"}}
				}
				plans++
				if input["program_mode"] != "program" {
					t.Error("runtime selected an alternative executor", input["program_mode"])
				}
				return syntheticChatProgram()
			})
			turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай каталог через core.application.capabilities"}, 202).(map[string]any))
			s.processChat(t.Context())
			pumpToolWorkflow(t, s, 50)
			row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
			if row["status"] != "COMPLETED" || plans != 1 || finals != 1 {
				t.Fatal("program was not the default execution path", row["status"], row["error"], plans, finals)
			}
		})
	}
}

func TestChatProgramPauseNeverEnablesStepwiseFallback(t *testing.T) {
	t.Setenv("AI_CHAT_PROGRAM_MODE", "off")
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебное поручение", false)
	policyJob(t, s, func(q *request) {
		p := M{"ledger": M{"synthetic": M{"status": "COMPLETED"}}}
		agent := M{"program": p, "program_in_progress": true}
		q.chatProgramPause(agent, original, "Synthetic correction limit")
		if hash(agent["program"]) != hash(p) || !boolean(agent, "program_in_progress") {
			t.Fatal("pause discarded the program and reopened direct actions")
		}
		if q.one(`SELECT control_state FROM chat_requests WHERE id=$1`, original["id"])["control_state"] != "PAUSED" {
			t.Fatal("program did not pause")
		}
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='program_fallback'`, original["id"]), "n") != 0 {
			t.Fatal("fallback was emitted")
		}
	})
}
