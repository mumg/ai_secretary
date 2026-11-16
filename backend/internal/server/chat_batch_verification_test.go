package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestChatBatchFinishIsPlannedBeforeExecution(t *testing.T) {
	input := M{"pipeline_phase": "execution", "execution_step": M{"id": "learn"}}
	var schema M
	check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
	batch := M{"action": "batch", "execution_step_id": "learn", "calls": []M{}}
	if workflowValidateSchema(schema, batch) {
		t.Fatal("batch has no planned terminal model request")
	}
	for _, finish := range []M{
		{"action": "verify", "achievements": []string{"Requested result is available"}},
		{"action": "plan_next_batch", "instruction": "Plan the dependent call using the discovered contract"},
	} {
		batch["finish"] = finish
		batch["calls"] = []M{}
		if finish["action"] == "plan_next_batch" {
			batch["calls"] = []M{{"tool_id": "core.tools.search", "arguments": M{"query": "synthetic capability"}}}
		}
		if problem := workflowSchemaProblem(schema, batch); problem != "" {
			t.Error("planned terminal request is unavailable", problem)
		}
	}
	batch["finish"] = M{"action": "verify", "achievements": []string{}}
	if workflowValidateSchema(schema, batch) {
		t.Fatal("checker is left to invent what achievements to verify")
	}
}

func TestChatBatchSchemaRejectsEmptyContinuationWithoutFreshResults(t *testing.T) {
	decision := M{"action": "batch", "execution_step_id": "learn", "calls": []M{}, "finish": M{"action": "plan_next_batch", "instruction": "Prepare the next data-dependent call"}}
	for _, tc := range []struct {
		name    string
		next    M
		allowed bool
	}{
		{name: "initial"},
		{name: "rejected-calls", next: M{"previous_runs": []M{}}},
		{name: "fresh-results", next: M{"previous_runs": []M{{"run_id": newID(), "status": "COMPLETED"}}}, allowed: true},
		{name: "reused-results", next: M{"previous_runs": []M{{"run_id": newID(), "status": "COMPLETED", "reused": true}}}},
		{name: "used-handoff", next: M{"previous_runs": []M{{"run_id": newID(), "status": "COMPLETED"}}, "empty_handoff": true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := M{"pipeline_phase": "execution", "execution_step": M{"id": "learn"}, "batch_continuation": tc.next}
			var schema M
			check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
			if workflowValidateSchema(schema, decision) != tc.allowed {
				t.Fatal("generation schema disagrees with the executable empty-handoff rule", tc.name)
			}
		})
	}
}

func TestChatBatchSuccessDoesNotOfferForcedBlockedAnswer(t *testing.T) {
	input := M{"pipeline_phase": "execution", "execution_step": M{"id": "render"}, "observations": []M{{"tool_id": "synthetic:preview", "status": "COMPLETED"}}}
	answer := M{"action": "answer", "answer": "The diagram was displayed.", "completion": M{"status": "blocked", "basis": "The goal is already achieved"}}
	var schema M
	check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
	if workflowValidateSchema(schema, answer) {
		t.Fatal("successful tool results offer blocked as the only answer status")
	}
	input["batch_verification"] = M{"verified": false, "checks": []M{{"status": "unknown"}}}
	check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
	if problem := workflowSchemaProblem(schema, answer); problem != "" {
		t.Fatal("an actual failed verification cannot report an obstacle", problem)
	}
}

