package server

import (
	"sync"
	"testing"
)

func syntheticChatExecutionState() M {
	state, problem := chatExecutionPlanCandidate(M{"execution_plan": []M{{"id": "synthetic_batch", "title": "Execute synthetic task", "expected_result": "Synthetic task result is verified"}}}, M{})
	if problem != "" {
		panic(problem)
	}
	return state
}

// Old executor fixtures supply canned scripts. Adapt those fixtures explicitly
// to the plan-first wire exchange, without invoking their script callback twice.
// Protocol tests use chatWorkflowModel directly and observe every model call.
func chatWorkflowProgramModel(t *testing.T, s *Server, respond func(M) any, policies ...func(M) any) {
	var mu sync.Mutex
	pending := map[string]M{}
	chatWorkflowModel(t, s, func(input M) any {
		mu.Lock()
		defer mu.Unlock()
		key := hash(input["user_request"])
		var answer any
		if p := pending[key]; p != nil && str(input, "pipeline_phase") == "execution" && !boolean(input, "program_verified") {
			answer = p
			delete(pending, key)
		} else {
			answer = respond(input)
		}
		p, ok := answer.(M)
		if !ok || p["action"] != "program" {
			return answer
		}
		p = workflowClone(p)
		if str(input, "pipeline_phase") == "planning" {
			steps := workflowRecords(p["execution_plan"])
			if len(steps) == 0 {
				steps = workflowRecords(syntheticChatExecutionState()["steps"])
			}
			if str(p, "execution_step_id") == "" {
				p["execution_step_id"] = steps[0]["id"]
			}
			pending[key] = p
			return M{"action": "plan", "understanding": p["understanding"], "execution_plan": steps}
		}
		if str(p, "execution_step_id") == "" {
			p["execution_step_id"] = obj(input, "execution_step")["id"]
		}
		if str(p, "execution_step_id") == "synthetic_batch" && p["step_complete"] == nil {
			// continue_execution in the old fixture means its one logical step
			// still needs more data/scripts, not that the whole goal is complete.
			p["step_complete"] = !boolean(p, "continue_execution")
		}
		return p
	}, policies...)
}

// A program returned by the final assessment replaces the remaining plan, so
// its contract also requires the new plan, its first step and the reason.
func syntheticFinalReplan(decision M) M {
	decision = workflowClone(decision)
	decision["execution_plan"] = workflowRecords(syntheticChatExecutionState()["steps"])
	decision["execution_step_id"] = "synthetic_batch"
	decision["replan_reason"] = "Synthetic result requires one more step"
	return decision
}
