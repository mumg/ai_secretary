package server

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func syntheticCalendarPair() (M, M) {
	invitation := M{"id": "mail", "source_id": "synthetic-exchange", "external_uid": "synthetic-series", "title": "Учебная встреча по модулю", "starts_at": "2026-01-08T07:00:00Z", "ends_at": "2026-01-08T08:00:00Z", "last_event_at": "2026-01-07T10:00:06Z", "status": "CONFIRMED", "organizer": M{"address": "organizer@example.test"}, "attendees": []M{{"address": "guest@example.test"}}, "location": "https://meet.example.test/synthetic-room", "mts_link_keys": []string{"id:synthetic-room"}}
	occurrence := workflowClone(invitation)
	occurrence["id"], occurrence["external_uid"] = "calendar", "synthetic-series::20260108T070000Z::synthetic-item"
	occurrence["last_event_at"] = "2026-01-07T10:00:00Z"
	occurrence["attendees"] = []M{{"address": "guest@example.test"}, {"address": "organizer@example.test"}}
	occurrence["raw_headers"] = M{"Calendar-View": true, "Calendar-Event": M{"uid": occurrence["external_uid"], "series_uid": "synthetic-series", "calendar_view": true, "recurring": true}}
	return invitation, occurrence
}

func TestCalendarInvitationAliasesRequireVerifiedOccurrence(t *testing.T) {
	invitation, occurrence := syntheticCalendarPair()
	for _, rows := range [][]M{{invitation, occurrence}, {occurrence, invitation}} {
		aliases := calendarInvitationAliases(rows)
		if len(aliases) != 1 || aliases["mail"] != "calendar" {
			t.Fatal("invitation and calendar occurrence remain separate", aliases)
		}
	}
	for name, change := range map[string]func(M){
		"different source":      func(m M) { m["source_id"] = "other-source" },
		"different series":      func(m M) { obj(obj(m, "raw_headers"), "Calendar-Event")["series_uid"] = "other-series" },
		"different time":        func(m M) { m["starts_at"] = "2026-01-08T07:30:00Z" },
		"different end":         func(m M) { m["ends_at"] = "2026-01-08T08:30:00Z" },
		"different title":       func(m M) { m["title"] = "Другой учебный модуль" },
		"different organizer":   func(m M) { m["organizer"] = M{"address": "other@example.test"} },
		"missing organizer":     func(m M) { delete(m, "organizer") },
		"different link":        func(m M) { m["mts_link_keys"] = []string{"id:another-room"} },
		"missing link":          func(m M) { delete(m, "mts_link_keys") },
		"not a calendar record": func(m M) { delete(m, "raw_headers") },
		"stale cancellation":    func(m M) { m["status"] = "CANCELLED" },
	} {
		t.Run(name, func(t *testing.T) {
			other := workflowClone(occurrence)
			change(other)
			if aliases := calendarInvitationAliases([]M{invitation, other}); len(aliases) != 0 {
				t.Fatal("unverified meeting was hidden", aliases)
			}
		})
	}
	other := workflowClone(occurrence)
	other["id"], other["external_uid"] = "calendar-copy", "synthetic-series::20260108T070000Z::other-item"
	if aliases := calendarInvitationAliases([]M{invitation, occurrence, other}); len(aliases) != 0 {
		t.Fatal("ambiguous calendar records were collapsed", aliases)
	}
	occurrence["status"], occurrence["last_event_at"] = "CANCELLED", "2026-01-07T11:00:00Z"
	if aliases := calendarInvitationAliases([]M{invitation, occurrence}); aliases["mail"] != "calendar" {
		t.Fatal("cancelled occurrence left its invitation visible", aliases)
	}
}

