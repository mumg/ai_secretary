package server

import (
	"context"
	"testing"
)

func TestMeetingResultsDoNotBecomeFallbackTasks(t *testing.T) {
	s := testServer(t)
	plugin := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_meeting_import", "label": "Synthetic meetings", "permissions": []string{pluginMeetingWrite}}, 201).(map[string]any)
	transcript := M{"transcript_id": "synthetic-transcript", "event_session_id": "synthetic-session", "title": "Synthetic discussion", "body": "Synthetic discussion without an assigned action", "starts_at": "2026-01-01T10:00:00Z", "ends_at": "2026-01-01T10:30:00Z", "occurred_at": "2026-01-01T10:30:00Z"}
	signedPluginPathCall(t, s, "synthetic_meeting_import", str(plugin, "secret"), "synthetic_meeting_import_nonce_01", "meetings:batch", M{"transcripts": []M{transcript}}, 200)
	var run M
	policyJob(t, s, func(q *request) {
		result := q.one(`SELECT * FROM meeting_results`)
		run = q.wfOne(`SELECT * FROM wf_runs WHERE object_type='meeting_result' AND object_id=$1`, result["id"])
		if run["definition_id"] != "builtin.meeting_results" || result["source_event_id"] == nil {
			t.Fatal("import did not retain source and use the result process")
		}
		bindings := q.workflowBindings("meeting_transcript", str(plugin, "source_id"))
		if len(bindings) != 1 || bindings[0].definition["id"] != "builtin.events" {
			t.Fatal("transcript no longer receives task analysis")
		}
	})
	s.drainWorkflow(context.Background(), str(run, "id"))
	signedPluginPathCall(t, s, "synthetic_meeting_import", str(plugin, "secret"), "synthetic_meeting_import_nonce_02", "meetings:batch", M{"transcripts": []M{transcript}}, 200)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "meeting_result"}
	custom := workflowPublishObjectTest(t, s, g)
	policyJob(t, s, func(q *request) {
		bindings := q.workflowBindings("meeting_result.created", "application")
		if len(bindings) != 2 {
			t.Fatal("explicit result subscriber was suppressed")
		}
		q.wfExec(`UPDATE wf_definitions SET enabled=false WHERE id IN ('builtin.meeting_results',$1)`, custom)
		q.workflowEmit("meeting_result.created", M{"id": newID(), "title": "Synthetic result with no summary"})
		run = q.wfOne(`SELECT * FROM wf_runs WHERE definition_id='builtin.unhandled_object' AND object_type='meeting_result'`)
	})
	s.drainWorkflow(context.Background(), str(run, "id"))
	if policyCount(t, s, "tasks") != 0 || policyCount(t, s, "meeting_results") != 1 || policyCount(t, s, "communication_events") != 1 {
		t.Fatal("result or replay created a task or lost original data")
	}
}

func TestQueuedMeetingFallbackDoesNotCreateTask(t *testing.T) {
	s := testServer(t)
	var run M
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		input := M{"date": nil, "source": M{"id": "application", "kind": "meeting_result.created", "object_type": "meeting_result"}, "sender": nil, "participants": []M{}, "title": "Synthetic queued result", "original": M{"id": newID(), "title": "Synthetic queued result"}, "context": M{}}
		run = q.workflowStart(q.workflowDefinition("builtin.unhandled_object"), workflowLegacyFallbackGraph(), "step-0", input, "synthetic-queued-meeting", "live", "meeting_result", str(obj(input, "original"), "id"), "", nil)
	})
	s.drainWorkflow(context.Background(), str(run, "id"))
	policyJob(t, s, func(q *request) {
		if policyCount(t, s, "tasks") != 0 || q.wfOne(`SELECT state FROM wf_runs WHERE id=$1`, run["id"])["state"] != "COMPLETED" {
			t.Fatal("queued historic graph still creates a task")
		}
	})
}

func TestFallbackRetainsOriginalSourceEvent(t *testing.T) {
	s := testServer(t)
	var event, run M
	policyJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "synthetic_thread_source", "label": "Synthetic source", "source_type": "plugin"})
		event = q.createEvent(M{"source_id": "synthetic_thread_source", "source_type": "plugin", "external_id": "synthetic-message", "event_type": "message", "body": "Synthetic message", "content_hash": "synthetic-message", "occurred_at": "2026-01-01T10:00:00Z"})
		q.workflowEmit("thread.created", M{"id": newID(), "title": "Synthetic unhandled thread", "body": "Synthetic thread contents", "source_event_id": event["id"]})
		run = q.wfOne(`SELECT * FROM wf_runs WHERE object_type='thread'`)
	})
	s.drainWorkflow(context.Background(), str(run, "id"))
	policyJob(t, s, func(q *request) {
		if q.one(`SELECT * FROM tasks`)["source_event_id"] != event["id"] {
			t.Fatal("fallback lost the object's existing source link")
		}
	})
}

