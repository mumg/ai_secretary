package server

// Read the persisted decision for older confirmations whose output had no
// review_answer. Never infer approval from the tool run merely completing.
func (q *request) chatReviewResult(runID string, value any) any {
	if result, ok := value.(map[string]any); ok && (result["status"] == "APPROVED" || result["status"] == "REJECTED") {
		return value
	}
	if result, ok := value.(M); ok && (result["status"] == "APPROVED" || result["status"] == "REJECTED") {
		return value
	}
	reviews := q.wfRows(`SELECT state,answer FROM wf_reviews WHERE run_id=$1 AND state IN ('APPROVED','REJECTED') ORDER BY created_at DESC LIMIT 1`, runID)
	if len(reviews) == 0 {
		return value
	}
	return reviewDecisionResult(obj(reviews[0], "answer"), str(reviews[0], "state"))
}

func (q *request) chatRestoreReviewResults(observations []M) bool {
	changed := false
	for _, observation := range observations {
		if observation["tool_id"] != "core.review" || !validUUID(str(observation, "run_id")) {
			continue
		}
		result := q.chatReviewResult(str(observation, "run_id"), observation["result"])
		if hash(result) != hash(observation["result"]) {
			observation["result"] = result
			changed = true
		}
	}
	return changed
}
