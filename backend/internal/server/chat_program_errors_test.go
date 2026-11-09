package server

import (
	"strings"
	"testing"
)

func TestChatProgramCorrectionRetainsActionableToolError(t *testing.T) {
	diagnostic := strings.Repeat("Synthetic renderer diagnostic. ", 9) + "/slides/2/blocks/5: use h >= 0.93 in; preserve minimum 18pt"
	entry := M{"status": "FAILED", "error": []M{{"error": diagnostic}}, "arguments": M{"text": "SYNTHETIC_PRIVATE_SOURCE"}, "result": M{"text": "SYNTHETIC_PRIVATE_RESULT"}, "artifact": M{"id": "synthetic-reader"}}
	p := M{"error": M{"class": "tool", "message": "Ошибка вызова инструмента", "details": M{"tool_id": "synthetic:preview", "fingerprint": "first", "entry": entry}}, "queue": []M{{"key": "first", "tool_id": "synthetic:preview"}, {"key": "second", "tool_id": "synthetic:preview"}}, "ledger": M{"first": entry, "second": M{"status": "FAILED", "error": []M{{"error": "/slides/3/blocks/1: enlarge w to 5.1"}}}}}
	feedback := chatProgramCorrectionError(p)
	failures := workflowRecords(feedback["tool_failures"])
	if len(failures) != 2 || stringsArray(failures[0]["messages"])[0] != diagnostic || obj(failures[0], "artifact")["id"] != "synthetic-reader" {
		t.Fatal("repair instruction tail or sibling error lost", feedback)
	}
	encoded := string(workflowJSON(feedback))
	if strings.Contains(encoded, "SYNTHETIC_PRIVATE") || strings.Contains(encoded, "arguments") || strings.Contains(encoded, "\"result\"") {
		t.Fatal("body was copied instead of technical feedback")
	}
}

func TestChatSchemaDiagnosticSelectsActualBlockType(t *testing.T) {
	schema := toolObject(M{"blocks": M{"type": "array", "items": M{"anyOf": []M{
		toolObject(M{"type": M{"const": "text"}, "text": M{"type": "string"}}, "type", "text"),
		toolObject(M{"type": M{"const": "image"}, "file_id": M{"type": "string"}}, "type", "file_id"),
		toolObject(M{"type": M{"const": "bullets"}, "items": M{"type": "array"}}, "type", "items"),
	}}}}, "blocks")
	problem := workflowSchemaProblem(schema, M{"blocks": []M{{"type": "text", "text": "SYNTHETIC_PRIVATE_SOURCE", "color": "FF0000"}}})
	if !strings.Contains(problem, "color") || !strings.Contains(problem, "/blocks/0") || !strings.Contains(problem, "not allowed") || !strings.Contains(problem, `type="text"`) {
		t.Fatal("missing actionable schema error", problem)
	}
	for _, irrelevant := range []string{"file_id", "items", "bullets", "SYNTHETIC_PRIVATE_SOURCE", "&{"} {
		if strings.Contains(problem, irrelevant) {
			t.Fatal("unrelated union branch or source value leaked", problem)
		}
	}
}

func TestChatProgramRepairsToolInputWithoutUserHints(t *testing.T) {
	s := testServer(t)
	plans := 0
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			return M{"action": "answer", "answer": "Учебное состояние сохранено, каталог прочитан.", "completion": M{"status": "achieved", "basis": "Actual saved record and catalog"}}
		}
		plans++
		if len(workflowRecords(input["user_updates"])) != 0 {
			t.Fatal("autonomous scenario received operator hints")
		}
		extra := ",unexpected:true"
		if plans > 1 {
			feedback := string(workflowJSON(input["program_error"]))
			if !strings.Contains(feedback, "unexpected") || str(obj(input, "execution_step"), "id") != "synthetic_batch" {
				t.Error("tool failure did not carry the actionable cause and current step", feedback)
			}
			previous := obj(input, "previous_program")
			if !strings.Contains(str(previous, "program"), "unexpected:true") || len(stringsArray(previous["assertions"])) == 0 || num(previous, "call_budget") != 2 {
				t.Error("runtime repair lost the previous source, assertions or budget")
			}
			extra = ""
		}
		p := syntheticChatProgram()
		p["understanding"] = M{"goal": "Сохранить учебное состояние и прочитать каталог", "completion_criteria": []string{"Одна запись сохранена, каталог прочитан"}, "scope": []string{"Рабочая память и чтение каталога"}}
		p["program"] = `const saved=await tools.call("core.chat_context.save",{title:"Synthetic autonomous state",value:{stable:true}},{step_id:"save"});const result=await tools.call("core.application.capabilities",{section:"plugins",limit:20` + extra + `},{step_id:"read"});return {model_output:{saved_id:saved.id,count:result.items.length}};`
		p["declarations"] = []M{
			{"step_id": "save", "tool_id": "core.chat_context.save", "side_effects": true, "expected_result": "One saved record", "max_calls": 1, "require_review": false},
			{"step_id": "read", "tool_id": "core.application.capabilities", "side_effects": false, "expected_result": "Actual catalog", "max_calls": 1, "require_review": false},
		}
		p["call_budget"] = 2
		return p
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Сохрани учебное состояние и прочитай каталог возможностей"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 100)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || plans != 2 {
		t.Fatal("tool error was not repaired autonomously", row["status"], row["error"], plans)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_context_items WHERE session_id=$1 AND title='Synthetic autonomous state'`, turn["session_id"]), "n") != 1 {
			t.Fatal("successful save was repeated during recovery")
		}
		if num(q.one(`SELECT jsonb_array_length(user_updates) n FROM chat_requests WHERE id=$1`, turn["id"]), "n") != 0 {
			t.Fatal("recovery manufactured a user clarification")
		}
	})
}
