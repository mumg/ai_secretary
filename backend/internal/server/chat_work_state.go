package server

func (q *request) chatWorkState(row M) string {
	switch str(row, "status") {
	case "COMPLETED":
		return "complete"
	case "FAILED":
		if row["control_state"] == "CANCELLED" {
			return "cancelled"
		}
		return "failed"
	}
	if row["control_state"] == "PAUSED" {
		return "paused"
	}
	if row["control_state"] == "INPUT_PENDING" {
		return "working"
	}
	stage := str(row, "stage")
	if stage == "" {
		stage = str(obj(row, "live"), "stage")
	}
	if stage == "waiting_llm" {
		return "waiting_model"
	}
	if row["status"] == "PENDING" {
		return "queued"
	}
	waits := q.wfOne(`SELECT
 EXISTS(SELECT 1 FROM wf_reviews w JOIN wf_runs r ON r.id=w.run_id WHERE r.object_type='chat' AND r.object_id=$1 AND w.state='PENDING') AS review,
 EXISTS(SELECT 1 FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE r.object_type='chat' AND r.object_id=$1 AND s.state='WAITING_TIME' AND coalesce(s.operation->>'kind','')<>'calendar_find_time') AS passive`, row["id"])
	if boolean(waits, "review") {
		return "waiting_user"
	}
	if boolean(waits, "passive") {
		return "waiting"
	}
	return "working"
}