func TestChatBatchVerifiedResultCanReuseContextIndex(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Проверь готовый учебный макет", false)
	saved := contextSave(t, s, original, M{"title": "Учебный макет", "value": M{"text": strings.Repeat("Учебный текст. ", 2000)}})
	args := M{"id": saved["id"], "revision": 1}
	readRun := previewRun(t, s, original, "core.chat_context.read", args)
	acceptReview := true
	chatWorkflowModel(t, s, func(M) any { return M{} }, nil, nil, nil, nil, func(input M) any {
		checks := []M{}
		for _, item := range workflowRecords(input["achievements_to_verify"]) {
			status := "met"
			if !acceptReview {
				status = "unknown"
			}
			checks = append(checks, M{"achievement_id": item["achievement_id"], "status": status, "evidence": "Synthetic recorded facts"})
		}
		return M{"checks": checks}
	})
	policyJob(t, s, func(q *request) {
		state := syntheticChatExecutionState()
		result := obj(obj(q.wfOne(`SELECT output FROM wf_runs WHERE id=$1`, readRun), "output"), "context")["tool_result"]
		if len(obj(obj(M{"result": result}, "result"), "overview")) == 0 {
			t.Fatal("fixture did not return an actual context index")
		}
		agent := M{"execution_plan": state, "understanding": syntheticChatUnderstanding(), "observations": []M{{"run_id": readRun, "tool_id": "core.chat_context.read", "arguments": args, "status": "COMPLETED", "result": result}}}
		decision := M{"action": "batch", "execution_step_id": "synthetic_batch", "calls": []M{{"tool_id": "core.chat_context.read", "arguments": args}}, "finish": M{"action": "verify", "achievements": []string{"Учебный макет сохранён"}}}
		live := &chatLiveWriter{server: s, ctx: q.Context, id: original["id"]}
		if problem := q.chatStepBatchAccept(decision, M{"original": original, "context": M{}}, M{"id": newID()}, M{}, agent, original, q.toolCatalog(), live, "reuse_context_index"); problem != "" {
			t.Fatal(problem)
		}
		if num(obj(agent, "step_batch"), "invalid_calls") != 0 || len(workflowRecords(agent["children"])) != 0 {
			t.Fatal("an available index was treated as an error or dispatched again", agent["step_batch"])
		}
		q.chatStepBatchSettle(agent, original)
		if chatPipelinePhase(agent) != "assessment" {
			t.Fatal("verified facts are blocked by a redundant index read", agent["step_problem"])
		}
		acceptReview = false
		unverified := M{"execution_plan": syntheticChatExecutionState(), "understanding": syntheticChatUnderstanding(), "observations": agent["observations"]}
		if problem := q.chatStepBatchAccept(decision, M{"original": original, "context": M{}}, M{"id": newID()}, M{}, unverified, original, q.toolCatalog(), live, "reuse_unverified_context_index"); problem != "" {
			t.Fatal(problem)
		}
		q.chatStepBatchSettle(unverified, original)
		if chatPipelinePhase(unverified) == "assessment" {
			t.Fatal("reusing an index falsely approved unconfirmed achievements")
		}
		q.exec(`UPDATE chat_context_items SET revision=revision+1 WHERE id=$1`, saved["id"])
		if q.chatReusableContextIndex(original, workflowRecords(decision["calls"])[0], workflowRecords(agent["observations"])) != nil {
			t.Fatal("an index was reused after its saved revision changed")
		}
	})
}

func TestChatBatchReviewChecksOnlyListedAchievements(t *testing.T) {
	achievements := chatBatchAchievements([]string{"A synthetic diagram is displayed", "Only the requested page is shown"})
	good := []M{{"achievement_id": "a1", "status": "met", "evidence": "Renderer returned the displayed image"}, {"achievement_id": "a2", "status": "met", "evidence": "Only page two was returned"}}
	if _, valid := chatBatchAchievementResults(achievements, M{"checks": good}); !valid {
		t.Fatal("complete checks of the supplied list are rejected")
	}
	for _, checks := range [][]M{
		good[:1],
		{good[0], good[0]},
		{good[0], {"achievement_id": "invented", "status": "met", "evidence": "Unplanned test"}},
		{good[0], {"achievement_id": "a2", "status": "unknown", "evidence": "No evidence"}},
	} {
		if _, valid := chatBatchAchievementResults(achievements, M{"checks": checks}); valid {
			t.Error("missing, duplicate, invented or unconfirmed achievements passed", checks)
		}
	}
	var schema M
	check(json.Unmarshal(generationSchema("ChatBatchAchievementReview", M{"achievements_to_verify": achievements}), &schema))
	if workflowValidateSchema(schema, M{"checks": []M{{"achievement_id": "invented", "status": "met", "evidence": "Extra criterion"}, good[1]}}) {
		t.Fatal("generation can invent a criterion ID")
	}
}

func TestChatBatchUpgradeReusesCompletedLegacyCall(t *testing.T) {
	state := syntheticChatExecutionState()
	step := chatExecutionPlanCurrent(state)
	runID := "00000000-0000-4000-8000-000000000001"
	agent := M{"execution_plan": state, "observations": []M{{"execution_step_id": step["id"], "run_id": runID, "tool_id": "synthetic:preview", "status": "COMPLETED"}}}
	before := hash(state)
	chatUpgradeBatchFinish(agent)
	batch := obj(agent, "step_batch")
	if hash(state) != before || len(workflowRecords(agent["children"])) != 0 || len(stringsArray(batch["run_ids"])) != 1 || stringsArray(batch["run_ids"])[0] != runID {
		t.Fatal("upgrade changed the accepted plan or redispatched its completed call", agent)
	}
	if obj(batch, "finish")["action"] != "verify" || hash(obj(batch, "finish")["achievements"]) != hash([]string{str(step, "expected_result")}) {
		t.Fatal("upgrade invented new criteria instead of using the accepted expectation", batch)
	}
	delete(agent, "step_batch")
	chatUpgradeBatchFinish(agent)
	if len(obj(agent, "step_batch")) > 0 {
		t.Fatal("upgrade repeated an already scheduled verification")
	}
}

