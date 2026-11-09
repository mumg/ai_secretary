package server

import "testing"

func TestChatProgramNamedStepResultSurvivesRestart(t *testing.T) {
	s := testServer(t)
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			return M{"action": "answer", "answer": "Учебные данные обработаны.", "completion": M{"status": "achieved", "basis": "Prior step facts consumed"}}
		}
		p := syntheticChatProgram()
		if str(obj(input, "execution_step"), "id") == "consume" {
			p["program"] = `const ref=input.artifacts.research;assert(ref,"named research reference");const data=await tools.call("core.chat_context.read",{id:ref.id,revision:ref.revision,path:ref.path,full:true},{step_id:"read"});assert(data.value.marker==="synthetic-facts","complete facts");return {model_output:{summary:"Consumed prior facts"}};`
			p["declarations"] = []M{{"step_id": "read", "tool_id": "core.chat_context.read", "max_calls": 1, "side_effects": false, "require_review": false, "expected_result": "Prior facts"}}
			p["assertions"] = []string{`data.value.marker==="synthetic-facts"`}
			return p
		}
		p["execution_plan"] = []M{{"id": "research", "title": "Research", "expected_result": "Facts saved"}, {"id": "consume", "title": "Consume facts", "expected_result": "Prior facts read"}}
		p["execution_step_id"] = "research"
		p["program"] = `const result=await tools.call("core.application.capabilities",{section:"plugins",limit:20});return {model_output:{facts:{marker:"synthetic-facts"}}};`
		return p
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай и обработай учебные данные"}, 202).(map[string]any))
	s.processChat(t.Context())
	complete := false
	for i := 0; i < 40 && !complete; i++ {
		pumpToolWorkflow(t, s, 1)
		policyJob(t, s, func(q *request) {
			complete = num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='execution_step_completed'`, turn["id"]), "n") > 0
		})
	}
	if !complete {
		t.Fatal("first step did not complete")
	}
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 60)
	row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" {
		t.Fatal("named facts lost across restart", row["status"], row["error"])
	}
}
