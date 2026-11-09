package server

import (
	"errors"
	"strings"
	"testing"
)

func syntheticInvalidProgramDecision() M {
	p := syntheticChatProgram()
	p["declarations"], p["call_budget"] = []M{}, 0
	p["program"] = `return {answer:"Synthetic promise"};`
	return p
}

func TestChatProgramRepairRetainsUnparsedResponse(t *testing.T) {
	content := `{"action":"program","program":"` + strings.Repeat("synthetic ", 9000) + "UNPARSED_TAIL"
	for _, parse := range []func(string, string) (M, error){parseLLMContent, parseOpenAIResponse} {
		_, err := parse(content, "ChatProgramPlan")
		var failure *llmFailure
		if !errors.As(err, &failure) || str(failure.invalidDecision, "unparsed_response") != content {
			t.Fatal("parse repair lost part of the previous response", err)
		}
		previous := chatProgramRepairResponse(failure.invalidDecision)
		if str(previous, "unparsed_response") != content {
			t.Fatal("unparsed answer did not reach repair intact")
		}
	}
}

func TestChatProgramInvalidResponseReportsConstraints(t *testing.T) {
	p := syntheticInvalidProgramDecision()
	_, err := parseLLMContent(string(workflowJSON(p)), "ChatProgramPlan")
	var failure *llmFailure
	if !errors.As(err, &failure) || len(failure.invalidDecision) == 0 {
		t.Fatal("invalid decision was discarded instead of returned for correction", err)
	}
	for _, part := range []string{"/declarations", "minItems", "/call_budget", "minimum"} {
		if !strings.Contains(err.Error(), part) {
			t.Fatal("missing actionable constraint", part, err)
		}
	}
	if strings.Contains(err.Error(), "Synthetic promise") {
		t.Fatal("source content leaked into the diagnostic")
	}
}

func TestChatProgramInvalidResponsePreservesArtifacts(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Создай учебную схему", false)
	policyJob(t, s, func(q *request) {
		p := syntheticInvalidProgramDecision()
		p["artifacts"] = []M{{"key": "diagram", "title": "Synthetic diagram", "summary": "Reusable source", "value": M{"xml": "SYNTHETIC_XML_BODY"}}}
		_, err := parseLLMContent(string(workflowJSON(p)), "ChatProgramPlan")
		agent := M{"execution_plan": syntheticChatExecutionState()}
		before := hash(agent["execution_plan"])
		if !q.chatProgramRecordInvalidResponse(err, agent, original) {
			t.Fatal("schema error did not enter correction")
		}
		ref := obj(obj(agent, "program_artifacts"), "diagram")
		if !validUUID(str(ref, "id")) || hash(agent["execution_plan"]) != before || len(obj(agent, "program")) > 0 {
			t.Fatal("rejection lost source data, changed the plan or started a program")
		}
		if strings.Contains(string(workflowJSON(agent["decision_error"])), "SYNTHETIC_XML_BODY") {
			t.Fatal("correction context repeats artifact body")
		}
		previous := obj(obj(agent, "decision_error"), "previous_response")
		if str(previous, "program") != str(p, "program") || previous["artifacts"] != nil {
			t.Fatal("repair lost the rejected code or repeated generated document bodies")
		}
		id := str(ref, "id")
		if !q.chatProgramRecordInvalidResponse(err, agent, original) || str(obj(obj(agent, "program_artifacts"), "diagram"), "id") != id {
			t.Fatal("repeated rejection regenerated the same artifact")
		}
	})
}

