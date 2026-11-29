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

func syntheticChatUnderstanding() M {
	return M{"goal": "Прочитать каталог возможностей", "completion_criteria": []string{"Каталог прочитан"}, "scope": []string{"Только чтение"}}
}

// One read-only batch that completes the synthetic step.
func syntheticChatBatch() M {
	return M{"action": "batch", "execution_step_id": "synthetic_batch", "current_step": "Прочитать каталог", "calls": []M{{"tool_id": "core.application.capabilities", "arguments": M{"section": "plugins", "limit": 20}}}, "step_complete": true, "step_result": "Каталог плагинов прочитан"}
}

// Step fixtures supply canned batches. Adapt them to the plan-first wire
// exchange: planning receives the plan, the first execution decision the batch.
// Protocol tests use chatWorkflowModel directly and observe every model call.
func chatWorkflowStepModel(t *testing.T, s *Server, respond func(M) any, policies ...func(M) any) {
	var mu sync.Mutex
	pending := map[string]M{}
	chatWorkflowModel(t, s, func(input M) any {
		mu.Lock()
		defer mu.Unlock()
		key := hash(input["user_request"])
		var answer any
		if p := pending[key]; p != nil && str(input, "pipeline_phase") == "execution" {
			answer = p
			delete(pending, key)
		} else {
			answer = respond(input)
		}
		p, ok := answer.(M)
		if !ok || p["action"] != "batch" {
			return answer
		}
		p = workflowClone(p)
		if str(input, "pipeline_phase") == "planning" {
			steps := workflowRecords(syntheticChatExecutionState()["steps"])
			understanding := p["understanding"]
			if understanding == nil {
				understanding = syntheticChatUnderstanding()
			}
			delete(p, "understanding")
			if str(p, "execution_step_id") == "" {
				p["execution_step_id"] = steps[0]["id"]
			}
			pending[key] = p
			return M{"action": "plan", "understanding": understanding, "execution_plan": steps}
		}
		if str(p, "execution_step_id") == "" {
			p["execution_step_id"] = obj(input, "execution_step")["id"]
		}
		if p["step_complete"] == nil {
			p["step_complete"] = true
		}
		return p
	}, policies...)
}

// The final assessment replaces the exhausted plan with a new one.
func syntheticFinalReplan(understanding M) M {
	steps := workflowRecords(syntheticChatExecutionState()["steps"])
	for _, step := range steps {
		step["agent"] = nil
	}
	return M{"action": "plan", "understanding": understanding, "execution_plan": steps, "replan_reason": "Synthetic result requires one more step"}
}

func structureProperty(shape M, names ...string) M {
	for _, name := range names {
		if name == "*" {
			shape = obj(shape, "items")
		} else {
			shape = obj(obj(shape, "properties"), name)
		}
	}
	return shape
}