func TestEmptyMeetingTaskMigrationPreservesUserWork(t *testing.T) {
	s := testServer(t)
	var retired, source M
	kept := []M{}
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		q.insert("communication_sources", M{"id": "synthetic_meeting_source", "label": "Synthetic meetings", "source_type": "plugin"})
		source = q.createEvent(M{"source_id": "synthetic_meeting_source", "source_type": "plugin", "external_id": "synthetic-transcript", "event_type": "meeting_transcript", "body": "Synthetic transcript", "content_hash": "synthetic-transcript", "occurred_at": "2026-01-01T10:00:00Z"})
		seed := func(change M, graph workflowGraph, mode string) M {
			task := q.insert("tasks", M{"title": "Synthetic discussion", "description": "", "manually_created": false})
			input := M{"date": nil, "source": M{"id": "synthetic_meeting_source", "kind": "meeting_result.created"}, "sender": nil, "participants": []M{}, "title": task["title"], "original": M{"id": newID(), "source_event_id": source["id"]}, "context": M{}}
			run := q.workflowStart(q.workflowDefinition("builtin.unhandled_object"), graph, "step-0", input, "synthetic-old-result:"+str(task, "id"), mode, "meeting_result", str(obj(input, "original"), "id"), "", nil)
			output := workflowClone(input)
			obj(output, "context")["created_task"] = task
			q.wfExec(`UPDATE wf_runs SET output=$2,state='COMPLETED' WHERE id=$1`, run["id"], workflowJSON(output))
			if len(change) > 0 {
				task = q.updateTask(task["id"], change)
			}
			return task
		}
		retired = seed(nil, workflowLegacyFallbackGraph(), "live")
		for _, change := range []M{{"manually_created": true}, {"edited_at": q.now()}, {"description": "Synthetic user details"}, {"title": "Synthetic user title"}, {"status": "IN_PROGRESS"}, {"status": "COMPLETED"}, {"priority": "HIGH"}, {"source_event_id": source["id"]}, {"evidence": "Synthetic evidence"}} {
			kept = append(kept, seed(change, workflowLegacyFallbackGraph(), "live"))
		}
		reminded := seed(nil, workflowLegacyFallbackGraph(), "live")
		q.insert("reminders", M{"task_id": reminded["id"], "remind_at": "2026-01-02T10:00:00Z"})
		kept = append(kept, reminded, seed(nil, workflowLegacyFallbackGraph(), "simulation"))
		custom := workflowLegacyFallbackGraph()
		custom.Nodes[3].Parameters["title"] = "Synthetic intentional task"
		kept = append(kept, seed(nil, custom, "live"), q.insert("tasks", M{"title": "Synthetic task without journal", "manually_created": false}))
		q.rebuildPlan()
		q.wfExec(`DELETE FROM wf_sessions WHERE id='retire-empty-meeting-tasks-v1'`)
		q.workflowRetireEmptyMeetingTasks()
		q.workflowRetireEmptyMeetingTasks()
		after := q.get("tasks", retired["id"])
		if after["status"] != "CANCELLED" || after["source_event_id"] != source["id"] {
			t.Fatal("proven empty generated task was not cancelled and linked")
		}
		for _, task := range kept {
			if hash(q.get("tasks", task["id"])) != hash(task) {
				// Plan rebuilding can update ranking fields, but never user content.
				fields := []string{"title", "description", "status", "priority", "source_event_id", "evidence", "manually_created", "edited_at"}
				if hash(pick(q.get("tasks", task["id"]), fields...)) != hash(pick(task, fields...)) {
					t.Fatal("migration changed protected task", task["id"])
				}
			}
		}
		if num(q.one(`SELECT count(*) AS count FROM daily_plan_items WHERE task_id=$1`, retired["id"]), "count") != 0 || num(q.wfOne(`SELECT count(*) AS count FROM wf_history WHERE kind='empty_meeting_task_retired'`), "count") != 1 {
			t.Fatal("plan or idempotent migration journal is incorrect")
		}
	})
	if policyCount(t, s, "tasks") != len(kept)+1 || policyCount(t, s, "communication_events") != 1 {
		t.Fatal("migration deleted tasks or original transcript")
	}
}
