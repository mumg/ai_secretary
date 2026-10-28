package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestExchangeCalendarIncludesOlderMeetingForManualLink(t *testing.T) {
	meetingStart := time.Now().UTC().AddDate(0, 0, -60).Truncate(time.Second)
	meetingEnd := meetingStart.Add(time.Hour)
	attribute := regexp.MustCompile(`(?:StartDate|EndDate)="([^"]+)"`)
	seen := false
	ews := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		if !strings.Contains(body, "<m:FindItem ") {
			t.Errorf("unexpected EWS request: %s", body)
			return
		}
		bounds := attribute.FindAllStringSubmatch(body, -1)
		item := ""
		if len(bounds) == 2 {
			from, fromErr := time.Parse(time.RFC3339, bounds[0][1])
			to, toErr := time.Parse(time.RFC3339, bounds[1][1])
			if fromErr == nil && toErr == nil && !meetingStart.Before(from) && meetingStart.Before(to) {
				seen = true
				item = fmt.Sprintf(`<t:CalendarItem><t:UID>training-review-uid</t:UID><t:Subject>Обзор учебной платформы</t:Subject><t:Start>%s</t:Start><t:End>%s</t:End><t:Organizer><t:Mailbox><t:Name>Сотрудник Примеров</t:Name><t:EmailAddress>owner@example.test</t:EmailAddress></t:Mailbox></t:Organizer><t:RequiredAttendees><t:Attendee><t:Mailbox><t:Name>Коллега Примеров</t:Name><t:EmailAddress>colleague@example.test</t:EmailAddress></t:Mailbox></t:Attendee></t:RequiredAttendees></t:CalendarItem>`, meetingStart.Format(time.RFC3339), meetingEnd.Format(time.RFC3339))
			}
		}
		fmt.Fprintf(w, `<s:Envelope><s:Body><m:FindItemResponse><m:ResponseMessages><m:FindItemResponseMessage><m:ResponseCode>NoError</m:ResponseCode><m:RootFolder IncludesLastItemInRange="true"><t:Items>%s</t:Items></m:RootFolder></m:FindItemResponseMessage></m:ResponseMessages></m:FindItemResponse></s:Body></s:Envelope>`, item)
	}))
	defer ews.Close()
	s := testServer(t)
	_, err := s.job(context.Background(), func(q *request) bool {
		source := q.insert("communication_sources", M{"id": "exchange", "label": "Exchange", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": ews.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
		if count := q.exchangeCalendar(source); count != 1 {
			t.Errorf("historical calendar meeting not imported: %d", count)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if !seen {
		t.Fatal("Exchange calendar was not queried for a meeting 60 days ago")
	}
}

func TestExchangeCalendarLoadsAttendeesFromGetItem(t *testing.T) {
	colleagueDN := strings.Replace(sampleLegacyExchangeDN, "SAMPLE12345", "COLLEAGUE67890", 1)
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"identity": M{"names": []string{"Owner Person"}}}}, 200)
	start := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	end := start.Add(time.Hour)
	findCalls, getCalls, resolveCalls := 0, 0, 0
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
			fmt.Fprint(w, `<s:Envelope><s:Body><m:GetItemResponse><m:ResponseMessages><m:GetItemResponseMessage><m:ResponseCode>NoError</m:ResponseCode><m:Items><t:CalendarItem><t:ItemId Id="meeting-1" ChangeKey="change-1"/><t:Organizer><t:Mailbox><t:Name>Owner Person</t:Name><t:EmailAddress>`+sampleLegacyExchangeDN+`</t:EmailAddress></t:Mailbox></t:Organizer><t:RequiredAttendees><t:Attendee><t:Mailbox><t:Name>Colleague Person</t:Name><t:EmailAddress>`+colleagueDN+`</t:EmailAddress></t:Mailbox></t:Attendee></t:RequiredAttendees></t:CalendarItem></m:Items></m:GetItemResponseMessage></m:ResponseMessages></m:GetItemResponse></s:Body></s:Envelope>`)
		case strings.Contains(body, "<m:ResolveNames ") && strings.Contains(body, `SearchScope="ContactsActiveDirectory"`):
			// Person enrichment searches SMTP contacts separately from legacy-DN
			// conversion. This fixture has no additional directory records.
			fmt.Fprint(w, `<s:Envelope><s:Body><m:ResolveNamesResponse><m:ResponseMessages><m:ResolveNamesResponseMessage><m:ResponseCode>ErrorNameResolutionNoResults</m:ResponseCode></m:ResolveNamesResponseMessage></m:ResponseMessages></m:ResolveNamesResponse></s:Body></s:Envelope>`)
		case strings.Contains(body, "<m:ResolveNames "):
			resolveCalls++
			if !strings.Contains(body, sampleLegacyExchangeDN) && !strings.Contains(body, colleagueDN) {
				t.Errorf("wrong ResolveNames request: %s", body)
			}
			email := "owner@example.test"
			if strings.Contains(body, colleagueDN) {
				email = "colleague@example.test"
			}
			fmt.Fprint(w, `<s:Envelope><s:Body><m:ResolveNamesResponse><m:ResponseMessages><m:ResolveNamesResponseMessage><m:ResponseCode>NoError</m:ResponseCode><m:ResolutionSet IncludesLastItemInRange="true"><t:Resolution><t:Mailbox><t:EmailAddress>`+email+`</t:EmailAddress><t:RoutingType>SMTP</t:RoutingType></t:Mailbox></t:Resolution></m:ResolutionSet></m:ResolveNamesResponseMessage></m:ResponseMessages></m:ResolveNamesResponse></s:Body></s:Envelope>`)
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
	if getCalls != 1 || resolveCalls != 2 {
		t.Fatalf("expected one full item and two address lookups, got get=%d resolve=%d", getCalls, resolveCalls)
	}
	page := call(t, s, "GET", "/api/v1/meetings", nil, 200).(map[string]any)
	items := page["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("meeting with a real attendee was hidden: %v", page)
	}
	meeting := items[0].(map[string]any)
	attendees := meeting["attendees"].([]any)
	if len(attendees) != 1 || attendees[0].(map[string]any)["name"] != "Colleague Person" || attendees[0].(map[string]any)["address"] != "colleague@example.test" || meeting["organizer"].(map[string]any)["address"] != "owner@example.test" {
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
	if err != nil || getCalls != 1 || resolveCalls != 2 {
		t.Fatalf("unchanged calendar item fetched again: get_calls=%d resolve_calls=%d error=%v", getCalls, resolveCalls, err)
	}
}

func TestResolveExchangeAddressDoesNotGuessAmbiguousMailbox(t *testing.T) {
	requests := 0
	ews := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		fmt.Fprint(w, `<s:Envelope><s:Body><m:ResolveNamesResponse><m:ResponseMessages><m:ResolveNamesResponseMessage><m:ResponseCode>ErrorNameResolutionMultipleResults</m:ResponseCode><m:ResolutionSet IncludesLastItemInRange="true"><t:Resolution><t:Mailbox><t:EmailAddress>first@example.test</t:EmailAddress></t:Mailbox></t:Resolution><t:Resolution><t:Mailbox><t:EmailAddress>second@example.test</t:EmailAddress></t:Mailbox></t:Resolution></m:ResolutionSet></m:ResolveNamesResponseMessage></m:ResponseMessages></m:ResolveNamesResponse></s:Body></s:Envelope>`)
	}))
	defer ews.Close()
	q := &request{Context: context.Background()}
	source := M{"settings": M{"ews_url": ews.URL, "auth_type": "noauth"}}
	cache := map[string]string{}
	for i := 0; i < 2; i++ {
		if address := q.resolveExchangeAddress(source, sampleLegacyExchangeDN, cache); address != "" {
			t.Fatalf("ambiguous mailbox was accepted: %s", address)
		}
	}
	if requests != 1 {
		t.Fatalf("ambiguous lookup was not cached: %d", requests)
	}
}

