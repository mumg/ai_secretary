package server

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/store"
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
	answer       M
	seen         map[string]bool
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
			calls = append(calls, M{"tool_id": call["tool_id"], "arguments": obj(call, "arguments"), "require_review": call["require_review"]})
		}
		return calls
	case "search":
		return []M{{"tool_id": "core.tools.search", "arguments": M{"query": decision["query"]}}}
	}
	return []M{{"tool_id": decision["tool_id"], "arguments": obj(decision, "arguments"), "require_review": decision["require_review"]}}
}

// chatLegacyProgram declares every call: known contracts statically, other
// tools through a search receipt, exactly as a planner would.
func chatLegacyProgram(input, decision M, calls []M, step string) M {
	declarations, code, budget := []M{}, "const results=[];\n", 0
	parallel := decision["action"] == "parallel"
	batch := []string{}
	for i, call := range calls {
		id := str(call, "tool_id")
		stepID := fmt.Sprintf("call%d", i)
		tool := chatProgramTool(workflowRecords(input["tools"]), id)
		args := string(workflowJSON(obj(call, "arguments")))
		if tool != nil {
			declarations = append(declarations, M{"step_id": stepID, "tool_id": id, "side_effects": boolean(tool, "side_effects"), "expected_result": "Synthetic result", "max_calls": 1, "require_review": boolean(call, "require_review")})
			if parallel {
				batch = append(batch, fmt.Sprintf(`{tool:%q,arguments:%s,options:{step_id:%q}}`, id, args, stepID))
			} else {
				code += fmt.Sprintf("results.push({tool_id:%q,arguments:%s,result:await tools.call(%q,%s,{step_id:%q})});\n", id, args, id, args, stepID)
			}
			budget++
			continue
		}
		search := fmt.Sprintf("search%d", i)
		declarations = append(declarations,
			M{"step_id": search, "tool_id": "core.tools.search", "side_effects": false, "expected_result": "Contract", "max_calls": 1, "require_review": false},
			M{"step_id": stepID, "tool_id": "", "tool_query": id, "side_effects": true, "expected_result": "Synthetic result", "max_calls": 1, "require_review": boolean(call, "require_review")})
		if parallel {
			code += fmt.Sprintf("const found%d=await tools.search(%q,{step_id:%q});const tool%d=(found%d.items||[]).find(t=>t.id===%q);assert(tool%d,\"contract found\");\n", i, id, search, i, i, id, i)
			batch = append(batch, fmt.Sprintf(`{tool:tool%d.id,arguments:%s,options:{step_id:%q}}`, i, args, stepID))
		} else {
			code += fmt.Sprintf("{const found=await tools.search(%q,{step_id:%q});const tool=(found.items||[]).find(t=>t.id===%q);assert(tool,\"contract found\");results.push({tool_id:%q,arguments:%s,result:await tools.call(tool.id,%s,{step_id:%q})});}\n", id, search, id, id, args, args, stepID)
		}
		budget += 2
	}
	if parallel {
		code += fmt.Sprintf("const values=await tools.parallel([%s]);const calls=%s;for(let i=0;i<values.length;i++)results.push({tool_id:calls[i].tool_id,arguments:calls[i].arguments,result:values[i]});\n", strings.Join(batch, ","), workflowJSON(calls))
	}
	code += "return {model_output:{legacy:results}};"
	understanding := obj(decision, "understanding")
	if len(understanding) == 0 {
		understanding = M{"goal": input["user_request"], "completion_criteria": []string{"Return the synthetic requested result"}, "scope": []string{"Only the synthetic user request"}}
	}
	title := str(decision, "current_step")
	if title == "" {
		title = "Execute the synthetic action"
	}
	return M{"action": "program", "mode": "batch", "understanding": understanding, "plan": []string{title}, "current_step": title,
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
	if task.seen == nil {
		task.seen = map[string]bool{}
	}
	if phase == "planning" && len(obj(input, "program_result")) == 0 && len(obj(input, "program_error")) == 0 {
		for _, row := range workflowRecords(input["observations"]) {
			if row["status"] == "FAILED" {
				key := "run:" + str(row, "run_id")
				if !task.seen[key] {
					task.observations = append(task.observations, workflowClone(row))
					task.seen[key] = true
				}
			}
		}
	}
	if str(obj(input, "program_error"), "class") == "conditions_changed" {
		for _, actual := range workflowRecords(input["observations"]) {
			key := "run:" + str(actual, "run_id")
			if actual["status"] != "COMPLETED" || !validUUID(str(actual, "run_id")) || task.seen[key] {
				continue
			}
			for _, call := range task.calls {
				if call["tool_id"] == actual["tool_id"] {
					task.observations = append(task.observations, a.observation(actual, input))
					task.seen[key] = true
					break
				}
			}
		}
	}
	for _, row := range workflowRecords(input["observations"]) {
		if row["status"] != "invalid_understanding" && row["status"] != "invalid_completion" {
			continue
		}
		key := "feedback:" + hash(row)
		if !task.seen[key] {
			task.observations = append(task.observations, workflowClone(row))
			task.seen[key] = true
		}
	}
	if boolean(input, "program_verified") {
		if task.seen == nil {
			task.seen = map[string]bool{}
		}
		resultKey := hash(obj(input, "program_result")["artifact"])
		if !task.seen[resultKey] {
			location, err := time.LoadLocation(str(input, "timezone"))
			if err != nil {
				location = time.UTC
			}
			for _, row := range workflowRecords(a.modelOutput(input)["legacy"]) {
				result := toolTimeValue(row["result"], location)
				observation := M{"tool_id": row["tool_id"], "arguments": row["arguments"], "status": "COMPLETED", "result": result, "timezone": location.String(), "calendar_dates": toolCalendarDates(result, location, "ru")}
				for _, actual := range workflowRecords(input["observations"]) {
					if actual["tool_id"] == row["tool_id"] && actual["status"] == "COMPLETED" {
						observation = a.observation(actual, input)
						observation["arguments"] = row["arguments"]
					}
				}
				task.observations = append(task.observations, observation)
				task.seen["run:"+str(observation, "run_id")] = true
			}
			task.seen[resultKey] = true
		}
		if task.answer != nil {
			answer := task.answer
			task.answer = nil
			return answer
		}
	} else if failure := obj(input, "program_error"); len(failure) > 0 && str(failure, "class") != "goal" && str(failure, "class") != "conditions_changed" {
		messages := []string{str(failure, "message")}
		for _, tool := range workflowRecords(failure["tool_failures"]) {
			messages = append(messages, stringsArray(tool["messages"])...)
		}
		problem := strings.Join(messages, "; ")
		for _, call := range task.calls {
			task.observations = append(task.observations, M{"tool_id": call["tool_id"], "arguments": call["arguments"], "status": "FAILED", "error": problem, "errors": []M{{"error": problem}}})
		}
	}
	emulated := workflowClone(input)
	emulated["observations"] = task.observations
	if len(obj(input, "understanding")) == 0 {
		emulated["phase"] = "interpret"
	}
	if failure := obj(input, "program_error"); len(failure) > 0 && str(obj(emulated, "execution_progress"), "warning") == "" {
		obj(emulated, "execution_progress")["warning"] = failure["message"]
	}
	answer := respond(emulated)
	decision, legacy := chatLegacyDecision(answer)
	if !legacy {
		if decision, ok := answer.(M); ok && decision["action"] == "answer" && len(obj(input, "program_error")) > 0 {
			// The removed executor could conclude immediately after a rejected
			// call. Complete a real read-only correction before its final verdict
			// in the current kernel; never re-execute the rejected external action.
			task.answer = decision
			p := syntheticChatProgram()
			understanding := input["understanding"]
			if len(obj(decision, "understanding")) > 0 {
				understanding = decision["understanding"]
			}
			p["understanding"], p["execution_step_id"] = understanding, obj(input, "execution_step")["id"]
			p["program"] = `const checked=await tools.call("core.chat_context.list",{});return {model_output:{legacy:[]}};`
			p["declarations"] = []M{{"step_id": "check", "tool_id": "core.chat_context.list", "side_effects": false, "expected_result": "Current working state checked", "max_calls": 1, "require_review": false}}
			p["assertions"] = []string{"Array.isArray(checked.items)"}
			return p
		}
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

// Legacy canned fixtures inspect full tool observations. The current protocol
// projects large results into a versioned artifact instead of copying bodies
// into model input. Resolve that actual saved output only in this test adapter;
// native program/protocol fixtures still receive the original wire projection.
func (a *chatLegacyAdapter) modelOutput(input M) M {
	result := obj(input, "program_result")
	output := obj(result, "model_output")
	if !boolean(output, "truncated") {
		return output
	}
	ref := obj(result, "artifact")
	row, err := store.One(context.Background(), a.server.Pool, `SELECT value#>'{result,model_output}' AS model_output FROM chat_context_items WHERE id=$1 AND revision=$2`, ref["id"], ref["revision"])
	check(err)
	return obj(row, "model_output")
}

func (a *chatLegacyAdapter) observation(actual, input M) M {
	row := workflowClone(actual)
	if ref := obj(actual, "artifact"); validUUID(str(ref, "id")) {
		saved, err := store.Rows(context.Background(), a.server.Pool, `SELECT value->'result' AS result,value->'arguments' AS arguments FROM chat_context_items WHERE id=$1 AND revision=$2`, ref["id"], ref["revision"])
		check(err)
		if len(saved) == 1 {
			row["result"], row["arguments"] = saved[0]["result"], saved[0]["arguments"]
		} else if validUUID(str(actual, "run_id")) {
			// A just-collected artifact may still be in the worker transaction;
			// its completed child already committed the same underlying result.
			child, err := store.One(context.Background(), a.server.Pool, `SELECT output->'context' AS context FROM wf_runs WHERE id=$1`, actual["run_id"])
			check(err)
			context := obj(child, "context")
			row["result"] = context["tool_result"]
			switch row["tool_id"] {
			case "core.create_task":
				row["result"] = context["created_task"]
			case "core.create_assignment":
				row["result"] = context["created_assignment"]
			case "core.address_book.search":
				row["result"] = context["address_book"]
			}
		}
	}
	if row["tool_id"] == "core.review" && validUUID(str(row, "run_id")) && obj(row, "result")["status"] != "APPROVED" && obj(row, "result")["status"] != "REJECTED" {
		reviews, err := store.Rows(context.Background(), a.server.Pool, `SELECT state,answer,envelope FROM wf_reviews WHERE run_id=$1 AND state IN ('APPROVED','REJECTED') ORDER BY created_at DESC LIMIT 1`, row["run_id"])
		check(err)
		if len(reviews) > 0 {
			row["result"] = reviewDecisionResult(obj(reviews[0], "answer"), str(reviews[0], "state"))
			if proposal := obj(obj(reviews[0], "envelope"), "context")["review_proposal"]; proposal != nil {
				obj(row, "result")["proposal"] = proposal
			}
		}
	}
	location, err := time.LoadLocation(str(input, "timezone"))
	if err != nil {
		location = time.UTC
	}
	row["result"] = toolTimeValue(row["result"], location)
	row["timezone"], row["calendar_dates"] = location.String(), toolCalendarDates(row["result"], location, "ru")
	return row
}

// Batch policy carries declarations; old fixtures inspect one concrete tool.
// Populate their view from the exact call that this adapter generated.
func (a *chatLegacyAdapter) policyInput(input M) M {
	a.mu.Lock()
	defer a.mu.Unlock()
	task := a.tasks[hash(input["user_request"])]
	if task == nil || len(obj(input, "tool")) > 0 || len(workflowRecords(input["static_effects"])) != 1 {
		return input
	}
	id := str(workflowRecords(input["static_effects"])[0], "tool_id")
	for _, call := range task.calls {
		if call["tool_id"] == id {
			input = workflowClone(input)
			input["tool"], input["arguments"] = M{"id": id}, call["arguments"]
			break
		}
	}
	return input
}

func (a *chatLegacyAdapter) plan(task *chatLegacyTask, input, decision M) M {
	task.steps++
	task.calls = chatLegacyCalls(decision)
	step := fmt.Sprintf("legacy_%d", task.steps)
	task.pending = chatLegacyProgram(input, decision, task.calls, step)
	return M{"action": "plan", "understanding": task.pending["understanding"], "execution_plan": []M{{"id": step, "title": task.pending["current_step"], "expected_result": "Synthetic result"}}}
}
