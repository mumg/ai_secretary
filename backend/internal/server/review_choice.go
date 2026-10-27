package server

import "strings"

func reviewDecisionResult(answer M, status string) M {
	result := workflowClone(answer)
	result["status"] = status
	for _, field := range []string{"selected_ids", "values", "labels"} {
		if result[field] == nil {
			result[field] = []any{}
		}
	}
	if result["text"] == nil {
		result["text"] = ""
	}
	return result
}

// Options are frozen when the review is created, never supplied by the client
// when deciding. Only IDs cross the decision boundary; values come from storage.
func reviewChoice(parameters, env M) M {
	mode := str(parameters, "answer_mode")
	if mode == "" || mode == "confirmation" {
		return M{}
	}
	if mode != "single" && mode != "multiple" && mode != "text" {
		fail(422, "Invalid review answer mode")
	}
	raw := workflowParameter(parameters["options"], env)
	options := []M{}
	if raw != nil {
		options = workflowRecords(raw)
	}
	if len(options) > 100 || (mode != "text" && len(options) == 0 && !boolean(parameters, "allow_text")) {
		fail(422, "Review requires answer options")
	}
	seen := map[string]bool{}
	for _, option := range options {
		id := str(option, "id")
		if id == "" || len(id) > 128 || seen[id] || clean(str(option, "label")) == "" || len(str(option, "label")) > 1000 || len(workflowJSON(option)) > 16384 {
			fail(422, "Invalid review option")
		}
		seen[id] = true
	}
	return M{"mode": mode, "options": options, "allow_text": mode == "text" || boolean(parameters, "allow_text")}
}
func reviewChoiceAnswer(choice, body M) M {
	if len(choice) == 0 || body["status"] == "REJECTED" {
		return M{}
	}
	ids := stringsArray(body["selected_ids"])
	text := strings.TrimSpace(str(body, "text"))
	if len(text) > 8000 || text != "" && !boolean(choice, "allow_text") {
		fail(422, "Free text is not allowed or too long")
	}
	if len(ids) == 0 && text == "" || str(choice, "mode") == "single" && len(ids) > 1 || str(choice, "mode") == "text" && len(ids) > 0 {
		fail(422, "Select an answer")
	}
	selected := map[string]bool{}
	for _, id := range ids {
		if selected[id] {
			fail(422, "Duplicate selected option")
		}
		selected[id] = true
	}
	ordered := []string{}
	values := []any{}
	labels := []string{}
	for _, option := range workflowRecords(choice["options"]) {
		id := str(option, "id")
		if selected[id] {
			ordered = append(ordered, id)
			values = append(values, option["value"])
			labels = append(labels, str(option, "label"))
			delete(selected, id)
		}
	}
	if len(selected) > 0 {
		fail(422, "Unknown review option")
	}
	return M{"selected_ids": ordered, "values": values, "labels": labels, "text": text}
}
