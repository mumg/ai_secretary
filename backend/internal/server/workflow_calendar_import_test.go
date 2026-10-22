package server

import (
	"context"
	"testing"
)

func TestCalendarImportDoesNotCreateFallbackTask(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_calendar_mail", "label": "Synthetic calendar mail", "source_type": "exchange", "enabled": false}, 201)
	var event, meeting M
	var runID string
	policyJob(t, s, func(q *request) {
		event = q.createEvent(M{"source_id": "synthetic_calendar_mail", "source_type": "exchange", "external_id": "synthetic-invitation", "event_type": "meeting_invitation", "subject": "Synthetic calendar appointment", "body": "Synthetic invitation", "occurred_at": "2026-01-01T09:00:00Z", "content_hash": "synthetic-invitation", "raw_headers": M{"Calendar-Event": M{"uid": "synthetic-calendar-uid", "title": "Synthetic calendar appointment", "starts_at": "2026-01-02T09:00:00Z", "ends_at": "2026-01-02T10:00:00Z"}}})
		runID = q.workflowStartEvent(event)
	})
	s.drainWorkflow(context.Background(), runID)
	var calendarRun M
	policyJob(t, s, func(q *request) {
		meeting = q.one(`SELECT * FROM meetings`)
		if meeting["source_event_id"] != event["id"] {
			t.Fatal("calendar source link was lost")
		}
		calendarRun = q.wfOne(`SELECT * FROM wf_runs WHERE object_type='meeting' AND object_id=$1`, meeting["id"])
		if calendarRun["definition_id"] != "builtin.meetings" {
			t.Fatal("imported calendar meeting entered fallback")
		}
	})
	s.drainWorkflow(context.Background(), str(calendarRun, "id"))
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS count FROM tasks`), "count") != 0 {
			t.Fatal("calendar invitation became an unanalyzed task")
		}
		if q.get("communication_events", event["id"])["analysis_state"] != "COMPLETED" {
			t.Fatal("calendar invitation did not complete")
		}
		if q.wfOne(`SELECT state FROM wf_runs WHERE id=$1`, calendarRun["id"])["state"] != "COMPLETED" {
			t.Fatal("calendar process did not complete")
		}
		bindings := q.workflowBindings("email", "synthetic_calendar_mail")
		if len(bindings) != 1 || bindings[0].definition["id"] != "builtin.events" {
			t.Fatal("normal mail bypasses analysis")
		}
	})
	// Explicit user processing of meetings remains available beside the system process.
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "meeting"}
	workflowPublishObjectTest(t, s, g)
	policyJob(t, s, func(q *request) {
		bindings := q.workflowBindings("meeting.created", "synthetic_calendar_mail")
		if len(bindings) != 2 {
			t.Fatal("custom meeting subscription was suppressed")
		}
	})
}
