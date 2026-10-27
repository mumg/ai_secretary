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

func TestCalendarCreationIgnoresAdjacentEventsButBlocksOverlap(t *testing.T) {
	for _, tc := range []struct{ name, start, end, busy, want string }{
		{"ends_at_start", "2026-11-05T06:00:00Z", "2026-11-05T06:30:00Z", "Busy", "created"},
		{"starts_at_end", "2026-11-05T07:00:00Z", "2026-11-05T08:00:00Z", "Busy", "created"},
		{"overlap_one_second", "2026-11-05T06:00:00Z", "2026-11-05T06:30:01Z", "Busy", "conflict"},
		{"tentative_overlap", "2026-11-05T06:45:00Z", "2026-11-05T07:15:00Z", "Tentative", "conflict"},
		{"out_of_office", "2026-11-05T06:30:00Z", "2026-11-05T07:00:00Z", "OOF", "conflict"},
		{"unknown_overlap", "2026-11-05T06:30:00Z", "2026-11-05T07:00:00Z", "NoData", "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t)
			var writes atomic.Int64
			remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := string(must(io.ReadAll(r.Body)))
				switch {
				case strings.Contains(body, "GetUserAvailabilityRequest"):
					view := fmt.Sprintf(`<FreeBusyResponse><ResponseCode>NoError</ResponseCode><FreeBusyView><FreeBusyViewType>FreeBusy</FreeBusyViewType><CalendarEventArray><CalendarEvent><StartTime>%s</StartTime><EndTime>%s</EndTime><BusyType>%s</BusyType></CalendarEvent></CalendarEventArray></FreeBusyView></FreeBusyResponse>`, tc.start, tc.end, tc.busy)
					fmt.Fprint(w, "<Response>"+view+view+"</Response>")
				case strings.Contains(body, "GetFolder"):
					fmt.Fprint(w, `<Response><ResponseCode>NoError</ResponseCode><CalendarFolder><FolderId Id="synthetic-calendar"/><EffectiveRights><CreateContents>true</CreateContents></EffectiveRights></CalendarFolder></Response>`)
				case strings.Contains(body, "CreateItem"):
					writes.Add(1)
					fmt.Fprint(w, `<Response><ResponseCode>NoError</ResponseCode><CalendarItem><ItemId Id="synthetic-event"/></CalendarItem></Response>`)
				default:
					t.Error("unexpected EWS operation")
				}
			}))
			defer remote.Close()
			policyJob(t, s, func(q *request) {
				q.insert("communication_sources", M{"id": "synthetic_calendar", "label": "Synthetic calendar", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": remote.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
			})
			graph := workflowLinear([]string{"core.trigger", "core.calendar.event_create", "core.finish"})
			graph.Nodes[1].Parameters = M{"source_id": "synthetic_calendar", "calendar_id": "synthetic-calendar", "subject": "Synthetic boundary meeting", "attendees": []string{"participant@example.test"}, "start": "2026-11-05T09:30:00+03:00", "end": "2026-11-05T10:00:00+03:00", "send_invitations": true}
			runID := startStandaloneToolRun(t, s, graph)
			pumpToolWorkflow(t, s, 10)
			s.dispatchWorkflowCalendar(context.Background())
			pumpToolWorkflow(t, s, 10)
			run := M(call(t, s, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any))
			result := obj(obj(run, "output"), "context")
			if run["state"] != "COMPLETED" || obj(result, "tool_result")["status"] != tc.want {
				t.Fatalf("state=%v result=%v, want %s", run["state"], result, tc.want)
			}
			wantWrites := int64(0)
			if tc.want == "created" {
				wantWrites = 1
			}
			if writes.Load() != wantWrites {
				t.Fatalf("writes=%d, want %d", writes.Load(), wantWrites)
			}
		})
	}
}
