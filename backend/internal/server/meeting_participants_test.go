package server

import (
	"context"
	"testing"
	"time"
)

const sampleLegacyExchangeDN = "/O=EXAMPLE/OU=EXCHANGE ADMINISTRATIVE GROUP (FYDIBOHF23SPDLT)/CN=RECIPIENTS/CN=SAMPLE12345"

func TestMeetingForDisplayRemovesTechnicalExchangePeople(t *testing.T) {
	own := map[string]bool{"owner@example.test": true}
	solo := M{"organizer": M{"name": "Owner", "address": "owner@example.test"}, "attendees": []M{{"name": sampleLegacyExchangeDN, "address": sampleLegacyExchangeDN}, {"name": "Owner", "address": "owner@example.test"}}}
	cleaned, visible := meetingForDisplay(solo, own)
	if visible || len(meetingAttendees(cleaned["attendees"])) != 1 {
		t.Fatalf("reservation was visible or technical participant remained: %v", cleaned)
	}
	solo["attendees"] = append(solo["attendees"].([]M), M{"name": "Colleague", "address": "colleague@example.test"})
	cleaned, visible = meetingForDisplay(solo, own)
	if !visible || len(meetingAttendees(cleaned["attendees"])) != 2 {
		t.Fatalf("real meeting was hidden or participants were lost: %v", cleaned)
	}
	technicalOrganizer := M{"organizer": M{"name": "", "address": sampleLegacyExchangeDN}, "attendees": []M{{"name": "Owner", "address": "owner@example.test"}}}
	cleaned, visible = meetingForDisplay(technicalOrganizer, own)
	if visible || cleaned["organizer"] != nil {
		t.Fatalf("technical organizer made a reservation visible: %v", cleaned)
	}
	cleaned, visible = meetingForDisplay(M{"organizer": M{"name": sampleLegacyExchangeDN, "address": sampleLegacyExchangeDN}, "attendees": []M{}}, own)
	if visible {
		t.Fatalf("technical-only calendar entry was visible: %v", cleaned)
	}
}

func TestNamedLegacyExchangeOrganizerRemainsVisibleWithoutAddress(t *testing.T) {
	own := map[string]bool{"owner@example.test": true, "name:owner person": true}
	meeting := M{"organizer": M{"name": "Colleague Person", "address": sampleLegacyExchangeDN}, "attendees": []M{}}
	cleaned, visible := meetingForDisplay(meeting, own)
	if !visible || str(meetingPerson(cleaned["organizer"]), "name") != "Colleague Person" || str(meetingPerson(cleaned["organizer"]), "address") != "" {
		t.Fatalf("named organizer was lost or legacy address leaked: %v", cleaned)
	}
	meeting["organizer"] = M{"name": "Owner Person", "address": sampleLegacyExchangeDN}
	if _, visible = meetingForDisplay(meeting, own); visible {
		t.Fatal("owner's personal calendar reservation remained visible")
	}
	meeting["attendees"] = []M{{"name": "Colleague Person", "address": sampleLegacyExchangeDN}}
	cleaned, visible = meetingForDisplay(meeting, own)
	if !visible || str(meetingPerson(meetingAttendees(cleaned["attendees"])[0]), "address") != "" {
		t.Fatalf("named legacy attendee was lost or address leaked: %v", cleaned)
	}
}

func TestSavedCalendarReservationsAreHiddenWithoutReimport(t *testing.T) {
	s := testServer(t)
	var soloID string
	_, err := s.job(context.Background(), func(q *request) bool {
		source := q.insert("communication_sources", M{"id": "calendar", "label": "Calendar", "source_type": "exchange", "enabled": true, "settings": M{"primary_smtp_address": "owner@example.test"}})
		start, end := time.Now().UTC().Add(-5*time.Minute), time.Now().UTC().Add(25*time.Minute)
		for _, spec := range []struct {
			uid, title string
			attendees  []M
		}{
			{"solo-one", "Reservation one", []M{{"name": sampleLegacyExchangeDN, "address": sampleLegacyExchangeDN}}},
			{"solo-two", "Reservation two", []M{{"name": "", "address": "x500:" + sampleLegacyExchangeDN}}},
			{"technical-only", "Reservation three", []M{}},
			{"team", "Team meeting", []M{{"name": "", "address": sampleLegacyExchangeDN}, {"name": "Colleague", "address": "colleague@example.test"}}},
			{"named-legacy", "Named organizer meeting", []M{}},
		} {
			event := q.insert("communication_events", M{"source_id": source["id"], "source_type": "exchange", "external_id": spec.uid, "event_type": "meeting_invitation", "body": spec.title, "occurred_at": start, "content_hash": spec.uid})
			organizer := M{"name": "Owner", "address": "owner@example.test"}
			if spec.uid == "technical-only" {
				organizer = M{"name": sampleLegacyExchangeDN, "address": sampleLegacyExchangeDN}
			} else if spec.uid == "named-legacy" {
				organizer = M{"name": "Colleague Person", "address": sampleLegacyExchangeDN}
			}
			meeting := q.insert("meetings", M{"source_id": source["id"], "source_event_id": event["id"], "external_uid": spec.uid, "last_event_at": start, "title": spec.title, "starts_at": start, "ends_at": end, "organizer": organizer, "attendees": spec.attendees})
			if spec.uid == "solo-one" {
				soloID = str(meeting, "id")
			}
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	listed := call(t, s, "GET", "/api/v1/meetings?limit=10", nil, 200).(map[string]any)
	items := listed["items"].([]any)
	if len(items) != 2 || listed["has_more"] != false {
		t.Fatalf("saved reservations are still listed: %v", listed)
	}
	byTitle := map[string]map[string]any{}
	for _, item := range items {
		meeting := item.(map[string]any)
		byTitle[meeting["title"].(string)] = meeting
	}
	if byTitle["Team meeting"] == nil || byTitle["Named organizer meeting"] == nil {
		t.Fatalf("real meeting missing: %v", listed)
	}
	if organizer := byTitle["Named organizer meeting"]["organizer"].(map[string]any); organizer["address"] == sampleLegacyExchangeDN {
		t.Fatalf("legacy organizer address is visible: %v", organizer)
	}
	attendees := byTitle["Team meeting"]["attendees"].([]any)
	if len(attendees) != 1 || attendees[0].(map[string]any)["address"] != "colleague@example.test" {
		t.Fatalf("technical address is visible: %v", attendees)
	}
	plan := call(t, s, "GET", "/api/v1/plans/today", nil, 200).(map[string]any)
	if meetings := plan["meetings"].([]any); len(meetings) != 2 {
		t.Fatalf("reservation remains in today's plan: %v", meetings)
	}
	call(t, s, "GET", "/api/v1/meetings/"+soloID+"/context", nil, 404)
}