func TestChatProgramInvalidResponseRecoversAcrossRestart(t *testing.T) {
	s := testServer(t)
	plans, finals := 0, 0
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			finals++
			return M{"action": "answer", "answer": "Учебный каталог прочитан.", "completion": M{"status": "achieved", "basis": "Catalog returned"}}
		}
		plans++
		if plans == 1 {
			return syntheticInvalidProgramDecision()
		}
		feedback := obj(input, "decision_error")
		if !strings.Contains(str(feedback, "message"), "/call_budget") || str(obj(input, "execution_step"), "id") != "synthetic_batch" {
			t.Error("repair lost the exact error or accepted step", feedback)
		}
		return syntheticChatProgram()
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай учебный каталог"}, 202).(map[string]any))
	s.processChat(t.Context())
	rejected := false
	for i := 0; i < 40 && !rejected; i++ {
		pumpToolWorkflow(t, s, 1)
		policyJob(t, s, func(q *request) {
			rejected = num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='program_response_rejected'`, turn["id"]), "n") > 0
		})
	}
	if !rejected {
		t.Fatal("invalid response aborted the request without a correction checkpoint")
	}
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 60)
	row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || plans != 2 || finals != 1 {
		t.Fatal("schema correction did not recover", row["status"], row["error"], plans, finals)
	}
	policyJob(t, restarted, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 1 {
			t.Fatal("invalid response executed tools or valid recovery repeated a call")
		}
	})
}

func TestChatProgramInvalidResponseRetriesAreBounded(t *testing.T) {
	s := testServer(t)
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		return syntheticInvalidProgramDecision()
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай учебный каталог"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 60)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["control_state"] != "PAUSED" || row["status"] == "COMPLETED" {
		t.Fatal("invalid responses did not pause within their budget", row["status"], row["control_state"])
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='program_response_rejected'`, turn["id"]), "n") != 3 {
			t.Fatal("wrong schema-repair budget")
		}
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind IN ('tool','program_started')`, turn["id"]), "n") != 0 {
			t.Fatal("invalid decision was executed")
		}
	})
}

func TestChatProgramLargeProjectionPreservesReturn(t *testing.T) {
	s := testServer(t)
	var ref M
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			projection := obj(obj(input, "program_result"), "model_output")
			if !boolean(projection, "truncated") || len(workflowJSON(projection)) > 8000 {
				t.Error("oversized result was not indexed", projection)
			}
			ref = obj(projection, "artifact")
			return M{"action": "answer", "answer": "Учебный каталог прочитан.", "completion": M{"status": "achieved", "basis": "Actual catalog returned"}}
		}
		p := syntheticChatProgram()
		p["program"] = `const result=await tools.call("core.application.capabilities",{section:"plugins",limit:20});return {model_output:{summary:"Synthetic facts",text:"SYNTHETIC".repeat(3000)}};`
		return p
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай учебный каталог"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 60)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" {
		t.Fatal("large projection aborted the program", row["status"], row["error"])
	}
	policyJob(t, s, func(q *request) {
		value := obj(q.chatContextRecord(str(ref, "id"), q.previewSession(turn), false), "value")
		if str(obj(obj(value, "result"), "model_output"), "text") != strings.Repeat("SYNTHETIC", 3000) {
			t.Fatal("complete return lost from memory")
		}
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 1 {
			t.Fatal("projection indexing repeated an effect")
		}
	})
}

func TestChatProgramUsesAcceptedGoalWithoutDuplicateFields(t *testing.T) {
	p := syntheticChatProgram()
	delete(p, "understanding")
	delete(p, "plan")
	if _, err := parseLLMContent(string(workflowJSON(p)), "ChatProgramPlan"); err != nil {
		t.Fatal("accepted plan metadata required again", err)
	}
}

func TestChatProgramPlanningAcceptsPresentationFields(t *testing.T) {
	decision := M{"action": "plan", "understanding": M{"goal": "Create a synthetic diagram", "completion_criteria": []string{"Preview shown"}, "scope": []string{"C1"}}, "execution_plan": []M{{"id": "draw", "title": "Create diagram", "expected_result": "Preview shown"}}, "plan": []string{"Create diagram"}, "current_step": "Create diagram", "summary": "Plan for a synthetic diagram"}
	if _, err := parseLLMContent(string(workflowJSON(decision)), "ChatProgramPlan"); err != nil {
		t.Fatal(err)
	}
	decision["unexpected"] = true
	_, err := parseLLMContent(string(workflowJSON(decision)), "ChatProgramPlan")
	if err == nil || !strings.Contains(err.Error(), "/unexpected (additionalProperties)") {
		t.Fatal("unknown field was not identified", err)
	}
}
