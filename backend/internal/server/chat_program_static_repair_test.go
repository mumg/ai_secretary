package server

import (
	"fmt"
	"strings"
	"testing"
)

func syntheticStaticRejectedProgram(syntax bool) M {
	p := syntheticChatProgram()
	if syntax {
		p["program"] = `const result=await tools.parallel([{tool:"core.application.capabilities",arguments:{section:"plugins",limit:20},options:{step_id:"read"}}}]);return result;`
		return p
	}
	d := workflowRecords(p["declarations"])[0]
	p["declarations"] = []M{d, workflowClone(d)}
	p["call_budget"] = 2
	return p
}

func TestChatProgramStaticRejectionKeepsRepairSource(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Прочитай учебный каталог", false)
	policyJob(t, s, func(q *request) {
		agent := M{"execution_plan": syntheticChatExecutionState(), "program_artifacts": M{"source": M{"id": newID()}}, "program_ledger": M{"saved": M{"status": "COMPLETED"}}}
		before := hash(pick(agent, "execution_plan", "program_artifacts", "program_ledger"))
		p := syntheticStaticRejectedProgram(false)
		problem := chatProgramValidation(p, q.toolCatalog())
		for _, expected := range []string{"declarations[1]", "read", "duplicated", "tools.parallel"} {
			if !strings.Contains(problem, expected) {
				t.Fatal("duplicate declaration diagnostic is not actionable", problem)
			}
		}
		q.chatProgramRecordStaticRejection(p, agent, original, problem)
		feedback := obj(agent, "decision_error")
		ref := obj(feedback, "source_artifact")
		if str(feedback, "class") != "static_program" || str(feedback, "message") != problem || !validUUID(str(ref, "id")) {
			t.Fatal("static rejection lost structured feedback or its source")
		}
		if hash(obj(feedback, "previous_response")) != hash(p) {
			t.Fatal("repair did not receive the rejected answer with source and declarations")
		}
		saved := obj(q.chatContextRecord(str(ref, "id"), q.previewSession(original), false), "value")
		if str(obj(saved, "decision"), "program") != str(p, "program") || feedback["program"] != nil || hash(pick(agent, "execution_plan", "program_artifacts", "program_ledger")) != before {
			t.Fatal("rejection changed prior work or lost the exact source")
		}
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, original["id"]), "n") != 0 {
			t.Fatal("rejected program executed tools")
		}
	})
}

func TestChatProgramStaticRepairSurvivesTwoDifferentErrors(t *testing.T) {
	s := testServer(t)
	plans := 0
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			return M{"action": "answer", "answer": "Учебный каталог прочитан.", "completion": M{"status": "achieved", "basis": "Actual tool completed"}}
		}
		plans++
		if plans > 1 {
			feedback := obj(input, "decision_error")
			if !validUUID(str(obj(feedback, "source_artifact"), "id")) || str(feedback, "class") != "static_program" || str(obj(input, "execution_step"), "id") != "synthetic_batch" {
				t.Error("repair lost the rejected source or accepted step")
			}
			previous := obj(feedback, "previous_response")
			if str(previous, "program") != str(syntheticStaticRejectedProgram(plans == 3), "program") || len(workflowRecords(previous["declarations"])) == 0 {
				t.Error("repair did not receive the exact previous program and declarations")
			}
			if plans == 2 && !strings.Contains(str(feedback, "message"), "duplicated") || plans == 3 && !strings.Contains(str(feedback, "message"), "Unexpected token") {
				t.Error("model did not receive the current error", feedback)
			}
		}
		if plans <= 2 {
			return syntheticStaticRejectedProgram(plans == 2)
		}
		return syntheticChatProgram()
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай учебный каталог"}, 202).(map[string]any))
	s.processChat(t.Context())
	rejected := false
	for i := 0; i < 60 && !rejected; i++ {
		pumpToolWorkflow(t, s, 1)
		policyJob(t, s, func(q *request) {
			rejected = num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='program_static_rejected'`, turn["id"]), "n") == 2
		})
	}
	if !rejected {
		t.Fatal("both static errors were not observed")
	}
	paused := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if paused["control_state"] == "PAUSED" {
		t.Fatal("two different rejections prematurely exhausted repair")
	}
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 60)
	row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || plans != 3 {
		t.Fatal("static repair did not recover after restart", row["status"], row["error"], plans)
	}
	policyJob(t, restarted, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 1 {
			t.Fatal("invalid scripts executed tools or replay repeated a call")
		}
	})
}

func TestChatProgramStaticRepairBudgetIsBounded(t *testing.T) {
	s := testServer(t)
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		return syntheticStaticRejectedProgram(true)
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай учебный каталог"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 60)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["control_state"] != "PAUSED" || row["status"] == "COMPLETED" {
		t.Fatal("repeated syntax errors did not pause within their budget")
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='program_static_rejected'`, turn["id"]), "n") != 3 || num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 0 {
			t.Fatal("static repair budget or execution boundary was bypassed")
		}
	})
}

func TestChatProgramParallelSkillReadsRequirePreparation(t *testing.T) {
	for _, id := range []string{"core.skills.search", "core.skills.read", "core.skills.read_file"} {
		code := fmt.Sprintf(`await tools.parallel([{tool:"core.application.capabilities",arguments:{}},{tool:%q,arguments:{},options:{step_id:"reference"}}]);return {};`, id)
		if _, err := chatProgramCompile(code); err == nil || !strings.Contains(err.Error(), "prepare_skills") {
			t.Fatal("parallel skill reading was not rejected before any tool ran", id, err)
		}
	}
}
