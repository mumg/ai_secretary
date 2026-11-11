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
