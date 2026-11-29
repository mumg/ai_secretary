package server

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestChatContinuationActionRequiresVerifiedBatchAndNextStep(t *testing.T) {
	decision := `{"action":"continue_plan"}`
	for _, schema := range []string{"ChatStepPlan", "ChatStepFinal"} {
		if _, err := parseLLMContent(decision, schema); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			phase string
			input M
			want  bool
		}{
			{"assessment", M{"batch_assessment_ready": true, "execution_step": M{"id": "next"}}, true},
			{"assessment", M{"batch_assessment_ready": true}, false},
			{"assessment", M{"execution_step": M{"id": "next"}}, false},
			{"assessment", M{"batch_assessment_ready": true, "execution_step": M{"id": "next"}, "replan_request": M{"reason": "new information"}}, false},
			{"execution", M{"execution_step": M{"id": "next"}}, false},
		} {
			tc.input["pipeline_phase"] = tc.phase
			if schema == "ChatStepFinal" && tc.phase == "execution" {
				continue
			}
			var wire M
			check(json.Unmarshal(generationSchema(schema, tc.input), &wire))
			allowed := slices.ContainsFunc(workflowRecords(wire["anyOf"]), func(branch M) bool {
				return obj(obj(branch, "properties"), "action")["const"] == "continue_plan"
			})
			if allowed != tc.want {
				t.Errorf("%s %v: continuation allowed = %v, want %v", schema, tc.input, allowed, tc.want)
			}
		}
	}
}

func TestChatAgentUsesBoundArgumentsFromConfirmedStep(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	inspect := M{"id": "test:inspect", "input_schema": toolObject(M{
		"resource_id": M{"type": "string", "format": "uuid"}, "slide_number": M{"type": "integer", "minimum": 1},
	}, "resource_id", "slide_number")}
	write := M{"id": "test:write", "input_schema": toolObject(M{
		"resource_id": M{"type": "string"}, "slide_number": M{"type": "integer"}, "revision": M{"type": "integer"},
	}, "resource_id", "slide_number", "revision")}
	binding := M{"argument": "resource_id", "source_step_id": "draft", "result_field": "resource_id"}
	definition := M{"source_step_ids": []string{"draft"}, "argument_bindings": []M{binding, {"argument": "slide_number", "value": 2}}}
	draft := M{"id": "draft", "title": "Create", "expected_result": "Draft exists"}
	agent := M{"id": "check", "title": "Check", "expected_result": "Slide verified", "agent": definition}
	if _, problem := chatExecutionPlanCandidate(M{"execution_plan": []M{agent, draft}}, M{}); problem == "" {
		t.Fatal("accepted a forward binding")
	}
	if _, problem := chatExecutionPlanCandidate(M{"execution_plan": []M{draft, agent}}, M{}); problem != "" {
		t.Fatal(problem)
	}
	evidence := []M{
		{"execution_step_id": "other", "status": "COMPLETED", "result": M{"resource_id": "wrong"}},
		{"execution_step_id": "draft", "status": "FAILED", "result": M{"resource_id": "wrong"}},
		{"execution_step_id": "draft", "status": "COMPLETED", "result": M{"resource_id": id}},
	}
	bound, problem := chatAgentBoundArguments(definition, []M{inspect, write}, evidence)
	if problem != "" || bound["resource_id"] != id || num(bound, "slide_number") != 2 {
		t.Fatalf("bad binding: %v %s", bound, problem)
	}
	schema, supplied := chatAgentUnboundSchema(inspect, bound)
	if len(obj(schema, "properties")) != 0 || !workflowValidateSchema(obj(inspect, "input_schema"), supplied) {
		t.Fatalf("inspect still depends on generated arguments: %v %v", schema, supplied)
	}
	schema, supplied = chatAgentUnboundSchema(write, bound)
	if !workflowValidateSchema(schema, M{"revision": 3}) || workflowValidateSchema(schema, M{"slide_number": 4, "revision": 3}) || supplied["resource_id"] != id {
		t.Fatal("write schema must ask for a fresh revision and preserve the assignment", schema, supplied)
	}
	if _, problem = chatAgentBoundArguments(definition, []M{inspect}, evidence[:2]); problem == "" {
		t.Fatal("accepted an unresolved binding")
	}
}

func TestChatPresentationSaveReuseIsRevisionScoped(t *testing.T) {
	tool := M{"id": "test:save", "side_effects": true, "idempotent": true}
	old := M{"resource_id": newID(), "filename": "sample.pptx", "draft_revision": 1}
	fresh := workflowClone(old)
	fresh["draft_revision"] = 2
	observations := []M{{"tool_id": tool["id"], "status": "COMPLETED", "run_id": newID(), "arguments": old}}
	if chatCompletedEffectResult(M{"tool_id": tool["id"], "arguments": old}, tool, observations) == nil {
		t.Fatal("identical revision was not reused")
	}
	if chatCompletedEffectResult(M{"tool_id": tool["id"], "arguments": fresh}, tool, observations) != nil ||
		chatToolRepeatProblem(str(tool, "id"), fresh, []M{tool}, observations) != "" {
		t.Fatal("previous revision blocked saving the updated draft")
	}
	observations = append(observations, M{"tool_id": "test:edit", "status": "COMPLETED", "result": fresh})
	if chatCompletedEffectResult(M{"tool_id": tool["id"], "arguments": old}, tool, observations) != nil ||
		chatToolRepeatProblem(str(tool, "id"), old, []M{tool}, observations) == "" {
		t.Fatal("a stale explicit revision returned an older file after the edit")
	}
}
