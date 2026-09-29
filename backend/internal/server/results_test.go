package server

import (
	"context"
	"testing"
	"time"
)

func TestEmailResultMatchesDatedRecurringMeeting(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	meeting := func(id string, day int) M {
		start := time.Date(2026, 9, day, 14, 0, 0, 0, loc)
		return M{"id": id, "title": "Обсуждение архитектуры проекта", "starts_at": start, "ends_at": start.Add(time.Hour), "status": "CONFIRMED", "mts_link_keys": []string{"id:series"}}
	}
	candidates := []M{meeting("old", 21), meeting("previous", 25), meeting("current", 28)}
	event := M{"occurred_at": time.Date(2026, 9, 28, 14, 27, 0, 0, loc), "subject": "Re: Резюме встречи группы от 21.09: Обсуждение архитектуры проекта", "body": "Добрый день!\n\nРезюме встречи группы от 28.09:\nОбсудили архитектуру.\n\n-----Original Appointment-----\nРезюме встречи группы от 21.09: старый текст"}
	result := M{"title": "Обсуждение архитектуры проекта", "mts_link_keys": []string{"id:series"}}
	if got := emailCalendar(event, result, candidates, loc); got == nil || got["id"] != "current" {
		t.Fatalf("current in-progress meeting not selected: %v", got)
	}
	event["body"] = "Резюме встречи группы от 21.09:\nПозднее письмо о прошлой встрече."
	if got := emailCalendar(event, result, candidates, loc); got == nil || got["id"] != "old" {
		t.Fatalf("explicit prior date was ignored: %v", got)
	}
	event["body"] = "Обсудили архитектуру без явной даты."
	if got := emailCalendar(event, result, candidates, loc); got != nil {
		t.Fatalf("ambiguous in-progress series was linked: %v", got)
	}
	event["body"] = "Резюме встречи группы от 28.09:\nОбсудили архитектуру."
	result["mts_link_keys"] = []string{"id:other"}
	if got := emailCalendar(event, result, candidates, loc); got != nil {
		t.Fatalf("different meeting link was accepted: %v", got)
	}
	result["mts_link_keys"] = nil
	if got := emailCalendar(event, result, candidates, loc); got == nil || got["id"] != "current" {
		t.Fatalf("unique title and explicit date without a meeting URL were ignored: %v", got)
	}
	result["mts_link_keys"] = []string{"id:series"}
	candidates = append(candidates, meeting("duplicate", 28))
	if got := emailCalendar(event, result, candidates, loc); got != nil {
		t.Fatalf("duplicate calendar occurrences were linked: %v", got)
	}
}

func TestEmailResultDateAndDirectReference(t *testing.T) {
	loc := time.UTC
	start := time.Date(2026, 9, 28, 11, 0, 0, 0, loc)
	meeting := M{"id": "one", "title": "Архитектурное обсуждение", "starts_at": start, "ends_at": start.Add(time.Hour), "status": "CONFIRMED", "raw_headers": M{"Message-ID": "<invitation@example.test>"}}
	event := M{"occurred_at": start.AddDate(0, 0, 60), "subject": "Итоги: Архитектурное обсуждение", "body": "Здравствуйте.\nИтоги встречи от 28.09.2026:\nПринято решение.", "raw_headers": M{"In-Reply-To": "<invitation@example.test>"}}
	result := M{"title": "Архитектурное обсуждение"}
	if got := emailCalendar(event, result, []M{meeting}, loc); got == nil || got["id"] != "one" {
		t.Fatalf("late recap with direct invitation reference was lost: %v", got)
	}
	delete(event, "raw_headers")
	result["mts_link_keys"] = []string{"id:unique"}
	meeting["mts_link_keys"] = []string{"id:unique"}
	if got := emailCalendar(event, result, []M{meeting}, loc); got == nil || got["id"] != "one" {
		t.Fatalf("dated recap sent weeks later was lost: %v", got)
	}
	event["body"] = "Здравствуйте.\n-----Original Appointment-----\nИтоги встречи от 28.09.2026: старый текст"
	other := M{"id": "two", "title": meeting["title"], "starts_at": start.AddDate(0, 0, 2), "ends_at": start.AddDate(0, 0, 2).Add(time.Hour), "status": "CONFIRMED", "mts_link_keys": []string{"id:unique"}}
	if got := emailCalendar(event, result, []M{meeting, other}, loc); got != nil {
		t.Fatalf("quoted date was treated as current content: %v", got)
	}
	event["body"] = "Итоги встречи от 30.09.2026: новое резюме"
	event["raw_headers"] = M{"References": "<invitation@example.test>"}
	if got := emailCalendar(event, result, []M{meeting, other}, loc); got != nil {
		t.Fatalf("conflicting direct reference and explicit date were accepted: %v", got)
	}
}

