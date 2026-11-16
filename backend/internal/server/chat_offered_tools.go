package server

import "strings"

// Keep evidence of the contracts actually sent after context packing. This is
// capability evidence only; it never proves that a tool action was performed.
func (q *request) chatRecordOfferedTools(requestID string, input M) {
	if _, offered := input["tools"]; !offered {
		return
	}
	if input["pipeline_phase"] != "execution" || str(obj(input, "execution_step"), "id") == "" {
		return
	}
	catalog := q.toolCatalog()
	entries := []M{}
	for _, tool := range workflowRecords(input["tools"]) {
		current := chatCatalogTool(catalog, str(tool, "id"))
		if current == nil {
			continue
		}
		entries = append(entries, M{"tool_id": tool["id"], "contract_digest": hash(current), "input_schema_digest": hash(tool["input_schema"]), "instructions_available": str(tool, "instructions") != "", "input_schema_available": len(obj(tool, "input_schema")) > 0, "context_reference_only": boolean(tool, "context_reference_only")})
	}
	view := M{"execution_step_id": obj(input, "execution_step")["id"], "plan_revision": obj(input, "execution_plan")["revision"], "tools": entries}
	q.wfExec(`INSERT INTO wf_sessions(id,view) VALUES($1,$2) ON CONFLICT(id) DO UPDATE SET view=excluded.view,updated_at=now()`, "chat-tools-offered:"+requestID, workflowJSON(view))
}

func (q *request) chatOfferedToolsEvidence(original, agent M, claims ...string) []M {
	items := []M{}
	rows := q.wfRows(`SELECT view FROM wf_sessions WHERE id=$1`, "chat-tools-offered:"+str(original, "id"))
	if len(rows) == 0 {
		return items
	}
	view, state := obj(rows[0], "view"), obj(agent, "execution_plan")
	if view["plan_revision"] != state["revision"] || view["execution_step_id"] != chatExecutionPlanCurrent(state)["id"] {
		return items
	}
	catalog := q.toolCatalog()
	for _, entry := range workflowRecords(view["tools"]) {
		current := chatCatalogTool(catalog, str(entry, "tool_id"))
		if current == nil || hash(current) != str(entry, "contract_digest") {
			continue
		}
		item := pick(entry, "tool_id", "input_schema_digest", "instructions_available", "input_schema_available", "context_reference_only")
		item["name"], item["inspection_required"] = current["name"], current["inspection_required"]
		if strings.Contains(strings.Join(claims, " "), str(entry, "tool_id")) && boolean(entry, "input_schema_available") && hash(current["input_schema"]) == str(entry, "input_schema_digest") {
			// A digest identifies a declaration but cannot prove its fields.
			// Supply only named, unchanged schemas from the actual offer.
			item["input_schema"] = workflowClone(obj(current, "input_schema"))
		}
		items = append(items, item)
	}
	return items
}
