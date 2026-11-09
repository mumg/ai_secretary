package server

import (
	"fmt"
	"strings"
)

// The task plan survives individual scripts, context enrichment and worker
// restarts. A script can complete only the current step, never an arbitrary one.
func chatExecutionPlanCandidate(decision, agent M) (M, string) {
	previous := obj(agent, "execution_plan")
	raw, supplied := decision["execution_plan"]
	if !supplied {
		return workflowClone(previous), ""
	}
	steps := workflowRecords(raw)
	if len(steps) == 0 || len(steps) > 100 {
		return nil, "execution_plan must contain 1–100 steps"
	}
	seen := map[string]bool{}
	for _, step := range steps {
		id := str(step, "id")
		if !chatProgramArtifactKey.MatchString(id) || seen[id] {
			return nil, "execution_plan step IDs must be unique identifiers"
		}
		seen[id] = true
		if strings.TrimSpace(str(step, "title")) == "" || len([]rune(str(step, "title"))) > 500 || strings.TrimSpace(str(step, "expected_result")) == "" || len([]rune(str(step, "expected_result"))) > 2000 {
			return nil, "each execution_plan step needs a title and expected_result"
		}
	}
	reason := strings.TrimSpace(str(decision, "replan_reason"))
	if len(previous) > 0 {
		if hash(previous["steps"]) == hash(steps) && (reason == "" || chatExecutionPlanCurrent(previous) != nil) {
			return workflowClone(previous), ""
		}
		if reason == "" {
			return nil, "changing the accepted execution_plan requires replan_reason; reading data or skills alone is enrichment, not replanning"
		}
	}
	cursor, completed := 0, []M{}
	// A revised unfinished plan may retain its completed prefix or omit it.
	// Completed IDs cannot become new work simply by renaming their titles.
	if chatExecutionPlanCurrent(previous) != nil {
		finished := map[string]M{}
		for index, step := range workflowRecords(previous["steps"]) {
			if index < int(num(previous, "cursor")) {
				finished[str(step, "id")] = step
			}
		}
		for index, step := range steps {
			id := str(step, "id")
			if old := finished[id]; old != nil {
				if hash(old) != hash(step) || index != cursor {
					return nil, fmt.Sprintf("execution_plan step %q is already completed; omit it or retain the unchanged completed prefix. For a necessary repair use a new step ID and replan_reason", id)
				}
				cursor++
				for _, result := range workflowRecords(previous["completed"]) {
					if str(result, "step_id") == id {
						completed = append(completed, workflowClone(result))
					}
				}
			}
		}
	}
	generation := num(previous, "generation") + 1
	return M{"steps": steps, "cursor": cursor, "completed": completed, "generation": generation, "revision": hash(M{"steps": steps, "generation": generation}), "reason": reason}, ""
}

func chatExecutionPlanCurrent(state M) M {
	steps := workflowRecords(state["steps"])
	i := int(num(state, "cursor"))
	if i < 0 || i >= len(steps) {
		return nil
	}
	return steps[i]
}

func chatExecutionPlanProgramProblem(plan, state M) string {
	if len(state) == 0 { // Compatibility with previously accepted batch programs.
		return ""
	}
	step := chatExecutionPlanCurrent(state)
	if step == nil {
		return "execution_plan is exhausted: assess the goal and supply a new plan with replan_reason if work remains"
	}
	if plan["execution_step_id"] != step["id"] {
		return fmt.Sprintf("execute only the current execution_step_id: %s; received %q. Keep the accepted cursor; do not restart completed steps. For a necessary repair supply a revised remaining plan with replan_reason", str(step, "id"), str(plan, "execution_step_id"))
	}
	return ""
}

