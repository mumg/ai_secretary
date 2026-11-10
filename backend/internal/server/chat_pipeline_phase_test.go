package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestChatInitialGoalAssessmentContract(t *testing.T) {
	prompt := chatPipelinePrompt("planning")
	if !strings.HasPrefix(prompt, "Определи, достигнута ли вся цель") || !strings.Contains(prompt, "Если цель не достигнута, в этом же ответе") || strings.Contains(prompt, "JavaScript") {
		t.Fatal("first prompt does not assess the goal and request a full plan")
	}
	var schema M
	check(json.Unmarshal(generationSchema("ChatStepPlan", M{"pipeline_phase": "planning"}), &schema))
	batch := syntheticChatBatch()
	batch["finish"] = M{"action": "verify", "achievements": []string{"Каталог плагинов прочитан"}}
	delete(batch, "step_complete")
	if workflowSchemaProblem(schema, batch) == "" {
		t.Fatal("initial response can call tools before accepting the plan")
	}
	plan := M{"action": "plan", "understanding": syntheticChatUnderstanding(), "execution_plan": syntheticExecutionSteps()}
	if problem := workflowSchemaProblem(schema, plan); problem != "" {
		t.Fatal(problem)
	}
	if problem := workflowSchemaProblem(schema, prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-initial"})); problem != "" {
		t.Fatal("initial assessment cannot enrich skill context", problem)
	}
	answer := M{"action": "answer", "understanding": syntheticChatUnderstanding(), "plan": []string{}, "current_step": "Goal satisfied", "answer": "Synthetic result", "completion": M{"status": "achieved", "basis": "Existing results satisfy all criteria"}}
	if problem := workflowSchemaProblem(schema, answer); problem != "" {
		t.Fatal("already achieved goal requires unnecessary planning", problem)
	}
	obj(answer, "completion")["status"] = "blocked"
	if workflowSchemaProblem(schema, answer) == "" {
		t.Fatal("an unmet goal can end without a plan")
	}
	execution := M{"pipeline_phase": "execution", "execution_plan": syntheticChatExecutionState(), "execution_step": chatExecutionPlanCurrent(syntheticChatExecutionState())}
	check(json.Unmarshal(generationSchema("ChatStepPlan", execution), &schema))
	if problem := workflowSchemaProblem(schema, batch); problem != "" {
		t.Fatal("accepted plan cannot execute a batch", problem)
	}
	if workflowSchemaProblem(schema, answer) == "" {
		t.Fatal("successful execution can be forced into a fabricated blocked answer")
	}
	execution["batch_verification"] = M{"verified": false}
	check(json.Unmarshal(generationSchema("ChatStepPlan", execution), &schema))
	if workflowSchemaProblem(schema, answer) != "" {
		t.Fatal("a confirmed obstacle cannot stop execution")
	}
	obj(answer, "completion")["status"] = "achieved"
	if workflowSchemaProblem(schema, answer) == "" {
		t.Fatal("execution can claim the goal before the plan is finished")
	}
	delete(batch, "execution_step_id")
	if workflowSchemaProblem(schema, batch) == "" {
		t.Fatal("batch does not have to bind to a plan step")
	}
	check(json.Unmarshal(generationSchema("ChatStepFinal", execution), &schema))
	if workflowSchemaProblem(schema, syntheticChatBatch()) == "" || workflowSchemaProblem(schema, syntheticFinalReplan(syntheticChatUnderstanding())) != "" {
		t.Fatal("final assessment must answer or replan, not call tools")
	}
}

func TestChatInitialPlanGuardsBatch(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Прочитай учебный каталог", false)
	policyJob(t, s, func(q *request) {
		env := M{"original": original, "context": M{}}
		live := &chatLiveWriter{server: q.server, ctx: q.Context, id: original["id"]}
		agent := M{}
		if problem := q.chatStepBatchAccept(syntheticChatBatch(), env, M{"id": newID()}, M{}, agent, original, q.toolCatalog(), live, "synthetic"); !strings.Contains(problem, "Сначала") || len(workflowRecords(agent["children"])) > 0 {
			t.Fatal("runtime allowed a batch to bypass the initial plan", problem)
		}
		if problem := q.chatExecutionPlanAccept(M{"action": "plan", "understanding": syntheticChatUnderstanding(), "execution_plan": syntheticChatExecutionState()["steps"]}, agent, original, original); problem != "" {
			t.Fatal(problem)
		}
		if agent["current_step"] != chatExecutionPlanCurrent(obj(agent, "execution_plan"))["title"] {
			t.Fatal("accepted plan did not supply the step title")
		}
		wrong := syntheticChatBatch()
		wrong["execution_step_id"] = "other_step"
		if problem := q.chatStepBatchAccept(wrong, env, M{"id": newID()}, M{}, agent, original, q.toolCatalog(), live, "synthetic"); !strings.Contains(problem, "synthetic_batch") {
			t.Fatal("batch for another step was accepted", problem)
		}
		empty := M{"action": "batch", "execution_step_id": "synthetic_batch", "calls": []M{}, "step_complete": false}
		if problem := q.chatStepBatchAccept(empty, env, M{"id": newID()}, M{}, agent, original, q.toolCatalog(), live, "synthetic"); problem == "" {
			t.Fatal("empty batch without progress was accepted")
		}
		skill := M{"action": "batch", "execution_step_id": "synthetic_batch", "calls": []M{{"tool_id": "core.skills.read", "arguments": M{"skill_id": "synthetic"}}}, "step_complete": false}
		if problem := q.chatStepBatchAccept(skill, env, M{"id": newID()}, M{}, agent, original, q.toolCatalog(), live, "synthetic"); !strings.Contains(problem, "prepare_skills") {
			t.Fatal("skill reading inside a batch was accepted", problem)
		}
	})
}

