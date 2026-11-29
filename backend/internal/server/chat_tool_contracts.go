package server

// chatToolSummary keeps what a planner needs to choose a capability: its
// identity, purpose, effects and declared order. Argument and result schemas
// and usage instructions are omitted.
func chatToolSummary(tool M) M {
	if boolean(tool, "brief") {
		summary := pick(tool, "id", "name", "side_effects")
		summary["contract"] = "summary"
		return summary
	}
	summary := pick(tool, "id", "name", "description", "side_effects", "requires_permission", "requires_inspection", "supports_context_reference", "preview_format", "file_transport")
	summary["description"] = bounded(str(tool, "description"), 600)
	summary["contract"] = "summary"
	return summary
}

// chatDecisionTools sizes the offered contracts to the pipeline phase without
// another model request. Planning and assessment cannot call subject tools,
// so both get summaries. Scoped preparation readers have separate contracts.
// During execution a tool whose permission flag the goal review has already
// decided not to set is listed but not callable; before that review every
// contract stays complete because flags are set at the first effectful batch.
func chatDecisionTools(tools []M, pipeline string, agent, current M) []M {
	state := obj(agent, "permissions")
	decided := len(state) > 0 && state["updates"] == hash(current["user_updates"])
	out := make([]M, 0, len(tools))
	for _, tool := range tools {
		switch {
		case pipeline == "planning" || pipeline == "assessment":
			tool = chatToolSummary(tool)
		case decided && boolean(tool, "side_effects"):
			if problem, _ := chatPermissionProblem(agent, current, tool); problem != "" {
				flag := str(tool, "requires_permission")
				if flag == "" {
					flag = chatToolPermission(tool)
				}
				tool = chatToolSummary(tool)
				tool["callable"] = false
				tool["unavailable"] = "Требует разрешения «" + chatPermissionLabel(flag) + "», которое не установлено для этого поручения"
			}
		}
		out = append(out, tool)
	}
	return out
}

// chatCallableTools are the tools a batch may name.
func chatCallableTools(tools []M) []M {
	out := make([]M, 0, len(tools))
	for _, tool := range tools {
		if callable, set := tool["callable"].(bool); !set || callable {
			out = append(out, tool)
		}
	}
	return out
}
