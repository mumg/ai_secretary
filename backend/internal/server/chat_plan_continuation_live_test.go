//go:build live_llm

package server

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func TestLiveChatContinuesTenSlidePlanWithBoundInputs(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	var tools []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &tools))
	for _, tool := range tools {
		tool["id"] = "office:" + str(tool, "id")
	}
	ids := []string{"office:create_presentation", "office:inspect_presentation_slide", "office:get_presentation_slide", "office:put_presentation_slide", "office:save_presentation", "office:preview_presentation"}
	var summaries []M
	var chosenTools []M
	for _, id := range ids {
		tool := chatCatalogTool(tools, id)
		chosenTools = append(chosenTools, tool)
		summaries = append(summaries, chatToolSummary(tool))
	}
	input := M{
		"user_request":      "Оформи и покажи презентацию из десяти учебных слайдов: цель, команда, требования, прототип, тестирование, пилот, обучение, запуск, поддержка и итоги.",
		"pipeline_phase":    "planning",
		"planning_question": chatPlanningQuestion,
		"tools":             summaries,
		"active_skills": []M{{
			"id": "synthetic-slide-layout", "status": "active",
			"instructions": "Учебная презентация. Сохрани материал в видимых блоках. Проверь содержание и геометрию каждого слайда, исправь замечания, затем сохрани и покажи последнюю редакцию.",
			"tool_ids":     ids,
		}},
	}
	policyJob(t, s, func(q *request) {
		// A model may read context or methods before it plans.
		request, agent := M{"query": str(input, "user_request")}, M{}
		var steps []M
		var plan, original M
		returns := 0
		for range chatPreparationRoundLimit + 4 {
			decision, err := q.analysisValue(AnalysisRequest{Purpose: "chat_program_plan", Schema: "ChatStepPlan",
				Prompt: chatPipelinePrompt("planning", input), Input: input, Reasoning: true})
			if err != nil {
				t.Fatal(err)
			}
			switch decision["action"] {
			case "prepare_context":
				q.chatPrepareContext(decision, agent, request)
				input["context_preparation"] = workflowRecords(agent["context_preparation"])
				chatPreparationRound(agent)
				if reason := str(agent, "preparation_closed"); reason != "" {
					input["preparation_closed"] = reason
				}
				continue
			case "prepare_skills":
				q.chatPrepareSkills(decision, agent, request)
				input["skill_preparation"] = agent["skill_preparation"]
				input["active_skills"] = q.chatActiveSkills(agent)
				chatPreparationRound(agent)
				if reason := str(agent, "preparation_closed"); reason != "" {
					input["preparation_closed"] = reason
				}
				continue
			}
			if problem := liveReturnedPlan(decision, chosenTools, 10); problem != "" && returns < 2 {
				returns++
				liveReturnPlan(input, problem)
				continue
			}
			original = decision
			// As at acceptance: a shared single-call step belongs to the parent and
			// stable inputs of an assignment follow from the tool contracts.
			original["execution_plan"] = chatCompleteAgentBindings(chatSharedStepsAreParents(workflowRecords(original["execution_plan"])), chosenTools)
			steps = workflowRecords(original["execution_plan"])
			candidate, problem := chatExecutionPlanCandidate(original, M{})
			plan = candidate
			if problem != "" || len(steps) < 12 || obj(steps[0], "agent")["briefing"] != nil {
				t.Fatalf("expected shared draft and scoped checks, got %d steps: %s", len(steps), problem)
			}
			break
		}
		if len(plan) == 0 {
			t.Fatalf("the model returned no plan: %s", workflowJSON(original))
		}
		resourceID := "00000000-0000-4000-8000-000000000001"
		draftStep := str(steps[0], "id")
		receipt := M{"execution_step_id": draftStep, "tool_id": ids[0], "status": "COMPLETED", "run_id": newID(),
			"result": M{"resource_id": resourceID, "draft_revision": 1, "slides_count": 10, "status": "draft"}}
		numbers := map[int]bool{}
		for _, step := range steps[1:] {
			agent := obj(step, "agent")
			if !slices.Contains(stringsArray(agent["tool_ids"]), ids[1]) {
				continue
			}
			bound, problem := chatAgentBoundArguments(agent, chosenTools[1:4], []M{receipt})
			number := int(num(bound, "slide_number"))
			if problem != "" || bound["resource_id"] != resourceID || number < 1 || number > 10 || numbers[number] {
				t.Fatalf("scope and inputs missing for %s: %v %s", str(step, "id"), bound, problem)
			}
			numbers[number] = true
		}
		if len(numbers) != 10 {
			t.Fatalf("expected one inspection agent per slide, got %v", numbers)
		}
		t.Logf("Initial decision: %d steps, %d numbered agents with verified bindings", len(steps), len(numbers))
		plan["cursor"] = 1
		plan["completed"] = []M{{"step_id": draftStep, "result": "Подтверждён черновик из 10 слайдов"}}
		input["pipeline_phase"] = "assessment"
		input["batch_assessment_ready"] = true
		input["execution_step"] = chatExecutionPlanCurrent(plan)
		input["execution_plan"] = plan
		input["confirmed_steps"] = chatConfirmedSteps(M{"execution_plan": plan})
		input["verified_batch_checkpoint"] = M{"verified": true, "execution_step_id": draftStep}
		input["understanding"] = original["understanding"]
		input["observations"] = []M{receipt}
		delete(input, "planning_question")
		decision, err := q.analysisValue(AnalysisRequest{Purpose: "chat_program_final", Schema: "ChatStepFinal",
			Prompt: chatPipelinePrompt("assessment", input), Input: input, Reasoning: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("Post-checkpoint action: %s", str(decision, "action"))
		if decision["action"] != "continue_plan" {
			t.Fatalf("valid accepted plan was not continued: %s", str(decision, "replan_reason"))
		}
	})
}
