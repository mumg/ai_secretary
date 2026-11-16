package server

import "testing"

func TestBatchVerificationSeesOnlyActuallyOfferedCurrentContracts(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Найди учебный инструмент", false)
	state := syntheticChatExecutionState()
	checked := false
	chatWorkflowModel(t, s, func(M) any { return M{} }, nil, nil, nil, nil, func(input M) any {
		checked = true
		offered := workflowRecords(input["available_tool_contracts"])
		if len(offered) != 1 || offered[0]["tool_id"] != "core.files.list" || !boolean(offered[0], "instructions_available") || !boolean(offered[0], "input_schema_available") {
			t.Fatal("checker cannot see the contracts actually provided to the planner", offered)
		}
		return M{"checks": []M{{"achievement_id": "a1", "status": "met", "evidence": "Actual contract is available"}}}
	})
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"id": newID(), "object_type": "chat", "object_id": turn["id"], "mode": "live"}
		tool := chatCatalogTool(q.toolCatalog(), "core.files.list")
		_, _, err := q.chatLLMInput(AnalysisRequest{Purpose: "chat_program_step", Schema: "ChatStepPlan", Input: M{"pipeline_phase": "execution", "execution_step": chatExecutionPlanCurrent(state), "execution_plan": state, "tools": []M{tool}, "user_request": turn["query"]}}, M{"provider": "openai_compatible", "model": "synthetic-offered"}, 0)
		if err != nil {
			t.Fatal(err)
		}
		agent := M{"execution_plan": state}
		_, valid := q.chatVerifyBatchAchievements(agent, turn, M{"step_id": "synthetic_batch", "finish": M{"achievements": []string{"Учебный контракт доступен"}}})
		if !valid || !checked {
			t.Fatal("available contract was treated as an unperformed search")
		}
		other := workflowClone(state)
		other["revision"] = "another-plan"
		if len(q.chatOfferedToolsEvidence(turn, M{"execution_plan": other})) != 0 {
			t.Fatal("evidence survived a changed plan")
		}
		q.wfExec(`UPDATE wf_sessions SET view=jsonb_set(view,'{tools,0,contract_digest}','"stale"') WHERE id=$1`, "chat-tools-offered:"+str(turn, "id"))
		if len(q.chatOfferedToolsEvidence(turn, agent)) != 0 {
			t.Fatal("stale declaration is still offered as proof")
		}
	})
}

func TestBatchVerificationGetsNamedOfferedSchema(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Найди инструмент чтения архитектурных объектов", false)
	state := syntheticChatExecutionState()
	checked := false
	chatWorkflowModel(t, s, func(M) any { return M{} }, nil, nil, nil, nil, func(input M) any {
		checked = true
		found := false
		for _, tool := range workflowRecords(input["available_tool_contracts"]) {
			if tool["tool_id"] == "core.knowledge.objects" {
				props := obj(obj(tool, "input_schema"), "properties")
				found = props["aspect"] != nil && props["within"] != nil && props["offset"] != nil
			} else if tool["input_schema"] != nil {
				t.Error("unnamed contracts crowded out the verification evidence")
			}
		}
		status := "unknown"
		if found {
			status = "met"
		}
		return M{"checks": []M{{"achievement_id": "a1", "status": status, "evidence": "Named argument declaration inspected"}}}
	})
	policyJob(t, s, func(q *request) {
		agent := M{"execution_plan": state}
		q.chatRecordOfferedTools(str(turn, "id"), M{"pipeline_phase": "execution", "execution_plan": state, "execution_step": chatExecutionPlanCurrent(state), "tools": []M{chatCatalogTool(q.toolCatalog(), "core.knowledge.objects"), chatCatalogTool(q.toolCatalog(), "core.files.list")}})
		_, valid := q.chatVerifyBatchAchievements(agent, turn, M{"step_id": "synthetic_batch", "finish": M{"achievements": []string{"В контракте core.knowledge.objects есть параметры aspect, within, offset"}}})
		if !checked || !valid {
			t.Fatal("the verifier received only a digest instead of the named offered argument schema")
		}
	})
}
