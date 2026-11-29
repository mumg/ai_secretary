package server

// Skill resources describe how to write; they cannot replace meeting facts.
func (q *request) artifactPipelineEvidence(original, state, input M) {
	if object := obj(original, "object_context"); contextKindValid(str(object, "type")) {
		id := str(object, "id")
		if from := str(obj(object, "merged_from"), "id"); from != "" {
			id = from
		}
		original["object_context"] = q.chatScopedObjectPage(str(object, "type"), id, original, 0, 30)
	}
	object := workflowClone(obj(original, "object_context"))
	data := obj(object, "data")
	cards := workflowRecords(data["related_context"])
	for _, card := range cards {
		for _, read := range workflowRecords(state["context_preparation"]) {
			value := obj(read, "result")
			if read["tool_id"] != "core.links.read" || read["status"] != "COMPLETED" || !boolean(value, "text_complete") || value["id"] != card["id"] || value["kind"] != card["kind"] {
				continue
			}
			current, loaded := timestamp(card["content_updated_at"]), timestamp(value["updated_at"])
			if current != nil && loaded != nil && current.Equal(*loaded) {
				card["excerpt_truncated"] = card["truncated"]
				delete(card, "truncated")
				card["read_complete"] = true
				card["full_text_location"] = "context_preparation"
			}
		}
	}
	if data != nil && data["related_context"] != nil {
		data["related_context"] = cards
	}
	input["object_context"] = q.chatModelObjectContext(object)
	input["context_preparation"] = q.toolModelObservations(workflowRecords(state["context_preparation"]))
	input["user_updates"] = original["user_updates"]
	input["history"] = chatHistoryContext(original["history"])
	input["conversation_execution"] = q.chatExecutionContext(original)
	input["files"] = q.chatSessionSavedFiles(original)
}

func artifactTextMedia(doc M) bool {
	return doc["media_type"] == "text/plain" || doc["media_type"] == "text/markdown"
}
