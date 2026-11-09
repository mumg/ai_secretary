package server

import (
	"fmt"
	"sync"
)

// chatLegacyAdapter runs fixtures written for the removed step-by-step executor
// through the real program pipeline. A fixture still answers with
// action=call/parallel/search and reads tool results from observations; the
// adapter turns each such decision into an accepted plan and a declared
// program, executes it through the kernel, and returns the actual results to
// the fixture as step observations. Tests that never return a legacy action
// receive the original model input unchanged.
type chatLegacyAdapter struct {
	mu     sync.Mutex
	tasks  map[string]*chatLegacyTask
	server *Server
}

// Servers whose fixtures must reach the kernel with the raw legacy action,
// for example to prove that stepwise execution is rejected.
var chatLegacyRawServers sync.Map

func chatWorkflowRejectLegacy(s *Server) {
	chatLegacyRawServers.Store(s, true)
}

type chatLegacyTask struct {
	observations []M
	pending      M
	calls        []M
	steps        int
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
			calls = append(calls, M{"tool_id": call["tool_id"], "arguments": obj(call, "arguments")})
		}
		return calls
	case "search":
		return []M{{"tool_id": "core.tools.search", "arguments": M{"query": decision["query"]}}}
	}
	return []M{{"tool_id": decision["tool_id"], "arguments": obj(decision, "arguments")}}
}

// chatLegacyProgram declares every call: known contracts statically, other
// tools through a search receipt, exactly as a planner would.
func chatLegacyProgram(input, decision M, calls []M, step string) M {
	declarations, code, budget := []M{}, "const results=[];\n", 0
	for i, call := range calls {
		id := str(call, "tool_id")
		stepID := fmt.Sprintf("call%d", i)
		tool := chatProgramTool(workflowRecords(input["tools"]), id)
		args := string(workflowJSON(obj(call, "arguments")))
		if tool != nil {
			declarations = append(declarations, M{"step_id": stepID, "tool_id": id, "side_effects": boolean(tool, "side_effects"), "expected_result": "Synthetic result", "max_calls": 1, "require_review": false})
			code += fmt.Sprintf("results.push({tool_id:%q,arguments:%s,result:await tools.call(%q,%s,{step_id:%q})});\n", id, args, id, args, stepID)
			budget++
			continue
		}
		search := fmt.Sprintf("search%d", i)
		declarations = append(declarations,
			M{"step_id": search, "tool_id": "core.tools.search", "side_effects": false, "expected_result": "Contract", "max_calls": 1, "require_review": false},
			M{"step_id": stepID, "tool_id": "", "tool_query": id, "side_effects": true, "expected_result": "Synthetic result", "max_calls": 1, "require_review": false})
		code += fmt.Sprintf("{const found=await tools.search(%q,{step_id:%q});const tool=(found.items||[]).find(t=>t.id===%q);assert(tool,\"contract found\");results.push({tool_id:%q,arguments:%s,result:await tools.call(tool.id,%s,{step_id:%q})});}\n", id, search, id, id, args, args, stepID)
		budget += 2
	}
	code += "return {model_output:{legacy:results}};"
	understanding := obj(decision, "understanding")
	if len(understanding) == 0 {
		understanding = M{"goal": input["user_request"], "completion_criteria": []string{"Return the synthetic requested result"}, "scope": []string{"Only the synthetic user request"}}
	}
	return M{"action": "program", "mode": "batch", "understanding": understanding, "plan": []string{"Execute the synthetic action"}, "current_step": "Execute the synthetic action",
		"program": code, "declarations": declarations, "assertions": []string{"true"}, "call_budget": budget, "execution_step_id": step, "step_complete": true}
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
	key := hash(input["user_request"])
	task := a.tasks[key]
	if task == nil {
		answer := respond(input)
		decision, legacy := chatLegacyDecision(answer)
		if !legacy || str(input, "pipeline_phase") == "" {
			return answer
		}
		task = &chatLegacyTask{}
		a.tasks[key] = task
		return a.plan(task, input, decision)
	}
	phase := str(input, "pipeline_phase")
	if task.pending != nil && phase == "execution" && !boolean(input, "program_verified") {
		p := task.pending
		task.pending = nil
		return p
	}
	if boolean(input, "program_verified") {
		for _, row := range workflowRecords(obj(obj(input, "program_result"), "model_output")["legacy"]) {
			task.observations = append(task.observations, M{"tool_id": row["tool_id"], "arguments": row["arguments"], "status": "COMPLETED", "result": row["result"]})
		}
	} else if len(obj(input, "program_error")) > 0 {
		failure := obj(input, "program_error")
		for _, call := range task.calls {
			task.observations = append(task.observations, M{"tool_id": call["tool_id"], "arguments": call["arguments"], "status": "FAILED", "errors": []M{{"error": fmt.Sprint(failure["message"], " ", failure["error"])}}})
		}
	}
	emulated := workflowClone(input)
	emulated["observations"] = task.observations
	answer := respond(emulated)
	decision, legacy := chatLegacyDecision(answer)
	if !legacy {
		return answer
	}
	if phase == "planning" {
		return a.plan(task, input, decision)
	}
	task.steps++
	task.calls = chatLegacyCalls(decision)
	step := fmt.Sprintf("legacy_%d", task.steps)
	p := chatLegacyProgram(input, decision, task.calls, step)
	if boolean(input, "program_verified") || len(obj(input, "program_error")) > 0 {
		// The next action replaces the remaining plan with one more step.
		p["execution_plan"] = []M{{"id": step, "title": "Execute the next synthetic action", "expected_result": "Synthetic result"}}
		p["replan_reason"] = "The synthetic fixture requested another action"
		if !boolean(input, "program_verified") {
			p["execution_step_id"] = obj(input, "execution_step")["id"]
			delete(p, "execution_plan")
			delete(p, "replan_reason")
		}
		return p
	}
	p["execution_step_id"] = obj(input, "execution_step")["id"]
	return p
}

func (a *chatLegacyAdapter) plan(task *chatLegacyTask, input, decision M) M {
	task.steps++
	task.calls = chatLegacyCalls(decision)
	step := fmt.Sprintf("legacy_%d", task.steps)
	task.pending = chatLegacyProgram(input, decision, task.calls, step)
	return M{"action": "plan", "understanding": task.pending["understanding"], "execution_plan": []M{{"id": step, "title": "Execute the synthetic action", "expected_result": "Synthetic result"}}}
}