func TestChatBatchEmptyContinuationConsumesNewResultsOnce(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебное продолжение после чтения", false)
	policyJob(t, s, func(q *request) {
		state := syntheticChatExecutionState()
		runID := "00000000-0000-4000-8000-000000000001"
		agent := M{"execution_plan": state, "understanding": syntheticChatUnderstanding(), "batch_protocol_version": 2,
			"batch_continuation": M{"instruction": "Use the catalog result", "previous_runs": []M{{"run_id": runID, "tool_id": "core.application.capabilities", "status": "COMPLETED"}}}}
		decision := M{"action": "batch", "execution_step_id": "synthetic_batch", "calls": []M{}, "finish": M{"action": "plan_next_batch", "instruction": "Plan the final verification from the received catalog"}}
		env := M{"original": original, "context": M{}}
		live := &chatLiveWriter{server: s, ctx: q.Context, id: original["id"]}
		if problem := q.chatStepBatchAccept(decision, env, M{"id": newID()}, M{}, agent, original, q.toolCatalog(), live, "first_handoff"); problem != "" {
			t.Fatal("terminal planning request after real results is rejected as an empty batch", problem)
		}
		q.chatStepBatchSettle(agent, original)
		next := obj(agent, "batch_continuation")
		if !boolean(next, "empty_handoff") || len(workflowRecords(next["previous_runs"])) != 1 {
			t.Fatal("handoff lost the results or its one-use marker", next)
		}
		input := M{"pipeline_phase": "execution", "execution_step": chatExecutionPlanCurrent(state), "batch_continuation": next}
		var schema M
		check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
		if workflowValidateSchema(schema, decision) {
			t.Fatal("model can endlessly delegate the same unchanged planning request")
		}
		verify := workflowClone(decision)
		verify["finish"] = M{"action": "verify", "achievements": []string{"Catalog section is read"}}
		if problem := workflowSchemaProblem(schema, verify); problem != "" {
			t.Fatal("handoff cannot lead to verification without rereading", problem)
		}
		if problem := q.chatStepBatchAccept(decision, env, M{"id": newID()}, M{}, agent, original, q.toolCatalog(), live, "repeated_handoff"); problem == "" {
			t.Fatal("runtime permits an unchanged second empty handoff")
		}
	})
}

func TestChatBatchRestoresAssessmentWithoutInventingStepCompletion(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебный результат уже проверен", false)
	policyJob(t, s, func(q *request) {
		state := syntheticChatExecutionState()
		before := hash(state)
		q.chatActivity(original["id"], "verified_fixture", "batch_verification", "Synthetic verified result", M{"verified": true, "execution_step_id": "synthetic_batch", "checks": []M{{"achievement_id": "a1", "status": "met", "evidence": "Synthetic result exists"}}})
		agent := M{"execution_plan": state, "batch_verification": M{"verified": false}}
		q.chatRestoreBatchAssessment(agent, original)
		if chatPipelinePhase(agent) != "assessment" || hash(state) != before || len(workflowRecords(agent["children"])) != 0 {
			t.Fatal("restoring the goal check reran work or fabricated completed steps", agent)
		}
		delete(agent, "batch_assessment_ready")
		q.chatRestoreBatchAssessment(agent, original)
		if boolean(agent, "batch_assessment_ready") {
			t.Fatal("the same historical check interrupts subsequent planning again")
		}
		updated := M{"execution_plan": state, "replan_request": M{"reason": "New user instructions"}}
		q.chatRestoreBatchAssessment(updated, original)
		if boolean(updated, "batch_assessment_ready") || chatPipelinePhase(updated) != "planning" {
			t.Fatal("old verification bypassed new user instructions")
		}
	})
}

