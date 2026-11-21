package server

// chatPlanProgress projects the execution plan of one chat request into a
// compact stepper for the chat UI: done, current and pending steps followed
// by the result marker. It is derived from persisted plan events, so it is
// the same for a running request, after a restart and in history. Steps
// completed in an earlier revision stay visible as done.
func chatPlanProgress(events []M, status string) M {
	finished := []M{}
	plan, cursor, outcome, seen := []M{}, 0, "", false
	var agent M
	failed := map[string]bool{}
	for _, event := range events {
		details := obj(event, "details")
		switch str(event, "kind") {
		case "execution_plan_created", "execution_plan_revised":
			steps := workflowRecords(details["steps"])
			if len(steps) == 0 {
				continue
			}
			retained := map[string]bool{}
			for index, step := range steps {
				if index < int(num(details, "cursor")) {
					retained[str(step, "id")] = true
				}
			}
			for index, step := range plan {
				if index < cursor && !retained[str(step, "id")] {
					finished = append(finished, step)
				}
			}
			plan, cursor, seen = steps, min(max(0, int(num(details, "cursor"))), len(steps)), true
			agent = nil
		case "execution_step_completed":
			if cursor < len(plan) && str(plan[cursor], "id") == str(details, "step_id") {
				if details["success"] == false || str(details, "problem") != "" {
					failed[str(details, "step_id")] = true
				}
				cursor++
				agent = nil
			}
		case "agent_plan":
			agent = details
		case "completed":
			outcome = str(details, "completion_status")
		}
	}
	if !seen {
		return nil
	}
	terminal := status == "COMPLETED" || status == "FAILED" || status == "CANCELLED"
	items := []M{}
	add := func(step M, state string) {
		item := M{"title": bounded(str(step, "title"), 200), "state": state}
		if step["kind"] == "agent" || len(obj(step, "agent")) > 0 {
			item["kind"] = "agent"
		}
		items = append(items, item)
	}
	for _, step := range finished {
		add(step, "done")
	}
	for index, step := range plan {
		switch {
		case index < cursor && failed[str(step, "id")]:
			add(step, "failed")
		case index < cursor:
			add(step, "done")
		case index == cursor && !terminal:
			add(step, "current")
		case index == cursor && status == "FAILED":
			add(step, "failed")
		default:
			add(step, "pending")
		}
	}
	result := "pending"
	switch {
	case status == "COMPLETED" && outcome != "blocked":
		result = "done"
	case status == "COMPLETED" || status == "FAILED" || status == "CANCELLED":
		result = "stopped"
	case cursor >= len(plan):
		// All steps passed; the goal assessment and answer are in progress.
		result = "current"
	}
	progress := M{"steps": items, "result": result, "completed": cursor + len(finished), "total": len(plan) + len(finished)}
	if !terminal && len(agent) > 0 {
		progress["active_agent"] = agent
	}
	return progress
}

func (q *request) chatRequestPlanProgress(id any, status string) M {
	events := q.rows(`SELECT kind,details FROM chat_activity WHERE request_id=$1
 AND kind IN ('execution_plan_created','execution_plan_revised','execution_step_completed','agent_plan','completed') ORDER BY id`, id)
	return chatPlanProgress(events, status)
}