func TestChatAnalysisStepCompletesWithoutTools(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Сделай учебный вывод", false)
	policyJob(t, s, func(q *request) {
		env := M{"original": original, "context": M{}}
		live := &chatLiveWriter{server: q.server, ctx: q.Context, id: original["id"]}
		agent := M{}
		steps := []M{{"id": "analyse", "title": "Сделать вывод", "expected_result": "Вывод сформулирован"}, {"id": "deliver", "title": "Ответить", "expected_result": "Ответ готов"}}
		if problem := q.chatExecutionPlanAccept(M{"action": "plan", "understanding": syntheticChatUnderstanding(), "execution_plan": steps}, agent, original, original); problem != "" {
			t.Fatal(problem)
		}
		analysis := M{"action": "batch", "execution_step_id": "analyse", "calls": []M{}, "step_complete": true, "step_result": "Вымышленный вывод по данным"}
		if problem := q.chatStepBatchAccept(analysis, env, M{"id": newID()}, M{}, agent, original, q.toolCatalog(), live, "synthetic"); problem != "" {
			t.Fatal(problem)
		}
		q.chatStepBatchSettle(agent, original)
		state := obj(agent, "execution_plan")
		if str(chatExecutionPlanCurrent(state), "id") != "deliver" || len(obj(obj(agent, "step_artifacts"), "analyse")) == 0 {
			t.Fatal("analysis step did not advance the plan with its result", state["cursor"])
		}
		completed := workflowRecords(state["completed"])
		if len(completed) != 1 || completed[0]["result"] != "Вымышленный вывод по данным" {
			t.Fatal("step result lost", completed)
		}
	})
}

func TestChatFailedBatchKeepsStepCurrent(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебный шаг с ошибкой", false)
	policyJob(t, s, func(q *request) {
		agent := M{"execution_plan": syntheticChatExecutionState()}
		run := newID()
		agent["step_batch"] = M{"step_id": "synthetic_batch", "plan_revision": obj(agent, "execution_plan")["revision"], "complete": true, "result": "Ожидаемый результат", "run_ids": []string{run}}
		agent["observations"] = []M{{"run_id": run, "tool_id": "synthetic:read", "status": "FAILED"}}
		q.chatStepBatchSettle(agent, original)
		if chatPipelinePhase(agent) != "execution" || str(chatExecutionPlanCurrent(obj(agent, "execution_plan")), "id") != "synthetic_batch" {
			t.Fatal("failed batch advanced the plan")
		}
		if str(obj(agent, "step_problem"), "execution_step_id") != "synthetic_batch" || len(workflowRecords(agent["observations"])) != 1 {
			t.Fatal("failure was not reported to the next step decision without adding noise")
		}
		agent["step_batch"] = M{"step_id": "synthetic_batch", "plan_revision": obj(agent, "execution_plan")["revision"], "complete": true, "run_ids": []string{run}}
		agent["observations"] = []M{{"run_id": run, "tool_id": "synthetic:read", "status": "COMPLETED", "result": M{"ok": true}}}
		q.chatStepBatchSettle(agent, original)
		if chatPipelinePhase(agent) != "assessment" {
			t.Fatal("successful last step did not start the final assessment")
		}
	})
}

func TestChatInitialAssessmentEnrichesThenPlansAndExecutes(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-initial")}), "", 201)
	assessments, batches, finals := 0, 0, 0
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["pipeline_phase"] == "assessment" {
			finals++
			return M{"action": "answer", "answer": "Каталог прочитан.", "completion": M{"status": "achieved", "basis": "Catalog returned"}}
		}
		if input["pipeline_phase"] == "planning" {
			assessments++
			if len(obj(input, "execution_plan")) != 0 {
				t.Error("initial assessment inherited an unaccepted plan")
			}
			if assessments == 1 {
				return prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-initial"})
			}
			return M{"action": "plan", "understanding": syntheticChatUnderstanding(), "execution_plan": syntheticChatExecutionState()["steps"]}
		}
		batches++
		if input["pipeline_phase"] != "execution" || str(obj(input, "execution_step"), "id") != "synthetic_batch" {
			t.Error("execution started without the accepted current step")
		}
		return syntheticChatBatch()
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай учебный каталог"}, 202).(map[string]any))
	s.processChat(t.Context())
	for i := 0; i < 30 && assessments == 0; i++ {
		pumpToolWorkflow(t, s, 1)
	}
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 60)
	row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || assessments != 2 || batches != 1 || finals != 1 {
		t.Fatal("initial assessment/plan/execution order changed", row["status"], row["error"], assessments, batches, finals)
	}
}

func TestChatInitialAssessmentCanFinishWithoutPlan(t *testing.T) {
	s := testServer(t)
	assessments := 0
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		assessments++
		if input["pipeline_phase"] != "planning" {
			t.Error("unnecessary execution after achieved assessment")
		}
		return M{"action": "answer", "answer": "Готово.", "completion": M{"status": "achieved", "basis": "The requested one-word answer satisfies the request"}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Ответь одним словом: готово."}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 40)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || assessments != 1 {
		t.Fatal("already achieved goal caused a planning cycle", row["status"], row["error"], assessments)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind IN ('execution_plan_created','execution_batch')`, turn["id"]), "n") != 0 {
			t.Fatal("an unnecessary plan or batch was created")
		}
	})
}