func TestCalendarInvitationDuplicatesAcrossListsAndResultLinks(t *testing.T) {
	s := testServer(t)
	var invitationID, occurrenceID, resultID string
	policyJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "synthetic-exchange", "label": "Synthetic calendar", "source_type": "exchange"})
		invitation, occurrence := syntheticCalendarPair()
		start := q.now().Add(-5 * time.Minute).Truncate(time.Second)
		for _, record := range []M{invitation, occurrence} {
			delete(record, "id")
			record["starts_at"], record["ends_at"] = start, start.Add(time.Hour)
			headers := record["raw_headers"]
			if headers == nil {
				headers = M{}
			}
			delete(record, "raw_headers")
			event := q.createEvent(M{"source_id": "synthetic-exchange", "source_type": "exchange", "external_id": record["external_uid"], "event_type": "meeting_invitation", "subject": record["title"], "body": "Synthetic invitation", "occurred_at": start, "content_hash": record["external_uid"], "raw_headers": headers})
			record["source_event_id"] = event["id"]
			meeting := q.insert("meetings", record)
			if invitationID == "" {
				invitationID = str(meeting, "id")
				// A later insert must invalidate a previously empty alias cache.
				_ = q.calendarMeetingAliases()
			} else {
				occurrenceID = str(meeting, "id")
			}
		}
		if q.canonicalCalendarMeetingID(invitationID) != occurrenceID {
			t.Fatal("new occurrence did not invalidate the alias cache")
		}
		followup := q.createEvent(M{"source_id": "synthetic-exchange", "source_type": "exchange", "external_id": "synthetic-followup", "event_type": "email", "body": "Synthetic meeting results", "occurred_at": start, "content_hash": "synthetic-followup"})
		result := q.insert("meeting_results", M{"source_id": "synthetic-exchange", "source_event_id": followup["id"], "calendar_meeting_id": invitationID, "origin_type": "email_followup", "transcript_status": "email", "title": invitation["title"], "starts_at": start, "ends_at": start.Add(time.Hour), "summary": "Согласован учебный шаг.", "mts_link_keys": []string{"id:synthetic-room"}})
		resultID = str(result, "id")
	})
	listed := M(call(t, s, "GET", "/api/v1/meetings?limit=1", nil, 200).(map[string]any))
	items := workflowRecords(listed["items"])
	if len(items) != 1 || items[0]["id"] != occurrenceID || boolean(listed, "has_more") {
		t.Fatal("calendar pagination still includes the invitation", listed)
	}
	plan := M(call(t, s, "GET", "/api/v1/plans/today", nil, 200).(map[string]any))
	if meetings := workflowRecords(plan["meetings"]); len(meetings) != 1 || meetings[0]["id"] != occurrenceID {
		t.Fatal("today's plan still includes the invitation", meetings)
	}
	replica := M(call(t, s, "GET", "/api/v1/mobile/replica/meetings?limit=1", nil, 200).(map[string]any))
	if ids := stringsArray(replica["ids"]); len(ids) != 1 || ids[0] != occurrenceID || boolean(replica, "has_more") || num(replica, "total") != 1 {
		t.Fatal("mobile snapshot still includes the invitation", replica)
	}
	for _, id := range []string{invitationID, occurrenceID} {
		context := M(call(t, s, "GET", "/api/v1/meetings/"+id+"/context", nil, 200).(map[string]any))
		if obj(context, "meeting")["id"] != occurrenceID || context["meeting_result_id"] != resultID {
			t.Fatal("duplicate alias lost the linked result", context)
		}
	}
	policyJob(t, s, func(q *request) {
		if q.notificationRelevant(M{"kind": "MEETING_CONTEXT_READY", "object_id": invitationID}) {
			t.Fatal("a queued invitation notification remained relevant")
		}
		row := q.get("meeting_results", resultID)
		read := q.resultRead(workflowClone(row), false)
		if row["calendar_meeting_id"] != invitationID || read["calendar_meeting_id"] != occurrenceID {
			t.Fatal("result source link was changed or exposed as a duplicate")
		}
		plan := analyticsPlan("meetings", "count")
		if result := q.chatAnalyticsExecute(M{"all_projects": true}, plan); !strings.Contains(str(result, "answer"), "**1**") {
			t.Fatal("analytics double counted the meeting", result)
		}
	})
	// A snapshot predating the calendar row must retain its invitation.
	policySQL(t, s, "UPDATE meetings SET created_at=now()-interval '2 minutes' WHERE id=$1", invitationID)
	policySQL(t, s, "UPDATE meetings SET created_at=now() WHERE id=$1", occurrenceID)
	snapshot := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339Nano)
	before := M(call(t, s, "GET", "/api/v1/mobile/replica/meetings?snapshot="+url.QueryEscape(snapshot), nil, 200).(map[string]any))
	if ids := stringsArray(before["ids"]); len(ids) != 1 || ids[0] != invitationID {
		t.Fatal("future calendar row changed an earlier snapshot", before)
	}
	if count := policyCount(t, s, "meetings"); count != 2 {
		t.Fatal("deduplication deleted a source record", count)
	}
}
