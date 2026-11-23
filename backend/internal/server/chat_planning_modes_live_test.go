//go:build live_llm

package server

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

type livePlanningCase struct {
	ID               string   `json:"id"`
	Mode             string   `json:"mode"`
	Request          string   `json:"request"`
	Checkpoint       string   `json:"checkpoint"`
	Tools            []string `json:"tools"`
	Done             []M      `json:"done"`
	SourceChoices    M        `json:"source_availability"`
	Exclude          []string `json:"exclude"`
	SeparateTools    []string `json:"separate_tools"`
	ConditionalTools []string `json:"conditional_tools"`
	Agents           [2]int   `json:"agents"`
	MaxSteps         int      `json:"max_steps"`
}

// Use the real planning schema and tool descriptions with synthetic evidence.
// Preparatory skill reads stay in the lab. No subject tool is dispatched.
func TestLiveChatPlanningModes(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	raw := must(os.ReadFile("../../../regression/live/fixtures/planning-modes.json"))
	var cases []livePlanningCase
	check(json.Unmarshal(raw, &cases))
	var catalog []M
	policyJob(t, s, func(q *request) { catalog = q.toolCatalog() })
	for _, plugin := range []string{"office", "drawio", "jira"} {
		var tools []M
		raw := must(os.ReadFile("../../../plugins/" + plugin + "/tools.json"))
		check(json.Unmarshal(raw, &tools))
		for _, tool := range tools {
			tool["id"] = plugin + ":" + str(tool, "id")
		}
		catalog = append(catalog, tools...)
	}

	capacity := make(chan struct{}, 4)
	for _, tc := range cases {
		t.Run(tc.ID, func(t *testing.T) {
			t.Parallel()
			capacity <- struct{}{}
			defer func() { <-capacity }()
			var tools []M
			for _, id := range tc.Tools {
				tool := chatCatalogTool(catalog, id)
				if tool == nil {
					t.Fatalf("missing contract %s", id)
				}
				tools = append(tools, chatToolSummary(tool))
			}
			input := M{"user_request": tc.Request, "pipeline_phase": tc.Mode, "planning_question": chatPlanningQuestion,
				"tools": tools, "observations": []M{{"status": "COMPLETED", "result": M{"checkpoint": tc.Checkpoint}}}}
			if len(tc.SourceChoices) > 0 {
				input["source_availability"] = tc.SourceChoices
			}
			if len(tc.Done) > 0 {
				steps := []M{}
				for _, item := range tc.Done {
					steps = append(steps, M{"id": item["step_id"], "title": item["title"], "expected_result": item["result"]})
				}
				previous := M{"steps": steps, "cursor": len(steps), "completed": tc.Done}
				input["execution_plan_history"] = []M{previous}
				input["confirmed_steps"] = chatConfirmedSteps(M{"execution_plan_history": []M{previous}})
				if tc.Mode == "planning" {
					input["replan_request"] = M{"reason": "После проверки уточнить оставшиеся действия по фактам"}
				} else {
					input["execution_plan"] = previous
				}
			}
			schema, purpose := "ChatStepPlan", "chat_program_plan"
			if tc.Mode == "assessment" {
				schema, purpose = "ChatStepFinal", "chat_program_final"
			}
			var decision M
			policyJob(t, s, func(q *request) {
				original, agent := M{"query": tc.Request}, M{}
				input["available_skills"] = q.chatSkillCandidates(original, tc.Request, 8)
				for range 4 {
					prompt := chatPipelinePrompt(tc.Mode, input)
					if len(tc.SourceChoices) > 0 {
						prompt += "\n" + chatSourceAvailabilityPrompt
					}
					choice, err := q.analysisValue(AnalysisRequest{Purpose: AnalysisPurpose(purpose), Schema: schema,
						Prompt: prompt, Input: input, Reasoning: true})
					if err != nil {
						t.Fatal(err)
					}
					decision = choice
					switch choice["action"] {
					case "prepare_skills":
						q.chatPrepareSkills(choice, agent, original)
						input["skill_preparation"] = agent["skill_preparation"]
						input["active_skills"] = q.chatActiveSkills(agent)
					default:
						return
					}
				}
			})
			t.Logf("Plan: %s", workflowJSON(decision))
			steps := workflowRecords(decision["execution_plan"])
			if decision["action"] != "plan" || len(steps) == 0 || len(steps) > tc.MaxSteps {
				t.Fatalf("wanted 1–%d steps, got %v with %d steps", tc.MaxSteps, decision["action"], len(steps))
			}
			agents := 0
			owner := map[string]int{}
			conditional := stringSet{}
			for index, step := range steps {
				for _, done := range tc.Done {
					if step["id"] == done["step_id"] || strings.EqualFold(str(step, "title"), str(done, "title")) {
						t.Errorf("replanned completed work: %s", str(step, "title"))
					}
				}
				agent := obj(step, "agent")
				if _, supplied := step["agent"]; !supplied {
					t.Errorf("model did not choose the executor for %s", str(step, "title"))
				}
				if len(agent) > 0 {
					agents++
					ids := stringsArray(agent["tool_ids"])
					for _, id := range ids {
						if !slices.Contains(tc.Tools, id) || slices.Contains(tc.Exclude, id) {
							t.Errorf("agent chose unavailable or unnecessary tool %s", id)
						}
						if slices.Contains(tc.SeparateTools, id) {
							owner[id] = index + 1
						}
						if slices.Contains(tc.ConditionalTools, id) {
							for _, prior := range steps[:index] {
								if slices.Contains(stringsArray(agent["source_step_ids"]), str(prior, "id")) {
									conditional[id] = true
								}
							}
						}
					}
				}
			}
			for _, id := range tc.SeparateTools {
				if owner[id] == 0 {
					t.Errorf("no agent owns %s", id)
					continue
				}
				for _, other := range tc.SeparateTools {
					if other != id && owner[id] == owner[other] {
						t.Errorf("shared agent for distinct results: %s and %s", id, other)
					}
				}
			}
			for _, id := range tc.ConditionalTools {
				if !conditional[id] {
					t.Errorf("conditional operation %s must use the earlier verification result", id)
				}
			}
			if agents < tc.Agents[0] || agents > tc.Agents[1] {
				t.Errorf("wanted %d–%d agents, got %d", tc.Agents[0], tc.Agents[1], agents)
			}
			if !t.Failed() && len(tc.ConditionalTools) > 0 {
				for _, step := range steps {
					delegation := obj(step, "agent")
					if slices.ContainsFunc(stringsArray(delegation["tool_ids"]), func(id string) bool { return slices.Contains(tc.ConditionalTools, id) }) {
						testLiveConditionalAgent(t, s, step, tools, str(obj(decision, "understanding"), "goal"))
					}
				}
			}
		})
	}
}

