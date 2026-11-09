package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestChatInitialGoalAssessmentContract(t *testing.T) {
	prompt := chatPipelinePrompt("planning")
	if !strings.HasPrefix(prompt, "Определи, достигнута ли вся цель") || !strings.Contains(prompt, "Если цель не достигнута, в этом же ответе") || strings.Contains(prompt, "Выбери следующий исполняемый шаг") {
		t.Fatal("first prompt does not assess the goal and request a full plan")
	}
	var schema M
	check(json.Unmarshal(generationSchema("ChatProgramPlan", M{"pipeline_phase": "planning"}), &schema))
	p := syntheticChatProgram()
	p["execution_plan"], p["execution_step_id"] = syntheticExecutionSteps(), "learn"
	if workflowSchemaProblem(schema, p) == "" {
		t.Fatal("initial response can execute a script before accepting the plan")
	}
	plan := M{"action": "plan", "understanding": p["understanding"], "execution_plan": p["execution_plan"]}
	if problem := workflowSchemaProblem(schema, plan); problem != "" {
		t.Fatal(problem)
	}
	if problem := workflowSchemaProblem(schema, prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-initial"})); problem != "" {
		t.Fatal("initial assessment cannot enrich skill context", problem)
	}
	answer := M{"action": "answer", "understanding": p["understanding"], "plan": []string{}, "current_step": "Goal satisfied", "answer": "Synthetic result", "completion": M{"status": "achieved", "basis": "Existing results satisfy all criteria"}}
	if problem := workflowSchemaProblem(schema, answer); problem != "" {
		t.Fatal("already achieved goal requires unnecessary planning", problem)
	}
	obj(answer, "completion")["status"] = "blocked"
	if workflowSchemaProblem(schema, answer) == "" {
		t.Fatal("an unmet goal can end without a plan")
	}
	check(json.Unmarshal(generationSchema("ChatProgramPlan", M{"pipeline_phase": "execution", "execution_plan": syntheticChatExecutionState(), "program_in_progress": true}), &schema))
	// The accepted plan is retained; an ordinary step program binds to it.
	delete(p, "execution_plan")
	if problem := workflowSchemaProblem(schema, p); problem != "" {
		t.Fatal("accepted plan cannot execute a script", problem)
	}
	delete(p, "execution_step_id")
	if workflowSchemaProblem(schema, p) == "" {
		t.Fatal("script does not have to bind to a plan step")
	}
}

func TestChatInitialPlanGuardAndStoredProgramCompatibility(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Прочитай учебный каталог", false)
	policyJob(t, s, func(q *request) {
		p := syntheticChatProgram()
		for _, inline := range []bool{false, true} {
			agent := M{}
			if inline {
				p["execution_plan"], p["execution_step_id"] = syntheticExecutionSteps(), "learn"
			}
			if problem := q.chatProgramAccept(p, M{}, agent, original, original, q.toolCatalog()); !strings.Contains(problem, "Сначала") || len(obj(agent, "program")) > 0 {
				t.Fatal("runtime allowed a script to bypass the initial plan", problem)
			}
		}
		agent := M{}
		if problem := q.chatExecutionPlanAccept(M{"action": "plan", "understanding": p["understanding"], "execution_plan": p["execution_plan"]}, agent, original, original); problem != "" {
			t.Fatal(problem)
		}
		delete(p, "current_step")
		if problem := q.chatProgramAccept(p, M{}, agent, original, original, q.toolCatalog()); problem != "" {
			t.Fatal("accepted plan cannot run", problem)
		}
		if agent["current_step"] != chatExecutionPlanCurrent(obj(agent, "execution_plan"))["title"] {
			t.Fatal("accepted plan did not supply the step title")
		}
		// A saved function is already an accepted program; no new initial LLM
		// decision is being generated at this boundary.
		if problem := q.chatProgramAccept(syntheticChatProgram(), M{}, M{"program_function": true}, original, original, q.toolCatalog()); problem != "" {
			t.Fatal("stored program compatibility lost", problem)
		}
	})
}

func TestChatInitialAssessmentEnrichesThenPlansAndExecutes(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-initial")}), "", 201)
	assessments, scripts, finals := 0, 0, 0
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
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
			return M{"action": "plan", "understanding": syntheticChatProgram()["understanding"], "execution_plan": syntheticChatExecutionState()["steps"]}
		}
		scripts++
		if input["pipeline_phase"] != "execution" || str(obj(input, "execution_step"), "id") != "synthetic_batch" {
			t.Error("execution started without the accepted current step")
		}
		p := syntheticChatProgram()
		p["execution_step_id"] = "synthetic_batch"
		return p
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай учебный каталог"}, 202).(map[string]any))
	s.processChat(t.Context())
	for i := 0; i < 30 && assessments == 0; i++ {
		pumpToolWorkflow(t, s, 1)
	}
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 60)
	row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || assessments != 2 || scripts != 1 || finals != 1 {
		t.Fatal("initial assessment/plan/execution order changed", row["status"], row["error"], assessments, scripts, finals)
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
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind IN ('execution_plan_created','program_started')`, turn["id"]), "n") != 0 {
			t.Fatal("an unnecessary plan or script was created")
		}
	})
}
