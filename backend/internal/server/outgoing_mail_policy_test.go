package server

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestOutgoingMailDraftPolicyOverridesWorkflowAndQueuedSend(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(map[bool]string{false: "before_queue", true: "after_queue"}[late], func(t *testing.T) {
			requests := []string{}
			signature, images := "Synthetic signature", []any{}
			if late {
				signature += "\n[[image:synthetic_logo]]"
				images = []any{M{"id": "synthetic_logo", "name": "synthetic.png", "content_type": "image/png", "data": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScL/nwAAAABJRU5ErkJggg=="}}
			}
			s, task, graph := workflowMailTestSetup(t, signature, images, func(w http.ResponseWriter, r *http.Request) {
				body := string(must(io.ReadAll(r.Body)))
				requests = append(requests, body)
				workflowMailSOAP(w, body)
			})
			setPolicy := func() {
				call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"automation": M{"outgoing_mail_to_drafts": true}}}, 200)
			}
			if !late {
				setPolicy()
			}
			graph.Nodes[2].Parameters["draft_only"] = false
			id := workflowStartMailTestRun(t, s, task, graph)
			s.drainWorkflow(context.Background(), id)
			if late {
				setPolicy()
			}
			s.dispatchWorkflowMail(context.Background())
			s.drainWorkflow(context.Background(), id)
			s.dispatchWorkflowMail(context.Background())
			run := M(call(t, s, "GET", "/api/v1/admin/workflow-runs/"+id, nil, 200).(map[string]any))
			receipt := obj(obj(obj(run, "output"), "context"), "mail_delivery")
			want := 1
			if late {
				want = 2
			}
			if len(requests) != want || !strings.Contains(requests[0], `MessageDisposition="SaveOnly"`) || !strings.Contains(requests[0], `Id="drafts"`) || strings.Contains(strings.Join(requests, "\n"), "<m:SendItem ") {
				t.Fatal("global draft rule was bypassed or a draft was duplicated", requests)
			}
			if run["state"] != "COMPLETED" || receipt["status"] != "DRAFT" || receipt["sent_at"] != nil || receipt["saved_at"] == nil || obj(obj(obj(run, "output"), "context"), "mail")["draft_only"] != true {
				t.Fatal("saved draft falsely reports a sent message", receipt)
			}
		})
	}
}

func TestOutgoingPeopleDraftDoesNotStartReplyWait(t *testing.T) {
	requests := []string{}
	s, _, _ := workflowMailTestSetup(t, "", []any{}, func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		requests = append(requests, body)
		workflowMailSOAP(w, body)
	})
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"automation": M{"outgoing_mail_to_drafts": true}}}, 200)
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if !boolean(obj(input, "automation_rules"), "outgoing_mail_to_drafts") {
			t.Error("execution did not receive the global draft rule")
		}
		obs := workflowRecords(input["observations"])
		switch len(obs) {
		case 0:
			return M{"action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "core.people.request core.people.wait"}}
		case 1:
			return M{"action": "call", "tool_id": "core.people.request", "arguments": M{"to": []string{"recipient@example.test"}, "subject": "Synthetic question", "body": "Synthetic message", "deadline": time.Now().Add(time.Hour).Format(time.RFC3339)}}
		case 2:
			result := obj(obs[1], "result")
			if result["status"] != "draft" || result["sent"] != false {
				t.Error("people request mislabeled a draft as sent", result)
			}
			return M{"action": "call", "tool_id": "core.people.wait", "arguments": M{"request_id": result["request_id"]}}
		default:
			result := obj(obs[len(obs)-1], "result")
			if result["status"] != "draft" || result["waiting"] != false || result["complete"] != false {
				t.Error("draft message started waiting for a reply", result)
			}
			return M{"action": "answer", "answer": "Письмо сохранено в черновике.", "completion": M{"status": "blocked", "basis": "Включено сохранение исходящих в черновики; письмо не отправлено и ожидание ответов не начато."}}
		}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Запроси ответ у recipient@example.test и дождись его"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 18)
	s.dispatchWorkflowMail(context.Background())
	pumpToolWorkflow(t, s, 25)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if len(requests) != 1 || !strings.Contains(requests[0], `MessageDisposition="SaveOnly"`) || row["status"] != "COMPLETED" || !strings.Contains(str(row, "answer"), "черновик") {
		t.Fatal("draft workflow sent or waited instead of reporting the draft", requests, row["status"], row["error"])
	}
}

func TestOutgoingDraftRuleCoversMeetingSummaryWithoutEnablingAutomation(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"automation": M{"outgoing_mail_to_drafts": true}}}, 200)
	policyJob(t, s, func(q *request) {
		source := q.insert("communication_sources", M{"id": "synthetic_mail", "label": "Synthetic mail", "source_type": "exchange", "enabled": true, "settings": M{"primary_smtp_address": "owner@example.test"}})
		start := time.Now().UTC().Add(-time.Hour)
		event := q.createEvent(M{"source_id": source["id"], "source_type": "exchange", "external_id": "synthetic-invite", "event_type": "meeting_invitation", "body": "Synthetic meeting", "occurred_at": start, "content_hash": "synthetic-invite"})
		meeting := q.insert("meetings", M{"source_id": source["id"], "source_event_id": event["id"], "external_uid": "synthetic-one", "last_event_at": start, "title": "Synthetic meeting", "starts_at": start, "ends_at": start.Add(30 * time.Minute), "organizer": M{"address": "owner@example.test"}, "attendees": []M{{"address": "guest@example.test"}}})
		result := q.insert("meeting_results", M{"source_id": source["id"], "source_event_id": event["id"], "calendar_meeting_id": meeting["id"], "origin_type": "mts_transcript", "transcript_status": "ready", "title": "Synthetic meeting", "starts_at": start, "ends_at": start.Add(30 * time.Minute), "summary": "Synthetic summary", "auto_send_eligible": true})
		if q.queueMeetingMail(result, true) != nil {
			t.Error("mail draft policy enabled meeting automation on its own")
		}
		if draft := q.queueMeetingMail(result, false); draft == nil || draft["draft_only"] != true {
			t.Fatal("manual summary bypassed the outgoing draft rule", draft)
		}
	})
}
