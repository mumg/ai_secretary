package server

func workflowLegacyMeetingFallback(run M) bool {
	return run["definition_id"] == "builtin.unhandled_object" &&
		workflowObjectType(str(run, "object_type")) == "meeting_result" &&
		workflowUpdateGraphMatches(workflowDecode(run["graph"]), workflowLegacyFallbackGraph(), "builtin.unhandled_object")
}

// Only the journal can establish that a task came from the faulty template.
// Empty manual tasks and user changes are never evidence of this defect.
func (q *request) workflowRetireEmptyMeetingTasks() {
	if q.workflowRun != nil && str(q.workflowRun, "mode") != "live" {
		return
	}
	if len(q.wfRows(`SELECT id FROM wf_sessions WHERE id='retire-empty-meeting-tasks-v1'`)) > 0 {
		return
	}
	// A task mutation may itself seed workflows. Never wait on its lock while
	// holding the migration marker; a later seed can retry the repair instead.
	if !boolean(q.one(`SELECT pg_try_advisory_xact_lock($1) AS locked`, taskWriteLock), "locked") {
		return
	}
	tag, err := q.db.Exec(q.Context, q.wfSQL(`INSERT INTO wf_sessions(id,view) VALUES('retire-empty-meeting-tasks-v1','{}') ON CONFLICT DO NOTHING`))
	check(err)
	if tag.RowsAffected() == 0 {
		return
	}
	changed := false
	for _, run := range q.wfRows(`SELECT * FROM wf_runs WHERE definition_id='builtin.unhandled_object' AND object_type IN ('result','meeting_result') AND mode='live' AND sandbox_schema='' ORDER BY id`) {
		if !workflowLegacyMeetingFallback(run) {
			continue
		}
		snapshot := obj(obj(obj(run, "output"), "context"), "created_task")
		if !validUUID(str(snapshot, "id")) || str(snapshot, "description") != "" || str(snapshot, "evidence") != "" {
			continue
		}
		for _, task := range q.rows(`SELECT * FROM tasks WHERE id=$1 AND NOT manually_created AND edited_at IS NULL
 AND source_event_id IS NULL AND status='NEW' AND coalesce(description,'')='' AND coalesce(evidence,'')=''
 AND NOT EXISTS(SELECT 1 FROM reminders WHERE task_id=tasks.id) FOR UPDATE`, snapshot["id"]) {
			fields := []string{"title", "description", "evidence", "status", "priority", "priority_source", "due_at", "confidence", "manually_created", "source_event_id"}
			if hash(pick(task, fields...)) != hash(pick(snapshot, fields...)) {
				continue
			}
			values := M{"status": "CANCELLED"}
			original := obj(obj(run, "input"), "original")
			if validUUID(str(original, "source_event_id")) {
				if len(q.rows(`SELECT id FROM communication_events WHERE id=$1`, original["source_event_id"])) == 1 {
					values["source_event_id"] = original["source_event_id"]
				}
			}
			q.updateTask(task["id"], values)
			q.wfHistory(run["id"], nil, "", "empty_meeting_task_retired", M{"task_id": task["id"]})
			changed = true
		}
	}
	if changed {
		q.rebuildPlan()
	}
}
