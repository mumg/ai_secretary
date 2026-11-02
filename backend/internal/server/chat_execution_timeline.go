package server

// This is the input version accepted when the action started, not a guess
// based on its completion time. A user update may arrive during execution.
func chatExecutionEvent(child M) M {
	return M{
		"request_id": child["object_id"], "started_at": child["created_at"], "finished_at": child["updated_at"],
		"user_updates_revision": obj(obj(child, "input"), "context")["_ai_updates_revision"],
	}
}

// Annotate only the model-visible copy. Old journals without provenance remain
// unknown; timestamps alone never promote a result to the latest user input.
func chatModelExecutionTimeline(input, request M) {
	revision := hash(request["user_updates"])
	timeline := M{"request_id": request["id"], "request_received_at": request["created_at"], "current_input_revision": revision}
	updates := workflowRecords(request["user_updates"])
	if len(updates) > 0 {
		timeline["latest_user_update_index"] = len(updates) - 1
		timeline["latest_user_update_at"] = updates[len(updates)-1]["at"]
	}
	input["execution_timeline"] = timeline
	rows := workflowRecords(input["observations"])
	changes := []M{}
	for _, row := range rows {
		event := obj(row, "execution")
		if len(event) == 0 {
			continue
		}
		relation := "timing_unknown"
		if validUUID(str(event, "request_id")) && event["request_id"] != request["id"] {
			relation = "other_request"
		} else if event["request_id"] == request["id"] && str(event, "user_updates_revision") != "" {
			relation = "before_latest_user_update"
			if event["user_updates_revision"] == revision {
				relation = "result_of_current_input"
			}
		}
		event["input_relation"] = relation
		if saved := obj(row, "saved_state"); len(saved) > 0 {
			saved["input_relation"] = relation
			if relation == "result_of_current_input" || relation == "before_latest_user_update" {
				saved["new_user_feedback_since_change"] = relation == "before_latest_user_update"
			}
			changes = append(changes, pick(saved, "id", "revision", "path", "input_relation", "new_user_feedback_since_change"))
		}
	}
	if len(changes) > 0 {
		timeline["applied_working_changes"] = changes
	}
	if len(rows) > 0 {
		input["observations"] = rows
	}
}