func TestManualEmailResultCalendarLinkSurvivesRefresh(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/external-task-sources/source", M{"label": "Source"}, 200)
	start := time.Now().UTC().Add(-72 * time.Hour).Truncate(time.Second)
	var meetingID, resultID string
	_, err := s.job(context.Background(), func(q *request) bool {
		invitation := q.insert("communication_events", M{"source_id": "source", "source_type": "exchange", "external_id": "calendar", "event_type": "meeting_invitation", "body": "Project review", "occurred_at": start, "content_hash": "invitation"})
		meeting := q.insert("meetings", M{"source_id": "source", "source_event_id": invitation["id"], "external_uid": "calendar", "last_event_at": start, "title": "Project review", "starts_at": start, "ends_at": start.Add(time.Hour), "mts_link_keys": []string{"id:series"}})
		followup := q.insert("communication_events", M{"source_id": "source", "source_type": "exchange", "external_id": "followup", "event_type": "email", "body": "Meeting results", "occurred_at": start.Add(48 * time.Hour), "content_hash": "followup"})
		result := q.insert("meeting_results", M{"source_id": "source", "source_event_id": followup["id"], "origin_type": "email_followup", "transcript_status": "email", "title": "Project review", "starts_at": followup["occurred_at"], "ends_at": followup["occurred_at"], "mts_link_keys": []string{"id:series"}})
		meetingID, resultID = str(meeting, "id"), str(result, "id")
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	listed := call(t, s, "GET", "/api/v1/meetings?history=1&q=Project%20review", nil, 200).(map[string]any)
	if len(listed["items"].([]any)) != 1 {
		t.Fatalf("historical meeting missing: %v", listed)
	}
	call(t, s, "PUT", "/api/v1/meeting-results/"+resultID+"/calendar-meeting", M{"meeting_id": meetingID}, 200)
	_, err = s.job(context.Background(), func(q *request) bool {
		q.refreshResultLinks(q.get("meetings", meetingID))
		result := q.get("meeting_results", resultID)
		if result["calendar_meeting_id"] != meetingID || !boolean(result, "calendar_link_manual") {
			t.Errorf("manual link overwritten: %v", result)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	call(t, s, "PUT", "/api/v1/meeting-results/"+resultID+"/calendar-meeting", M{"meeting_id": nil}, 200)
	_, err = s.job(context.Background(), func(q *request) bool {
		q.refreshResultLinks(q.get("meetings", meetingID))
		result := q.get("meeting_results", resultID)
		if result["calendar_meeting_id"] != nil || !boolean(result, "calendar_link_manual") {
			t.Errorf("manual unlink overwritten: %v", result)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestManualTranscriptCalendarLinkSurvivesAutomaticMatching(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/external-task-sources/source", M{"label": "Source"}, 200)
	start := time.Now().UTC().Add(-48 * time.Hour).Truncate(time.Second)
	var meetingID, resultID string
	_, err := s.job(context.Background(), func(q *request) bool {
		invitation := q.insert("communication_events", M{"source_id": "source", "source_type": "exchange", "external_id": "calendar-transcript", "event_type": "meeting_invitation", "body": "Review", "occurred_at": start, "content_hash": "calendar-transcript"})
		meeting := q.insert("meetings", M{"source_id": "source", "source_event_id": invitation["id"], "external_uid": "calendar-transcript", "last_event_at": start, "title": "Review", "starts_at": start, "ends_at": start.Add(time.Hour), "status": "CONFIRMED", "mts_link_keys": []string{"id:other"}})
		transcript := q.insert("communication_events", M{"source_id": "source", "source_type": "mts_link", "external_id": "transcript-manual", "event_type": "meeting_transcript", "body": "Review", "occurred_at": start.Add(time.Hour), "content_hash": "transcript-manual"})
		result := q.insert("meeting_results", M{"source_id": "source", "source_event_id": transcript["id"], "origin_type": "mts_transcript", "transcript_status": "ready", "title": "Review", "starts_at": start.Add(time.Minute), "ends_at": start.Add(30 * time.Minute), "mts_link_keys": []string{"id:room"}})
		meetingID, resultID = str(meeting, "id"), str(result, "id")
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	call(t, s, "PUT", "/api/v1/meeting-results/"+resultID+"/calendar-meeting", M{"meeting_id": meetingID}, 200)
	_, err = s.job(context.Background(), func(q *request) bool {
		result := q.get("meeting_results", resultID)
		q.linkTranscript(result, q.get("communication_events", result["source_event_id"]), q.calendarCandidates())
		result = q.get("meeting_results", resultID)
		if result["calendar_meeting_id"] != meetingID || !boolean(result, "calendar_link_manual") || !timestamp(result["starts_at"]).Equal(start.Add(time.Minute)) {
			t.Errorf("manual transcript link or original timing lost: %v", result)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}
