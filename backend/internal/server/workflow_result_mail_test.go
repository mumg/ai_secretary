package server

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestWorkflowMeetingSummaryButtonUsesGenericProcess(t *testing.T) {
	requests := []string{}
	s, _, _ := workflowMailTestSetup(t, "Synthetic signature", []any{}, func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		requests = append(requests, body)
		workflowMailSOAP(w, body)
	})
	var result M
	policyJob(t, s, func(q *request) {
		start := time.Now().UTC().Add(-time.Hour)
		event := q.createEvent(M{"source_id": "synthetic_mail", "source_type": "exchange", "external_id": "synthetic-result-invitation", "event_type": "meeting_invitation", "body": "Synthetic committee", "occurred_at": start, "content_hash": "synthetic-result-invitation"})
		meeting := q.insert("meetings", M{"source_id": "synthetic_mail", "source_event_id": event["id"], "external_uid": "synthetic-result-calendar", "last_event_at": start, "title": "Synthetic committee", "starts_at": start, "ends_at": start.Add(30 * time.Minute), "organizer": M{"address": "sender@example.test"}, "attendees": []M{{"address": "guest@example.test"}}})
		result = q.insert("meeting_results", M{"source_id": "synthetic_mail", "source_event_id": event["id"], "calendar_meeting_id": meeting["id"], "origin_type": "mts_transcript", "transcript_status": "ready", "title": "Synthetic committee", "starts_at": start, "ends_at": start.Add(30 * time.Minute), "summary": "Synthetic agreed result"})
	})
	list := func() M {
		return M(call(t, s, "GET", "/api/v1/workflow-actions?object_type=result&object_id="+str(result, "id"), nil, 200).(map[string]any))
	}
	response := list()
	var action M
	for _, item := range workflowRecords(response["items"]) {
		if item["workflow_id"] == "builtin.result_mail" {
			action = item
		}
	}
	if action == nil || action["id"] != "send_summary" || action["primary"] != true || action["disabled"] != false {
		t.Fatal("summary button must be a red applicable workflow action", action)
	}
	definition := call(t, s, "GET", "/api/v1/admin/workflows/builtin.result_mail", nil, 200).(map[string]any)
	graph := workflowDecode(definition["draft"])
	if len(graph.Nodes) != 4 || graph.Nodes[1].Type != "core.javascript" || graph.Nodes[2].Type != "core.send_mail" {
		t.Fatal("manual summary uses a specialized transport instead of generic workflow nodes")
	}
	simulation := call(t, s, "POST", "/api/v1/admin/workflows/builtin.result_mail/simulate", M{"object_type": "result", "object_id": result["id"]}, 202).(map[string]any)
	s.drainWorkflow(context.Background(), str(simulation, "id"))
	simulated := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(simulation, "id"), nil, 200).(map[string]any)
	if simulated["state"] != "COMPLETED" || len(requests) != 0 || policyCount(t, s, "meeting_result_mailings") != 0 {
		t.Fatal("simulation must not send or change the live result delivery status", simulated["state"])
	}
	run := call(t, s, "POST", "/api/v1/workflow-actions/builtin.result_mail/send_summary", M{"object_type": "result", "object_id": result["id"], "revision": response["revision"], "request_id": newID()}, 202).(map[string]any)
	call(t, s, "POST", "/api/v1/workflow-actions/builtin.result_mail/send_summary", M{"object_type": "result", "object_id": result["id"], "revision": response["revision"], "request_id": newID()}, 409)
	s.drainWorkflow(context.Background(), str(run, "id"))
	policyJob(t, s, func(q *request) {
		mail := q.one(`SELECT * FROM meeting_result_mailings WHERE result_id=$1`, result["id"])
		if mail["status"] != "PENDING" || !strings.Contains(str(mail, "subject"), "Synthetic committee") || strings.Count(str(mail, "body"), "Synthetic signature") != 1 {
			t.Error("result delivery ledger or signature was lost")
		}
	})
	if !s.dispatchMeetingMail(context.Background()) {
		t.Fatal("workflow email not dispatched")
	}
	s.drainWorkflow(context.Background(), str(run, "id"))
	if len(requests) != 1 || !strings.Contains(requests[0], "guest@example.test") || !strings.Contains(requests[0], "Synthetic agreed result") {
		t.Fatal("generic delivery must send the summary once to calendar recipients", len(requests))
	}
	policyJob(t, s, func(q *request) {
		if q.one(`SELECT status FROM meeting_result_mailings WHERE result_id=$1`, result["id"])["status"] != "SENT" {
			t.Error("result status not updated")
		}
		if num(q.wfOne(`SELECT count(*) AS n FROM wf_runs WHERE object_type='meeting_mail' AND object_id IN(SELECT id::text FROM meeting_result_mailings WHERE result_id=$1)`, result["id"]), "n") != 0 {
			t.Error("manual delivery was duplicated by the background process")
		}
	})
	call(t, s, "POST", "/api/v1/meeting-results/"+str(result, "id")+"/send", nil, 409)
}