func (q *request) chatExecutionPlanCommit(state, agent, original M) {
	if len(state) == 0 {
		return
	}
	previous := obj(agent, "execution_plan")
	if previous["revision"] != state["revision"] {
		kind, title := "execution_plan_created", "План выполнения принят"
		if len(previous) > 0 {
			kind, title = "execution_plan_revised", "План выполнения пересмотрен"
			// Replanning sets the permission flags again at the goal review.
			chatResetPermissions(agent)
			// Retain compact evidence of old plans, not source bodies.
			history := append(workflowRecords(agent["execution_plan_history"]), workflowClone(previous))
			agent["execution_plan_history"] = history[max(0, len(history)-16):]
		}
		q.chatActivity(original["id"], newID(), kind, title, state)
	}
	agent["execution_plan"] = state
	delete(agent, "replan_request")
	agent["program_in_progress"] = true
	if step := chatExecutionPlanCurrent(state); step != nil {
		agent["current_step"] = step["title"]
	}
	titles := []string{}
	for _, step := range workflowRecords(state["steps"]) {
		titles = append(titles, str(step, "title"))
	}
	q.exec(`UPDATE chat_requests SET agent_plan=$2 WHERE id=$1`, original["id"], workflowJSON(titles))
}

func (q *request) chatExecutionPlanAccept(decision, agent, original, current M) string {
	state, problem := chatExecutionPlanCandidate(decision, agent)
	if problem != "" {
		return problem
	}
	if len(state) == 0 {
		return "action=plan requires execution_plan"
	}
	understanding := chatRetainedUnderstanding(agent, current)
	if understanding == nil {
		understanding = obj(decision, "understanding")
	}
	if _, problem := chatReferencedContext(original["history"], understanding); problem != "" {
		return problem
	}
	// A plan may replace an errored or completed script, never one still running.
	p := obj(agent, "program")
	if len(p) > 0 && !boolean(p, "verified") && len(obj(p, "error")) == 0 {
		return "cannot replace an executing script with a plan"
	}
	if len(p) > 0 {
		if len(obj(p, "error")) > 0 {
			agent["program_pending_corrections"] = p["corrections"]
		}
		q.chatProgramContinue(agent, original, str(decision, "replan_reason"), false)
	}
	agent["understanding"], agent["understanding_updates"] = understanding, hash(current["user_updates"])
	q.chatSaveTaskUnderstanding(original, understanding)
	q.chatExecutionPlanCommit(state, agent, original)
	delete(agent, "decision_error")
	chatResolveRejectedDecisions(agent)
	return ""
}

// Called only after runtime assertions, contracts and declared calls passed.
// Enrichment keeps the cursor; completing the last step enables goal review.
func (q *request) chatExecutionPlanAdvance(agent, original M) bool {
	state, p := obj(agent, "execution_plan"), obj(agent, "program")
	if len(state) == 0 {
		return false
	}
	if !boolean(p, "execution_step_recorded") {
		step := chatExecutionPlanCurrent(state)
		if step == nil || obj(p, "plan")["execution_step_id"] != step["id"] {
			q.chatProgramError(p, original, "program", "Программа не соответствует текущему шагу сохранённого плана", nil)
			return true
		}
		complete := true
		if value, exists := obj(p, "plan")["step_complete"]; exists {
			complete, _ = value.(bool)
		}
		p["execution_step_recorded"] = true
		if complete {
			state["completed"] = append(workflowRecords(state["completed"]), M{"step_id": step["id"], "artifact": p["result_artifact"], "model_output": p["model_output"]})
			state["cursor"] = num(state, "cursor") + 1
			q.chatActivity(original["id"], newID(), "execution_step_completed", "Шаг плана выполнен", M{"plan_revision": state["revision"], "step_id": step["id"], "artifact": p["result_artifact"]})
		} else {
			q.chatActivity(original["id"], newID(), "execution_step_enriched", "Данные текущего шага дополнены", M{"plan_revision": state["revision"], "step_id": step["id"], "artifact": p["result_artifact"]})
		}
	}
	if step := chatExecutionPlanCurrent(state); step != nil {
		q.chatProgramContinue(agent, original, "", false)
		agent["current_step"] = step["title"]
		return true
	}
	return false
}
