package server

import "testing"

func TestChatProgramInfersSessionMemoryCalls(t *testing.T) {
	s := testServer(t)
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			return M{"action": "answer", "answer": "Учебные данные сохранены.", "completion": M{"status": "achieved", "basis": "Actual catalog saved"}}
		}
		p := syntheticChatProgram()
		p["program"] = `const result=await tools.call("core.application.capabilities",{section:"plugins",limit:20},{step_id:"read"});const saved=await tools.call("core.chat_context.save",{title:"Synthetic facts",value:{count:result.items.length}},{step_id:"save_facts"});return {model_output:{id:saved.id}};`
		return p
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай и сохрани учебный каталог"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 60)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" {
		t.Fatal("memory bookkeeping aborted program", row["status"], row["error"])
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 2 {
			t.Fatal("memory call bypassed or repeated execution")
		}
	})
}

func TestChatProgramMemoryInferenceDoesNotGrantExternalTools(t *testing.T) {
	p := syntheticChatProgram()
	p["program"] = `await tools.call("synthetic.external",{}, {step_id:"write"});return {};`
	out := chatProgramMemoryDeclarations(p, []M{{"id": "synthetic.external"}})
	if len(workflowRecords(out["declarations"])) != len(workflowRecords(p["declarations"])) {
		t.Fatal("external declaration inferred")
	}
}