func TestExchangeCalendarBackfillsHistoricalMeetingAddresses(t *testing.T) {
	ews := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		switch {
		case strings.Contains(body, "<m:FindItem "):
			fmt.Fprint(w, `<s:Envelope><s:Body><m:FindItemResponse><m:ResponseMessages><m:FindItemResponseMessage><m:ResponseCode>NoError</m:ResponseCode><m:RootFolder IncludesLastItemInRange="true"><t:Items/></m:RootFolder></m:FindItemResponseMessage></m:ResponseMessages></m:FindItemResponse></s:Body></s:Envelope>`)
		case strings.Contains(body, "<m:ResolveNames "):
			fmt.Fprint(w, `<s:Envelope><s:Body><m:ResolveNamesResponse><m:ResponseMessages><m:ResolveNamesResponseMessage><m:ResponseCode>NoError</m:ResponseCode><m:ResolutionSet IncludesLastItemInRange="true"><t:Resolution><t:Mailbox><t:EmailAddress>owner@example.test</t:EmailAddress><t:RoutingType>SMTP</t:RoutingType></t:Mailbox></t:Resolution></m:ResolutionSet></m:ResolveNamesResponseMessage></m:ResponseMessages></m:ResolveNamesResponse></s:Body></s:Envelope>`)
		default:
			t.Errorf("unexpected EWS request: %s", body)
		}
	}))
	defer ews.Close()
	s := testServer(t)
	_, err := s.job(context.Background(), func(q *request) bool {
		source := q.insert("communication_sources", M{"id": "exchange", "label": "Exchange", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": ews.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
		past := time.Now().UTC().AddDate(0, 0, -60)
		event := q.createEvent(M{"source_id": "exchange", "source_type": "exchange", "external_id": "historical", "event_type": "meeting_invitation", "body": "Historical", "occurred_at": past, "content_hash": "historical"})
		meeting := q.insert("meetings", M{"source_id": "exchange", "source_event_id": event["id"], "external_uid": "historical", "last_event_at": past, "title": "Historical", "starts_at": past, "ends_at": past.Add(time.Hour), "organizer": M{"name": "Owner Person", "address": sampleLegacyExchangeDN}, "attendees": []M{}})
		q.exchangeCalendar(source)
		stored := q.get("meetings", meeting["id"])
		if got := str(obj(stored, "organizer"), "address"); got != "owner@example.test" {
			t.Errorf("historical address not resolved: %s", got)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}