func TestChatBatchPartialAchievementStillRequiresRemainingWork(t *testing.T) {
	s := testServer(t)
	executions, assessments, reviews := 0, 0, 0
	understanding := M{"goal": "Read both catalog sections", "scope": []string{"Read only"}, "completion_criteria": []string{"Plugins section is read", "Sources section is read"}}
	sourceStep := M{"id": "sources", "title": "Read sources", "expected_result": "Sources section is read"}
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["pipeline_phase"] == "planning" {
			return M{"action": "plan", "understanding": understanding, "execution_plan": []M{{"id": "plugins", "title": "Read plugins", "expected_result": "Plugins section is read"}, sourceStep}}
		}
		if input["pipeline_phase"] == "assessment" {
			assessments++
			if assessments == 2 {
				return M{"action": "plan", "understanding": understanding, "execution_plan": []M{sourceStep}, "replan_reason": "The original sources criterion is not yet confirmed"}
			}
			return M{"action": "answer", "answer": "Оба раздела каталога прочитаны.", "completion": M{"status": "achieved", "basis": "Both catalog sections are available"}}
		}
		executions++
		section := str(obj(input, "execution_step"), "id")
		return M{"action": "batch", "execution_step_id": section, "calls": []M{{"tool_id": "core.application.capabilities", "arguments": M{"section": section}}}, "finish": M{"action": "verify", "achievements": []string{section + " section is read"}}}
	}, nil, nil, func(input M) any {
		reviews++
		sections := map[string]bool{}
		for _, observation := range workflowRecords(input["observations"]) {
			if observation["tool_id"] == "core.application.capabilities" && observation["status"] == "COMPLETED" {
				sections[str(obj(observation, "arguments"), "section")] = true
			}
		}
		if len(workflowRecords(input["achievements_to_verify"])) != 2 {
			t.Error("whole-goal review lost the original explicitly listed criteria")
		}
		if input["verified_batch_checkpoint"] != nil || input["batch_verification"] != nil {
			t.Error("independent whole-goal review received a previous model verdict")
		}
		if !sections["plugins"] {
			t.Error("whole-goal review lost the completed source observation")
		}
		valid := sections["plugins"] && sections["sources"]
		issues := []string{}
		if !valid {
			issues = append(issues, "Sources section is not yet read")
		}
		return M{"valid": valid, "issues": issues}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай разделы плагинов и источников учебного каталога."}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 100)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || executions != 2 || assessments != 3 || reviews != 2 {
		t.Fatal("partial achievement bypassed the missing criterion or repeated completed work", row["status"], row["error"], executions, assessments, reviews)
	}
}

func TestChatBatchContinuationPlansOnlyAfterResults(t *testing.T) {
	s := testServer(t)
	stage := 0
	instruction := "Use the actual catalog result to plan a batch that verifies the listed section"
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["pipeline_phase"] == "planning" {
			return M{"action": "plan", "understanding": syntheticChatUnderstanding(), "execution_plan": []M{{"id": "learn", "title": "Read and verify the catalog", "expected_result": "Catalog section is confirmed"}}}
		}
		if input["pipeline_phase"] == "assessment" {
			return M{"action": "answer", "answer": "Каталог прочитан.", "completion": M{"status": "achieved", "basis": "The catalog result was checked"}}
		}
		stage++
		if stage == 1 {
			return M{"action": "batch", "execution_step_id": "learn", "calls": []M{{"tool_id": "core.application.capabilities", "arguments": M{"section": "plugins"}}}, "finish": M{"action": "plan_next_batch", "instruction": instruction}}
		}
		next := obj(input, "batch_continuation")
		if stage != 2 || next["instruction"] != instruction || len(workflowRecords(next["previous_runs"])) != 1 || len(workflowRecords(input["observations"])) == 0 {
			t.Error("continuation was invented, lost results or advanced the plan", stage, next)
		}
		if !strings.Contains(chatPipelinePrompt("execution", input), "batch_continuation.instruction") {
			t.Error("last-stage planning task was not delivered to the model")
		}
		return M{"action": "batch", "execution_step_id": "learn", "calls": []M{}, "finish": M{"action": "verify", "achievements": []string{"Catalog section is confirmed"}}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай и проверь учебный каталог."}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 100)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || stage != 2 {
		t.Fatal("planned continuation did not reach its verification", row["status"], row["error"], stage)
	}
	policyJob(t, s, func(q *request) {
		for kind, count := range map[string]int{"tool": 1, "batch_planning_requested": 1, "batch_verification": 1, "execution_step_completed": 1} {
			if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind=$2`, turn["id"], kind), "n") != float64(count) {
				t.Error("continuation repeated work or skipped its terminal model request", kind)
			}
		}
	})
}
