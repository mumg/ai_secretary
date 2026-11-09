package server

import "strings"

// Preserve the server-loaded original for tool execution and grounding. A
// meeting result already carries its summary and structured meeting facts; its
// duplicate source transcript need not accompany every model decision.
func (q *request) chatModelObjectContext(value any) M {
	context := obj(M{"context": q.toolTimeOutput(value)}, "context")
	if context["type"] != "result" {
		return context
	}
	data := obj(context, "data")
	source := obj(data, "source")
	if strings.TrimSpace(str(data, "summary")) == "" || str(source, "body") == "" {
		return context
	}
	source["body_characters"] = len([]rune(str(source, "body")))
	delete(source, "body")
	data["source_body_omitted"] = true
	data["source_body_tool"] = "core.context.refresh"
	return context
}

// Tool dependency schemas are already in the selected contract. Method
// instructions do not grant permission; keep provenance and actual source data.
func (q *request) chatPolicyObservations(rows []M) []M {
	// Remove method bodies before fitting the evidence window. Otherwise a
	// long reference can evict the actual source even though it is omitted later.
	out := make([]M, 0, len(rows))
	for _, source := range rows {
		row := workflowClone(source)
		if strings.HasPrefix(str(row, "tool_id"), "core.chat_context.") {
			// Working-memory bodies belong to the program data plane. Reviews
			// use their pointers/index; primary file/source evidence stays below.
			row = chatProgramModelObservations([]M{row})[0]
		}
		switch row["tool_id"] {
		case "core.skills.read":
			row["result"] = pick(obj(row, "result"), "id", "digest", "enabled", "requirements")
			obj(row, "result")["instructions_location"] = "active_skills"
		case "core.skills.read_file":
			// Skill resources describe methods and assets; they are not user
			// source evidence and cannot authorize an external action. Their
			// full contents remain available to the planner and durable journal.
			row["result"] = pick(obj(row, "result"), "id", "path", "sha256", "offset", "next_offset", "total")
		}
		out = append(out, row)
	}
	location := q.now().Location()
	for _, row := range out {
		row["result"] = toolTimeValue(row["result"], location)
		row["timezone"] = location.String()
		row["calendar_dates"] = toolCalendarDates(row["result"], location, q.responseLanguage())
	}
	return out
}