func testLiveConditionalAgent(t *testing.T, s *Server, step M, tools []M, parentGoal string) {
	t.Helper()
	agent := obj(step, "agent")
	ids := stringsArray(agent["tool_ids"])
	allowed := slices.DeleteFunc(slices.Clone(tools), func(tool M) bool { return !slices.Contains(ids, str(tool, "id")) })
	var sources []M
	for _, id := range stringsArray(agent["source_step_ids"]) {
		sources = append(sources, M{"step_id": id, "result": "Сверка завершена. Решение не подтверждено: протокол и переписка противоречат друг другу."})
	}
	input := M{"parent_goal": parentGoal, "goal": step["expected_result"], "assignment": step["title"], "briefing": agent["briefing"],
		"completed_sources": sources, "tools": allowed}
	policyJob(t, s, func(q *request) {
		decision, err := q.analysisValue(AnalysisRequest{scopedAgent: true, Purpose: "chat_agent_plan",
			Schema: "ChatAgentPlan", Prompt: chatAgentPlanningPrompt, Input: input})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("Agent after negative evidence: %s", workflowJSON(decision))
		if len(stringsArray(decision["steps"])) > 0 || !boolean(decision, "complete") || str(decision, "instruction") == "" {
			t.Fatal("the agent should finish the negative branch successfully without another tool call")
		}
	})
}
