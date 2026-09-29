package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExchangeCalendarLoadsAttendeesFromGetItem(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"identity": M{"names": []string{"Owner Person"}}}}, 200)
	start := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	end := start.Add(time.Hour)
	findCalls, getCalls := 0, 0
	ews := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		w.Header().Set("Content-Type", "text/xml")
		switch {
		case strings.Contains(body, "<m:FindItem "):
			findCalls++
			item := ""
			if findCalls == 1 {
				item = fmt.Sprintf(`<t:CalendarItem><t:ItemId Id="meeting-1" ChangeKey="change-1"/><t:UID>meeting-uid</t:UID><t:Subject>Exchange meeting</t:Subject><t:Start>%s</t:Start><t:End>%s</t:End><t:Organizer><t:Mailbox><t:Name>Owner Person</t:Name><t:EmailAddress>%s</t:EmailAddress></t:Mailbox></t:Organizer></t:CalendarItem>`, start.Format(time.RFC3339), end.Format(time.RFC3339), sampleLegacyExchangeDN)
			}
			fmt.Fprintf(w, `<s:Envelope><s:Body><m:FindItemResponse><m:ResponseMessages><m:FindItemResponseMessage><m:ResponseCode>NoError</m:ResponseCode><m:RootFolder IncludesLastItemInRange="true"><t:Items>%s</t:Items></m:RootFolder></m:FindItemResponseMessage></m:ResponseMessages></m:FindItemResponse></s:Body></s:Envelope>`, item)
		case strings.Contains(body, "<m:GetItem>"):
			getCalls++
			if !strings.Contains(body, `Id="meeting-1"`) {
				t.Errorf("wrong GetItem request: %s", body)
			}
			fmt.Fprint(w, `<s:Envelope><s:Body><m:GetItemResponse><m:ResponseMessages><m:GetItemResponseMessage><m:ResponseCode>NoError</m:ResponseCode><m:Items><t:CalendarItem><t:ItemId Id="meeting-1" ChangeKey="change-1"/><t:Organizer><t:Mailbox><t:Name>Owner Person</t:Name><t:EmailAddress>`+sampleLegacyExchangeDN+`</t:EmailAddress></t:Mailbox></t:Organizer><t:RequiredAttendees><t:Attendee><t:Mailbox><t:Name>Colleague Person</t:Name><t:EmailAddress>colleague@example.test</t:EmailAddress></t:Mailbox></t:Attendee></t:RequiredAttendees></t:CalendarItem></m:Items></m:GetItemResponseMessage></m:ResponseMessages></m:GetItemResponse></s:Body></s:Envelope>`)
		default:
			t.Errorf("unexpected EWS request: %s", body)
		}
	}))
	defer ews.Close()
	_, err := s.job(context.Background(), func(q *request) bool {
		source := q.insert("communication_sources", M{"id": "exchange", "label": "Exchange", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": ews.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
		if count := q.exchangeCalendar(source); count != 1 {
			t.Errorf("unexpected sync count: %d", count)
		}
		for _, event := range q.rows("SELECT * FROM communication_events WHERE source_id='exchange' AND event_type='meeting_invitation'") {
			q.upsertMeeting(event)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if getCalls != 1 {
		t.Fatalf("expected one full item request, got %d", getCalls)
	}
	page := call(t, s, "GET", "/api/v1/meetings", nil, 200).(map[string]any)
	items := page["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("meeting with a real attendee was hidden: %v", page)
	}
	meeting := items[0].(map[string]any)
	attendees := meeting["attendees"].([]any)
	if len(attendees) != 1 || attendees[0].(map[string]any)["name"] != "Colleague Person" || meeting["organizer"].(map[string]any)["address"] == sampleLegacyExchangeDN {
		t.Fatalf("calendar attendees or organizer invalid: %v", meeting)
	}
	findCalls = 0
	_, err = s.job(context.Background(), func(q *request) bool {
		q.setCursor("exchange", "exchange_calendar_sync", time.Now().Add(-time.Hour).Format(time.RFC3339))
		if count := q.exchangeCalendar(q.get("communication_sources", "exchange")); count != 0 {
			t.Errorf("unchanged meeting was imported again: %d", count)
		}
		return true
	})
	if err != nil || getCalls != 1 {
		t.Fatalf("unchanged calendar item fetched again: get_calls=%d error=%v", getCalls, err)
	}
}
