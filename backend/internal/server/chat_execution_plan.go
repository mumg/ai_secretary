package server

import (
	"fmt"
	"strings"
)

// The task plan survives individual batches, context enrichment and worker
// restarts. A batch can complete only the current step, never an arbitrary one.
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
		if !chatStepIDPattern.MatchString(id) || seen[id] {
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

// Revisions may omit completed steps. Keep their receipts as evidence even
// when those steps no longer appear in the active plan.
func chatConfirmedSteps(agent M) []M {
	plans := append([]M{}, workflowRecords(agent["execution_plan_history"])...)
	plans = append(plans, obj(agent, "execution_plan"))
	var confirmed []M
	seen := stringSet{}
	for _, plan := range plans {
		titles := map[string]string{}
		for _, step := range workflowRecords(plan["steps"]) {
			titles[str(step, "id")] = str(step, "title")
		}
		for _, result := range workflowRecords(plan["completed"]) {
			if result["verified"] == false {
				continue
			}
			key := hash(result)
			if seen[key] {
				continue
			}
			seen[key] = true
			receipt := pick(result, "step_id", "agent_runs")
			receipt["title"] = titles[str(result, "step_id")]
			receipt["result"] = bounded(str(result, "result"), 800)
			if ref := obj(result, "artifact"); len(ref) > 0 {
				receipt["artifact"] = pick(ref, "id", "revision", "file_id", "source_run_id")
			}
			confirmed = append(confirmed, receipt)
		}
	}
	return confirmed
}

func chatExecutionPlanStepProblem(decision, state M) string {
	step := chatExecutionPlanCurrent(state)
	if step == nil {
		return "execution_plan is exhausted: assess the goal and supply a new plan with replan_reason if work remains"
	}
	if decision["execution_step_id"] != step["id"] {
		return fmt.Sprintf("execute only the current execution_step_id: %s; received %q. Keep the accepted cursor; do not restart completed steps. For a necessary repair supply a revised remaining plan with replan_reason", str(step, "id"), str(decision, "execution_step_id"))
	}
	return ""
}

func (q *request) chatExecutionPlanCommit(state, agent, original M) {
	if len(state) == 0 {
		return
	}
	previous := obj(agent, "execution_plan")
	if previous["revision"] == state["revision"] && len(obj(agent, "replan_request")) == 0 {
		// An unchanged acknowledgement must not erase a verified checkpoint
		// or turn its goal assessment back into execution of the same plan.
		return
	}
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
	delete(agent, "step_batch")
	delete(agent, "step_problem")
	delete(agent, "batch_continuation")
	delete(agent, "batch_verification")
	delete(agent, "batch_checkpoint")
	delete(agent, "batch_assessment_ready")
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
	if problem := q.chatRequiredSkillsProblem(agent); problem != "" {
		return problem
	}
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
	// Calls of an unfinished batch keep running; their results become
	// observations and no longer complete a step of the replaced plan.
	agent["understanding"], agent["understanding_updates"] = understanding, hash(current["user_updates"])
	q.chatSaveTaskUnderstanding(original, understanding)
	q.chatExecutionPlanCommit(state, agent, original)
	delete(agent, "decision_error")
	chatResolveRejectedDecisions(agent)
	return ""
}

// Retire only an old, empty verification envelope for a core-rendered text
// reply. There are no dispatched or reused calls to settle or effects to infer.
func chatRetireLegacyReplyBatch(agent M) bool {
	batch := obj(agent, "step_batch")
	state := obj(agent, "execution_plan")
	step := chatExecutionPlanCurrent(state)
	if len(batch) == 0 || batch["step_id"] != step["id"] || batch["plan_revision"] != state["revision"] || obj(batch, "finish")["action"] != "verify" || len(stringsArray(batch["run_ids"])) > 0 || len(workflowRecords(batch["reused_reads"])) > 0 || num(batch, "invalid_calls") > 0 {
		return false
	}
	probe := workflowClone(agent)
	delete(probe, "step_batch")
	if !chatLegacyMarkdownReplyAssessment(probe) {
		return false
	}
	history := append(workflowRecords(agent["retired_reply_batches"]), workflowClone(batch))
	agent["retired_reply_batches"] = history[max(0, len(history)-3):]
	delete(agent, "step_batch")
	return true
}
