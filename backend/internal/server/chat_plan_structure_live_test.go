//go:build live_llm

package server

import (
	"encoding/json"
	"os"
	"testing"
)

// As in the pipeline: a new plan that breaks the executor rule is returned to
// the model with the reason, and the model decides again.
func liveReturnedPlan(decision M, catalog []M, objects int) string {
	if decision["action"] != "plan" {
		return ""
	}
	steps := workflowRecords(decision["execution_plan"])
	// As at execution: the single assignment that names no object runs once per
	// object of a counted set of two or more; without such a result it runs once.
	if objects >= 2 && len(chatUnnumberedIndexAssignments(steps, catalog)) == 1 {
		for _, step := range steps {
			definition := obj(step, "agent")
			if len(definition) == 0 || len(chatUnnumberedIndexAssignments([]M{step}, catalog)) == 0 {
				continue
			}
			var tools []M
			for _, id := range stringsArray(definition["tool_ids"]) {
				if tool := chatCatalogTool(catalog, id); tool != nil {
					tools = append(tools, tool)
				}
			}
			if arguments := chatIndexArguments(tools); len(arguments) == 1 {
				obj(step, "agent")["fan_out"] = M{"argument": arguments[0], "from": 1, "to": objects}
			}
		}
		decision["execution_plan"] = steps
	}
	if problem := chatPlanStructureProblem(decision["execution_plan"], catalog); problem != "" {
		return problem
	}
	decision["execution_plan"] = chatAcceptedPlanSteps(decision["execution_plan"], catalog)
	return ""
}

func liveReturnPlan(input M, problem string) {
	input["observations"] = append(workflowRecords(input["observations"]), M{"status": "invalid_plan", "error": problem})
}

// Measured on the local model: with a method loaded and reasoning disabled,
// the planning request returns a row of parent steps, one per slide. A plan
// decision must either keep the executor rule or be returned to the model.
func TestLiveChatPlanWithoutReasoningKeepsExecutorRule(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	var tools []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &tools))
	for _, tool := range tools {
		tool["id"] = "office:" + str(tool, "id")
	}
	ids := []string{"office:create_presentation", "office:inspect_presentation_slide", "office:get_presentation_slide", "office:put_presentation_slide", "office:save_presentation", "office:preview_presentation"}
	var summaries []M
	for _, id := range ids {
		summaries = append(summaries, chatToolSummary(chatCatalogTool(tools, id)))
	}
	input := M{
		"user_request":      "Оформи и покажи презентацию из десяти учебных слайдов: цель, команда, требования, прототип, тестирование, пилот, обучение, запуск, поддержка и итоги.",
		"pipeline_phase":    "planning",
		"planning_question": chatPlanningQuestion,
		"tools":             summaries,
		"active_skills": []M{{
			"id": "synthetic-slide-layout", "status": "active", "tool_ids": ids,
			"instructions": "1. Создай черновик со всеми слайдами. 2. Проверь по одному содержание и геометрию каждого слайда; при замечании прочитай слайд, исправь и снова проверь. 3. Сохрани PPTX после проверки всех слайдов. 4. Покажи текущую версию один раз.",
		}},
	}
	policyJob(t, s, func(q *request) {
		plans, returned := 0, 0
		for range 2 {
			decision, err := q.analysisValue(AnalysisRequest{Purpose: "chat_program_plan", Schema: "ChatStepPlan",
				Prompt: chatPipelinePrompt("planning", input), Input: input, Reasoning: false})
			if err != nil {
				t.Fatal(err)
			}
			if decision["action"] != "plan" {
				continue
			}
			plans++
			t.Logf("Plan without reasoning: %s", workflowJSON(decision))
			state, problem := chatExecutionPlanCandidate(decision, M{})
			switch {
			case problem == "":
				// The model kept the rule by itself.
				if chatPlanParentRowProblem(workflowRecords(decision["execution_plan"])) != "" || len(state) == 0 {
					t.Fatal("a plan with a row of parent steps was accepted")
				}
			case chatPlanParentRowProblem(workflowRecords(decision["execution_plan"])) == problem:
				returned++
				t.Logf("Returned by the executor rule: %s", bounded(problem, 160))
			default:
				t.Fatalf("the plan was returned for another reason: %s", problem)
			}
		}
		if plans == 0 {
			t.Fatal("the model returned no plan in two attempts")
		}
		t.Logf("Plans without reasoning: %d, returned by the executor rule: %d", plans, returned)
	})
}
