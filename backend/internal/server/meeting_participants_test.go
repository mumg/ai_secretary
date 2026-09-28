package server

import (
	"context"
	"testing"
	"time"
)

const legacyTechnicalAddress = "/O=EXAMPLE/OU=EXCHANGE ADMINISTRATIVE GROUP (FYDIBOHF23SPDLT)/CN=RECIPIENTS/CN=SAMPLE12345"

func TestMeetingForDisplayRemovesTechnicalExchangePeople(t *testing.T) {
	own := map[string]bool{"owner@example.test": true}
	solo := M{"organizer": M{"name": "Owner", "address": "owner@example.test"}, "attendees": []M{{"name": "Тестовый участник", "address": legacyTechnicalAddress}, {"name": "Owner", "address": "owner@example.test"}}}
	cleaned, visible := meetingForDisplay(solo, own)
	if visible || len(meetingAttendees(cleaned["attendees"])) != 1 {
		t.Fatalf("reservation was visible or technical participant remained: %v", cleaned)
	}
	solo["attendees"] = append(solo["attendees"].([]M), M{"name": "Colleague", "address": "colleague@example.test"})
	cleaned, visible = meetingForDisplay(solo, own)
	if !visible || len(meetingAttendees(cleaned["attendees"])) != 2 {
		t.Fatalf("real meeting was hidden or participants were lost: %v", cleaned)
	}
	technicalOrganizer := M{"organizer": M{"name": "Technical", "address": legacyTechnicalAddress}, "attendees": []M{{"name": "Owner", "address": "owner@example.test"}}}
	cleaned, visible = meetingForDisplay(technicalOrganizer, own)
	if visible || cleaned["organizer"] != nil {
		t.Fatalf("technical organizer made a reservation visible: %v", cleaned)
	}
	cleaned, visible = meetingForDisplay(M{"organizer": M{"name": "Тестовый участник", "address": legacyTechnicalAddress}, "attendees": []M{}}, own)
	if visible {
		t.Fatalf("technical-only calendar entry was visible: %v", cleaned)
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
			{"solo-one", "Reservation one", []M{{"name": "Тестовый участник", "address": legacyTechnicalAddress}}},
			{"solo-two", "Reservation two", []M{{"name": "Technical", "address": "x500:" + legacyTechnicalAddress}}},
			{"technical-only", "Reservation three", []M{}},
			{"team", "Team meeting", []M{{"name": "Technical", "address": legacyTechnicalAddress}, {"name": "Colleague", "address": "colleague@example.test"}}},
		} {
			event := q.insert("communication_events", M{"source_id": source["id"], "source_type": "exchange", "external_id": spec.uid, "event_type": "meeting_invitation", "body": spec.title, "occurred_at": start, "content_hash": spec.uid})
			organizer := M{"name": "Owner", "address": "owner@example.test"}
			if spec.uid == "technical-only" {
				organizer = M{"name": "Тестовый участник", "address": legacyTechnicalAddress}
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
	listed := call(t, s, "GET", "/api/v1/meetings?limit=1", nil, 200).(map[string]any)
	items := listed["items"].([]any)
	if len(items) != 1 || listed["has_more"] != false || items[0].(map[string]any)["title"] != "Team meeting" {
		t.Fatalf("saved reservations are still listed: %v", listed)
	}
	attendees := items[0].(map[string]any)["attendees"].([]any)
	if len(attendees) != 1 || attendees[0].(map[string]any)["address"] != "colleague@example.test" {
		t.Fatalf("technical address is visible: %v", attendees)
	}
	plan := call(t, s, "GET", "/api/v1/plans/today", nil, 200).(map[string]any)
	if meetings := plan["meetings"].([]any); len(meetings) != 1 {
		t.Fatalf("reservation remains in today's plan: %v", meetings)
	}
	call(t, s, "GET", "/api/v1/meetings/"+soloID+"/context", nil, 404)
}
