package server

import (
	"fmt"
	"sync"
)

// chatLegacyAdapter runs fixtures written for the earlier step-by-step
// executor through the plan pipeline. A fixture still answers with
// action=call/parallel/search/answer and reads tool results from observations.
// Each legacy action becomes one plan step completed by a single batch, so the
// next fixture call is the final assessment, exactly as before; a further
// action there adds one more step. Tests that never return a legacy action
// receive the original model input unchanged.
type chatLegacyAdapter struct {
	mu     sync.Mutex
	tasks  map[string]*chatLegacyTask
	server *Server
}

// Servers whose fixtures must reach the kernel with the raw legacy action,
// for example to prove that plain action=call is rejected.
var chatLegacyRawServers sync.Map

func chatWorkflowRejectLegacy(s *Server) {
	chatLegacyRawServers.Store(s, true)
}

type chatLegacyTask struct {
	pending M // batch of the plan accepted by the previous response
	answer  M // final answer held until the plan assessment
	steps   int
}

func chatLegacyDecision(answer any) (M, bool) {
	decision, ok := answer.(M)
	if !ok {
		return nil, false
	}
	switch str(decision, "action") {
	case "call", "parallel", "search":
		return decision, true
	}
	return nil, false
}

func chatLegacyCalls(decision M) []M {
	switch str(decision, "action") {
	case "parallel":
		calls := []M{}
		for _, call := range workflowRecords(decision["calls"]) {
			calls = append(calls, pick(call, "tool_id", "arguments", "require_review"))
		}
		return calls
	case "search":
		return []M{{"tool_id": "core.tools.search", "arguments": M{"query": decision["query"]}}}
	}
	return []M{pick(decision, "tool_id", "arguments", "require_review")}
}

func chatLegacyBatch(decision M, step string) M {
	batch := M{"action": "batch", "execution_step_id": step, "calls": chatLegacyCalls(decision), "step_complete": true, "step_result": "Synthetic action executed"}
	if current := str(decision, "current_step"); current != "" {
		batch["current_step"] = current
	}
	return batch
}

func chatLegacyUnderstanding(input, decision M) M {
	if understanding := obj(decision, "understanding"); len(understanding) > 0 {
		return understanding
	}
	if understanding := obj(input, "understanding"); len(understanding) > 0 {
		return understanding
	}
	return M{"goal": input["user_request"], "completion_criteria": []string{"Return the synthetic requested result"}, "scope": []string{"Only the synthetic user request"}}
}

func (a *chatLegacyAdapter) respond(input M, respond func(M) any) any {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tasks == nil {
		a.tasks = map[string]*chatLegacyTask{}
	}
	if _, raw := chatLegacyRawServers.Load(a.server); raw {
		return respond(input)
	}
	phase := str(input, "pipeline_phase")
	key := hash(input["user_request"])
	task := a.tasks[key]
	if task != nil && task.pending != nil && phase == "execution" {
		p := task.pending
		task.pending = nil
		p["execution_step_id"] = obj(input, "execution_step")["id"]
		return p
	}
	if task != nil && task.answer != nil && phase == "assessment" {
		answer := task.answer
		task.answer = nil
		return answer
	}
	emulated := workflowClone(input)
	if len(obj(input, "understanding")) == 0 {
		emulated["phase"] = "interpret"
	}
	answer := respond(emulated)
	decision, legacy := chatLegacyDecision(answer)
	if phase == "" {
		return answer
	}
	if !legacy {
		final, ok := answer.(M)
		if !ok || final["action"] != "answer" || phase != "execution" || task == nil || str(obj(final, "completion"), "status") == "blocked" {
			return answer
		}
		// The earlier executor answered right after its last tool result. The
		// plan first completes its step, then the assessment receives the answer.
		task.answer = final
		result := bounded(str(final, "answer"), 4000)
		if result == "" {
			result = "Synthetic step completed"
		}
		return M{"action": "batch", "execution_step_id": obj(input, "execution_step")["id"], "calls": []M{}, "step_complete": true, "step_result": result}
	}
	if task == nil {
		task = &chatLegacyTask{}
		a.tasks[key] = task
	}
	if phase == "execution" {
		return chatLegacyBatch(decision, str(obj(input, "execution_step"), "id"))
	}
	// Planning and the final assessment accept one more step for the action.
	task.steps++
	step := fmt.Sprintf("legacy_%d", task.steps)
	task.pending = chatLegacyBatch(decision, step)
	title := str(decision, "current_step")
	if title == "" {
		title = "Execute the synthetic action"
	}
	plan := M{"action": "plan", "understanding": chatLegacyUnderstanding(input, decision), "execution_plan": []M{{"id": step, "title": title, "expected_result": "Synthetic result"}}}
	if len(obj(input, "execution_plan")) > 0 {
		plan["replan_reason"] = "The synthetic fixture requested another action"
	}
	return plan
}
