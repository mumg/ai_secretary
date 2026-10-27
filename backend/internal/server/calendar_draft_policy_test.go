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
)

func TestCalendarDraftRuleOverridesInvitationsAtEveryStage(t *testing.T) {
	for _, mode := range []string{"before_approval", "after_approval", "after_queue", "before_wire", "disabled_after_queue", "off"} {
		t.Run(mode, func(t *testing.T) {
			s := testServer(t)
			var writes atomic.Int64
			setDraft := func(enabled bool) {
				call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"automation": M{"outgoing_mail_to_drafts": enabled}, "server": M{"timezone": "Europe/Moscow"}}}, 200)
			}
			expectedDraft := mode != "off"
			remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := string(must(io.ReadAll(r.Body)))
				switch {
				case strings.Contains(body, "GetUserAvailabilityRequest"):
					view := `<FreeBusyResponse><ResponseCode>NoError</ResponseCode><FreeBusyView><FreeBusyViewType>FreeBusy</FreeBusyViewType></FreeBusyView></FreeBusyResponse>`
					fmt.Fprint(w, "<Response>"+view+view+"</Response>")
				case strings.Contains(body, "GetFolder"):
					if mode == "before_wire" {
						setDraft(true)
					}
					fmt.Fprint(w, `<Response><ResponseCode>NoError</ResponseCode><CalendarFolder><EffectiveRights><CreateContents>true</CreateContents></EffectiveRights></CalendarFolder></Response>`)
				case strings.Contains(body, "CreateItem"):
					writes.Add(1)
					want := "SendToNone"
					if !expectedDraft {
						want = "SendToAllAndSaveCopy"
					}
					if !strings.Contains(body, `SendMeetingInvitations="`+want+`"`) {
						t.Error("outgoing draft setting bypassed", mode)
					}
					node := must(parseXML([]byte(body)))
					eventBody := node.First("CalendarItem").First("Body")
					if eventBody.Attr["BodyType"] != "HTML" || !strings.Contains(eventBody.Text, "<strong>Итоги</strong>") || !strings.Contains(eventBody.Text, "<ol>") {
						t.Error("dispatched calendar event lost Markdown formatting")
					}
					if node.First("StartTimeZone").Attr["Id"] != "Russian Standard Time" || node.First("EndTimeZone").Attr["Id"] != "Russian Standard Time" || node.First("Start").Text != "2026-11-05T12:30:00Z" {
						t.Error("Exchange creation lost the profile timezone or absolute time")
					}
					fmt.Fprint(w, `<Response><ResponseCode>NoError</ResponseCode><CalendarItem><ItemId Id="synthetic-draft-meeting"/></CalendarItem></Response>`)
				default:
					t.Error("unexpected EWS operation")
				}
			}))
			defer remote.Close()
			policyJob(t, s, func(q *request) {
				q.insert("communication_sources", M{"id": "synthetic_calendar", "label": "Synthetic calendar", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": remote.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
			})
			setDraft(mode == "before_approval" || mode == "disabled_after_queue")
			graph := workflowLinear([]string{"core.trigger", "core.calendar.event_create", "core.finish"})
			graph.Nodes[1].Parameters = M{"subject": "Synthetic unsent meeting", "body": "# Повестка\n\n1. **Итоги**\n2. Следующие шаги", "attendees": []string{"participant@example.test"}, "start": "2026-11-05T15:30:00+03:00", "end": "2026-11-05T16:00:00+03:00", "send_invitations": true, "source_id": "synthetic_calendar", "calendar_id": "synthetic-folder"}
			graph.Nodes[1].Settings = M{"require_review": true}
			id := startStandaloneToolRun(t, s, graph)
			pumpToolWorkflow(t, s, 10)
			var review M
			policyJob(t, s, func(q *request) { review = q.wfOne(`SELECT * FROM wf_reviews WHERE run_id=$1 AND state='PENDING'`, id) })
			card := M(call(t, s, "GET", "/api/v1/review/"+str(review, "id"), nil, 200).(map[string]any))
			if mode == "before_approval" {
				for _, field := range workflowRecords(card["fields"]) {
					path := stringsArray(field["path"])
					if path[len(path)-1] == "send_invitations" && field["value"] != false {
						t.Error("review promises sending despite global draft mode")
					}
				}
			}
			call(t, s, "POST", "/api/v1/review/"+str(review, "id")+"/decision", M{"status": "APPROVED", "revision": card["revision"]}, 200)
			if mode == "after_approval" {
				setDraft(true)
			}
			pumpToolWorkflow(t, s, 10)
			if mode == "after_queue" {
				setDraft(true)
			}
			if mode == "disabled_after_queue" {
				setDraft(false)
			}
			s.dispatchWorkflowCalendar(context.Background())
			s.dispatchWorkflowCalendar(context.Background())
			pumpToolWorkflow(t, s, 10)
			run := M(call(t, s, "GET", "/api/v1/admin/workflow-runs/"+id, nil, 200).(map[string]any))
			result := obj(obj(obj(run, "output"), "context"), "tool_result")
			want := "created"
			if expectedDraft {
				want = "draft"
			}
			if run["state"] != "COMPLETED" || result["status"] != want || result["invitations_sent"] == expectedDraft || result["calendar_saved"] != true || result["draft_only"] != expectedDraft || writes.Load() != 1 {
				t.Fatal("calendar draft result is false or operation was duplicated", run["state"], result, writes.Load())
			}
		})
	}
}
