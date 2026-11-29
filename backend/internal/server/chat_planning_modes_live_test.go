//go:build live_llm

package server

import (
	"encoding/json"
	"errors"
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
	AllowShared      bool     `json:"allow_shared"` // One object: one assignment may hold both results.
	ConditionalTools []string `json:"conditional_tools"`
	Agents           [2]int   `json:"agents"`
	MaxSteps         int      `json:"max_steps"`
	// What the plan must do with the instruments, whatever the executor.
	UsesTools   []string   `json:"uses_tools"`
	OneOfGroups [][]string `json:"one_of_groups"`
	ParentTools []string   `json:"parent_tools"`
	AgentTools  []string   `json:"agent_tools"`
	ParentSteps [2]int     `json:"parent_steps"`
	Objects     int        `json:"objects"`
}

// Planning across the modes of the pipeline; see planning-modes.json.
func TestLiveChatPlanningModes(t *testing.T) {
	livePlanningSuite(t, "planning-modes.json")
}

// Planning across kinds of work and combinations of instruments; see
// general-planning.json.
func TestLiveChatGeneralPlanning(t *testing.T) {
	livePlanningSuite(t, "general-planning.json")
}

// Use the real planning schema and tool descriptions with synthetic evidence.
// Preparatory skill reads stay in the lab. No subject tool is dispatched.
func livePlanningSuite(t *testing.T, fixture string) {
	t.Helper()
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	raw := must(os.ReadFile("../../../regression/live/fixtures/" + fixture))
	var cases []livePlanningCase
	check(json.Unmarshal(raw, &cases))
	var catalog []M
	policyJob(t, s, func(q *request) { catalog = q.toolCatalog() })
	for _, plugin := range []string{"office", "drawio", "jira", "mermaid", "plantuml", "mts_link"} {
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
				// As in the pipeline: preparation is executed and closed when it
				// repeats or reaches its limit; then the decision is taken.
				returns, loops := 0, 0
				for range chatPreparationRoundLimit + 4 {
					prompt := chatPipelinePrompt(tc.Mode, input)
					if len(tc.SourceChoices) > 0 {
						prompt += "\n" + chatSourceAvailabilityPrompt
					}
					choice, err := q.analysisValue(AnalysisRequest{Purpose: AnalysisPurpose(purpose), Schema: schema,
						Prompt: prompt, Input: input, Reasoning: true})
					// As in the pipeline, a generation that looped is asked once more;
					// the planning of the model is what is measured here.
					var failure *llmFailure
					if err != nil && loops < 1 && errors.As(err, &failure) && failure.repetition {
						loops++
						continue
					}
					if err != nil {
						t.Fatal(err)
					}
					decision = choice
					switch choice["action"] {
					case "prepare_skills":
						q.chatPrepareSkills(choice, agent, original)
						input["skill_preparation"] = agent["skill_preparation"]
						input["active_skills"] = q.chatActiveSkills(agent)
					case "prepare_context":
						q.chatPrepareContext(choice, agent, original)
						input["context_preparation"] = workflowRecords(agent["context_preparation"])
					default:
						objects := tc.Objects
						if objects == 0 {
							objects = map[string]int{"11_three_slide_deck": 3}[tc.ID]
						}
						if problem := liveReturnedPlan(choice, catalog, objects); problem != "" && returns < 2 {
							returns++
							liveReturnPlan(input, problem)
							decision = M{}
							continue
						}
						return
					}
					chatPreparationRound(agent)
					if reason := str(agent, "preparation_closed"); reason != "" {
						input["preparation_closed"] = reason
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
			// One assignment may hold the readings, the evaluation of the
			// evidence and the conditional calls on its result together: it
			// judges the condition itself, with the readers of the evidence.
			merged := true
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
				if agents == 1 {
					// The readings of the evidence are with the conditional calls.
					definition := M{}
					for _, step := range steps {
						if len(obj(step, "agent")) > 0 {
							definition = obj(step, "agent")
						}
					}
					ids := stringsArray(definition["tool_ids"])
					for _, id := range tc.ConditionalTools {
						merged = merged && slices.Contains(ids, id)
					}
					evidence := false
					for _, tool := range tools {
						evidence = evidence || !slices.Contains(tc.ConditionalTools, str(tool, "id")) && !boolean(tool, "side_effects") && slices.Contains(ids, str(tool, "id"))
					}
					for _, id := range tc.ConditionalTools {
						conditional[id] = conditional[id] || merged && evidence
					}
				}
			}
			for _, id := range tc.SeparateTools {
				if owner[id] == 0 {
					t.Errorf("no agent owns %s", id)
					continue
				}
				if tc.AllowShared && agents == 1 {
					// The requirement lets the model divide by its decisions:
					// one object with both results is one assignment as well.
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
			livePlanningInstruments(t, tc, steps, agents)
			if !t.Failed() && len(tc.ConditionalTools) > 0 {
				for _, step := range steps {
					delegation := obj(step, "agent")
					if slices.ContainsFunc(stringsArray(delegation["tool_ids"]), func(id string) bool { return slices.Contains(tc.ConditionalTools, id) }) {
						testLiveConditionalAgent(t, s, step, tools, str(obj(decision, "understanding"), "goal"), tc.ConditionalTools)
					}
				}
			}
		})
	}
}

func testLiveConditionalAgent(t *testing.T, s *Server, step M, tools []M, parentGoal string, conditional []string) {
	t.Helper()
	agent := obj(step, "agent")
	ids := stringsArray(agent["tool_ids"])
	allowed := slices.DeleteFunc(slices.Clone(tools), func(tool M) bool { return !slices.Contains(ids, str(tool, "id")) })
	var sources []M
	for _, id := range stringsArray(agent["source_step_ids"]) {
		sources = append(sources, M{"step_id": id, "result": "Сверка завершена. Решение не подтверждено: протокол и переписка противоречат друг другу."})
	}
	// An assignment that holds the readings itself gets their negative results
	// as its own evidence, as the executor hands them over.
	evidence := []M{}
	for _, tool := range allowed {
		if id := str(tool, "id"); !slices.Contains(conditional, id) && !boolean(tool, "side_effects") {
			evidence = append(evidence, M{"run_id": newID(), "tool_id": id, "status": "COMPLETED", "arguments": M{},
				"result": M{"text": "Учебный протокол и переписка противоречат друг другу. Решение по пилоту не подтверждено.", "matches": []M{}}})
		}
	}
	input := M{"parent_goal": parentGoal, "goal": step["expected_result"], "assignment": step["title"], "briefing": agent["briefing"],
		"completed_sources": sources, "tools": allowed}
	if len(sources) == 0 && len(evidence) > 0 {
		input["evidence"] = evidence
	}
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

// livePlanningInstruments checks what the plan does with its instruments:
// every step names an instrument that was offered, the required ones are
// used, by the parent as its one call or by an assignment as its instrument,
// and one of each group of alternatives is used.
func livePlanningInstruments(t *testing.T, tc livePlanningCase, steps []M, agents int) {
	t.Helper()
	offered := stringSet{}
	for _, id := range tc.Tools {
		offered[id] = true
	}
	used, parent, held := stringSet{}, stringSet{}, stringSet{}
	for _, step := range steps {
		definition := obj(step, "agent")
		if len(definition) == 0 {
			if id := str(step, "tool_id"); id != "" {
				parent[id], used[id] = true, true
			}
			continue
		}
		for _, id := range stringsArray(definition["tool_ids"]) {
			held[id], used[id] = true, true
		}
	}
	for id := range parent {
		if !offered[id] {
			t.Errorf("the parent calls %s, which was not offered", id)
		}
	}
	for id := range held {
		if !offered[id] || slices.Contains(tc.Exclude, id) {
			t.Errorf("an assignment chose unavailable or unnecessary tool %s", id)
		}
	}
	for _, id := range tc.UsesTools {
		if !used[id] {
			t.Errorf("the plan does not use %s", id)
		}
	}
	for _, group := range tc.OneOfGroups {
		if !slices.ContainsFunc(group, func(id string) bool { return used[id] }) {
			t.Errorf("the plan uses none of %v", group)
		}
	}
	for _, id := range tc.ParentTools {
		if !parent[id] {
			t.Errorf("%s is not the declared call of a step of the parent", id)
		}
	}
	for _, id := range tc.AgentTools {
		if !held[id] {
			t.Errorf("no assignment holds %s", id)
		}
	}
	if parents := len(steps) - agents; tc.ParentSteps[1] > 0 && (parents < tc.ParentSteps[0] || parents > tc.ParentSteps[1]) {
		t.Errorf("wanted %d–%d steps of the parent, got %d", tc.ParentSteps[0], tc.ParentSteps[1], parents)
	}
}
