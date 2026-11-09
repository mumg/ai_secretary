package server

import (
	"encoding/json"
	"slices"
)

// chatStepGenerationSchema narrows the decision schema to the pipeline phase:
// planning cannot call tools, execution runs batches of the current step and
// may stop only with a confirmed obstacle, assessment answers or replans.
// The initial assessment answers only an achieved goal; replanning after new
// chat input or a rejected interpretation may also report a blocker.
func chatStepGenerationSchema(base json.RawMessage, ids []string, phase string, hasPlan, replanning bool) json.RawMessage {
	var schema M
	check(json.Unmarshal(base, &schema))
	branches := []M{}
	for _, branch := range workflowRecords(schema["anyOf"]) {
		properties := obj(branch, "properties")
		action := str(obj(properties, "action"), "const")
		switch action {
		case "batch":
			if phase != "execution" {
				continue
			}
			batchIDs := []string{}
			for _, id := range ids {
				if !chatSkillPreparationTool(id) {
					batchIDs = append(batchIDs, id)
				}
			}
			if len(batchIDs) > 0 {
				obj(obj(obj(properties, "calls"), "items"), "properties")["tool_id"] = M{"type": "string", "enum": batchIDs}
			}
		case "answer":
			status := obj(obj(obj(properties, "completion"), "properties"), "status")
			switch phase {
			case "planning":
				// The initial assessment states the understood goal and plan.
				// Replanning after new chat input may also stop honestly.
				status["enum"] = []string{"achieved"}
				if replanning {
					status["enum"] = []string{"achieved", "blocked"}
				}
				required := stringsArray(branch["required"])
				for _, field := range []string{"understanding", "plan"} {
					if !slices.Contains(required, field) {
						required = append(required, field)
					}
				}
				branch["required"] = required
			case "execution":
				status["enum"] = []string{"blocked"}
			}
		case "plan":
			if hasPlan {
				required := stringsArray(branch["required"])
				if !slices.Contains(required, "replan_reason") {
					branch["required"] = append(required, "replan_reason")
				}
			}
		case "prepare_skills":
			obj(properties, "calls")["items"] = chatSkillPreparationCallSchema()
		case "prepare_context":
		default:
			continue
		}
		branches = append(branches, branch)
	}
	schema["anyOf"] = branches
	return workflowJSON(schema)
}
