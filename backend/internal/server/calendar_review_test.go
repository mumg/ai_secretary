package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCalendarApprovalShowsEffectiveParametersAndBindsExecution(t *testing.T) {
	for _, mode := range []string{"current", "legacy", "changed"} {
		t.Run(mode, func(t *testing.T) {
			s := testServer(t)
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"server": M{"timezone": "Europe/Moscow"}}}, 200)
			var writes atomic.Int64
			invitations := mode != "legacy"
			remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := string(must(io.ReadAll(r.Body)))
				switch {
				case strings.Contains(body, "GetUserAvailabilityRequest"):
					view := `<FreeBusyResponse><ResponseCode>NoError</ResponseCode><FreeBusyView><FreeBusyViewType>FreeBusy</FreeBusyViewType></FreeBusyView></FreeBusyResponse>`
					fmt.Fprint(w, "<Response>"+strings.Repeat(view, 3)+"</Response>")
				case strings.Contains(body, "GetFolder"):
					fmt.Fprint(w, `<Response><ResponseCode>NoError</ResponseCode><CalendarFolder><EffectiveRights><CreateContents>true</CreateContents></EffectiveRights></CalendarFolder></Response>`)
				case strings.Contains(body, "CreateItem"):
					writes.Add(1)
					xml := must(parseXML([]byte(body)))
					start := must(calendarTime(xml.First("Start").Text))
					if !start.Equal(must(time.Parse(time.RFC3339, "2026-11-05T12:30:00Z"))) {
						t.Error("creation did not use the approved selected time", start)
					}
					invitationMode := "SendToNone"
					if invitations {
						invitationMode = "SendToAllAndSaveCopy"
					}
					if !strings.Contains(body, `SendMeetingInvitations="`+invitationMode+`"`) {
						t.Error("invitation mode differs from approval")
					}
					fmt.Fprint(w, `<Response><ResponseCode>NoError</ResponseCode><CalendarItem><ItemId Id="synthetic-created-event"/></CalendarItem></Response>`)
				default:
					t.Error("unexpected EWS operation")
				}
			}))
			defer remote.Close()
			policyJob(t, s, func(q *request) {
				q.insert("communication_sources", M{"id": "synthetic_calendar", "label": "Synthetic calendar", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": remote.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
			})
			graph := workflowLinear([]string{"core.trigger", "core.set", "core.calendar.event_create", "core.finish"})
			graph.Nodes[1].Parameters = M{"values": M{"context.review_answer": M{"status": "APPROVED", "values": []string{"2026-11-05T12:30:00Z"}}}}
			graph.Nodes[2].Settings = M{"require_review": true}
			graph.Nodes[2].Parameters = M{"subject": "Synthetic approval meeting", "attendees": []string{"first@example.test", "second@example.test"}, "start": "=context.review_answer.values.0", "end": "2026-11-05T13:00:00Z", "location": "https://conference.example.test/meeting", "body": "Synthetic meeting description", "source_id": "synthetic_calendar", "calendar_id": "private-calendar-id", "send_invitations": invitations, "allow_conflicts": true, "allow_unknown": true}
			runID := startStandaloneToolRun(t, s, graph)
			pumpToolWorkflow(t, s, 10)
			var review M
			policyJob(t, s, func(q *request) {
				review = q.wfOne(`SELECT * FROM wf_reviews WHERE run_id=$1 AND state='PENDING'`, runID)
				if mode == "legacy" {
					q.wfExec(`UPDATE wf_reviews SET envelope=envelope #- '{context,proposed_calendar_event}' WHERE id=$1`, review["id"])
				}
			})
			path := "/api/v1/review/" + str(review, "id")
			card := M(call(t, s, "GET", path, nil, 200).(map[string]any))
			fields := map[string]M{}
			for _, field := range workflowRecords(card["fields"]) {
				parts := stringsArray(field["path"])
				fields[parts[len(parts)-1]] = field
				if boolean(field, "editable") {
					t.Error("effective calendar parameters are editable")
				}
			}
			if fields["subject"]["value"] != "Synthetic approval meeting" || fields["start"]["value"] != "2026-11-05T15:30:00+03:00" || fields["end"]["value"] != "2026-11-05T16:00:00+03:00" || fields["timezone"]["value"] != "Europe/Moscow" || fields["send_invitations"]["value"] != invitations || len(stringsArray(fields["attendees"]["value"])) != 2 || fields["location"]["value"] != "https://conference.example.test/meeting" || fields["allow_conflicts"]["value"] != true || fields["allow_unknown"]["value"] != true {
				t.Fatal("approval hides or changes effective meeting parameters", fields)
			}
			if strings.Contains(string(workflowJSON(card["fields"])), "private-calendar-id") {
				t.Error("technical identifier exposed as review content")
			}
			if writes.Load() != 0 {
				t.Fatal("event created before approval")
			}
			call(t, s, "PUT", path+"/field", M{"revision": card["revision"], "path": []string{"proposed_calendar_event", "subject"}, "value": "Synthetic unbound edit"}, 422)
			call(t, s, "POST", path+"/decision", M{"status": "APPROVED", "revision": card["revision"]}, 200)
			if mode == "changed" {
				graph.Nodes[2].Parameters["subject"] = "Synthetic changed action"
				policyJob(t, s, func(q *request) { q.wfExec(`UPDATE wf_runs SET graph=$2 WHERE id=$1`, runID, workflowJSON(graph)) })
			}
			restarted := New(s.Pool, s.Config, s.Version)
			pumpToolWorkflow(t, restarted, 10)
			restarted.dispatchWorkflowCalendar(context.Background())
			pumpToolWorkflow(t, restarted, 10)
			want := int64(1)
			if mode == "changed" {
				want = 0
			}
			if writes.Load() != want {
				t.Fatalf("created %d events, want %d", writes.Load(), want)
			}
		})
	}
}

func TestDynamicChatCalendarGatePresentsDetailsInDialogue(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"server": M{"timezone": "Europe/Moscow"}}}, 200)
	var externalCalls atomic.Int64
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { externalCalls.Add(1); w.WriteHeader(500) }))
	defer remote.Close()
	policyJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "synthetic_dialogue_calendar", "label": "Synthetic calendar", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": remote.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
	})
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if len(workflowRecords(input["observations"])) == 0 {
			return M{"action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "core.calendar.event_create"}}
		}
		return M{"action": "call", "tool_id": "core.calendar.event_create", "require_review": true, "arguments": M{"subject": "Synthetic dialogue meeting", "attendees": []string{"first@example.test"}, "start": "2026-11-05T12:30:00Z", "end": "2026-11-05T13:00:00Z", "location": "Synthetic room", "send_invitations": true}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Создай синтетическую встречу с first@example.test"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 20)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	text := string(workflowJSON(row["messages"]))
	for _, value := range []string{"Synthetic dialogue meeting", "2026-11-05T15:30:00+03:00", "Europe/Moscow", "first@example.test", "Synthetic room", "Отправить приглашения: Да"} {
		if !strings.Contains(text, value) {
			t.Errorf("approval dialogue is missing %q: %s", value, text)
		}
	}
	if row["work_state"] != "waiting_user" {
		t.Fatal("calendar gate did not await the user", row["work_state"])
	}
	if externalCalls.Load() != 0 {
		t.Fatal("calendar contacted before approval")
	}
}
