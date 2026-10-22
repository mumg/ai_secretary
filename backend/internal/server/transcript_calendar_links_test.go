package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestTranscriptCalendarBackfillAdvancesPastUnmatchedBatch(t *testing.T) {
	s := testServer(t)
	plugin, meeting, transcript := transcriptCalendarFixture(t, s)
	policyJob(t, s, func(q *request) {
		var target M
		for i := 1; i <= 101; i++ {
			external := fmt.Sprintf("synthetic-archive-%d", i)
			event := q.createEvent(M{"source_id": plugin["source_id"], "source_type": "plugin", "external_id": external, "event_type": "meeting_transcript", "body": "Synthetic archived discussion", "occurred_at": transcript["occurred_at"], "content_hash": external})
			title := "Synthetic unmatched topic"
			if i == 101 {
				title = str(meeting, "title")
			}
			target = q.insert("meeting_results", M{"id": fmt.Sprintf("10000000-0000-4000-8000-%012d", i), "source_id": plugin["source_id"], "source_event_id": event["id"], "origin_type": "mts_transcript", "transcript_status": "ready", "title": title, "starts_at": transcript["starts_at"], "ends_at": transcript["ends_at"], "mts_link_keys": []string{"id:222"}})
		}
		q.linkUnmatchedTranscripts()
		if q.get("meeting_results", target["id"])["calendar_meeting_id"] != nil {
			t.Fatal("archive scan exceeded its bounded batch")
		}
		q.linkUnmatchedTranscripts()
		if q.get("meeting_results", target["id"])["calendar_meeting_id"] != meeting["id"] {
			t.Fatal("unmatched early records starved a later deterministic match")
		}
	})
}

func transcriptCalendarFixture(t *testing.T, s *Server) (M, M, M) {
	t.Helper()
	plugin := M(call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_calendar_transcripts", "label": "Synthetic transcripts", "permissions": []string{pluginMeetingWrite}}, 201).(map[string]any))
	call(t, s, "PUT", "/api/v1/external-task-sources/synthetic_calendar_mail", M{"label": "Synthetic calendar"}, 200)
	var meeting M
	policyJob(t, s, func(q *request) {
		event := q.createEvent(M{"source_id": "synthetic_calendar_mail", "source_type": "exchange", "external_id": "synthetic-invitation", "event_type": "meeting_invitation", "subject": "Synthetic review", "body": "https://my.mts-link.ru/j/111/222", "occurred_at": "2026-01-01T09:00:00Z", "content_hash": "synthetic-invitation"})
		meeting = q.insert("meetings", M{"source_id": "synthetic_calendar_mail", "source_event_id": event["id"], "external_uid": "synthetic-calendar-occurrence", "last_event_at": event["occurred_at"], "title": "Synthetic review", "starts_at": "2026-01-01T10:00:00Z", "ends_at": "2026-01-01T11:00:00Z", "status": "CONFIRMED", "mts_link_keys": []string{"id:222"}})
	})
	transcript := M{"transcript_id": "synthetic-transcript", "event_session_id": "222", "event_id": "333", "title": "Synthetic review", "body": "Synthetic discussion", "starts_at": "2026-01-01T10:05:00Z", "ends_at": "2026-01-01T10:45:00Z", "occurred_at": "2026-01-01T10:45:00Z", "meeting_url": "https://my.mts-link.ru/j/111/222"}
	return plugin, meeting, transcript
}

func TestTranscriptImportLinksBeforeAnalysisAndRepairsReplay(t *testing.T) {
	s := testServer(t)
	plugin, meeting, transcript := transcriptCalendarFixture(t, s)
	importBatch := func(nonce string) M {
		return signedPluginPathCall(t, s, "synthetic_calendar_transcripts", str(plugin, "secret"), nonce, "meetings:batch", M{"transcripts": []M{transcript}}, 200)
	}
	importBatch("synthetic_transcript_calendar_nonce_01")
	var result M
	checkLink := func() {
		t.Helper()
		policyJob(t, s, func(q *request) {
			result = q.one(`SELECT * FROM meeting_results WHERE transcript_id='synthetic-transcript'`)
			event := q.get("communication_events", result["source_event_id"])
			if result["calendar_meeting_id"] != meeting["id"] || event["analysis_state"] != "PENDING" || result["analyzed_at"] != nil || str(result, "summary") != "" {
				t.Fatal("link waits for analysis or changed its result/state")
			}
		})
	}
	checkLink()
	policyJob(t, s, func(q *request) {
		q.update("meeting_results", result["id"], M{"calendar_meeting_id": nil})
	})
	if replay := importBatch("synthetic_transcript_calendar_nonce_02"); num(replay, "unchanged") != 1 {
		t.Fatal("unchanged replay duplicated or changed a transcript")
	}
	checkLink()
	policyJob(t, s, func(q *request) {
		q.update("meeting_results", result["id"], M{"calendar_meeting_id": nil, "calendar_link_manual": true})
	})
	importBatch("synthetic_transcript_calendar_nonce_03")
	policyJob(t, s, func(q *request) {
		if got := q.get("meeting_results", result["id"]); got["calendar_meeting_id"] != nil || !boolean(got, "calendar_link_manual") {
			t.Fatal("replay undid a manual disassociation")
		}
	})
	if policyCount(t, s, "meeting_results") != 1 || policyCount(t, s, "tasks") != 0 || policyCount(t, s, "meeting_result_mailings") != 0 {
		t.Fatal("linking duplicated records or created tasks/mail")
	}
}

func TestTranscriptCalendarBackfillPreservesAmbiguityAndAnalysis(t *testing.T) {
	s := testServer(t)
	plugin, meeting, transcript := transcriptCalendarFixture(t, s)
	signedPluginPathCall(t, s, "synthetic_calendar_transcripts", str(plugin, "secret"), "synthetic_transcript_backfill_nonce_01", "meetings:batch", M{"transcripts": []M{transcript}}, 200)
	var modelCalls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		modelCalls.Add(1)
		writeJSON(w, 200, M{"message": M{"content": `{"matches":true,"confidence":1,"evidence":"Synthetic topic"}`}})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": model.URL, "model": "synthetic-calendar-model"}}}, 200)
	policyJob(t, s, func(q *request) {
		repair := q.one(`SELECT * FROM meeting_results WHERE transcript_id='synthetic-transcript'`)
		q.update("meeting_results", repair["id"], M{"calendar_meeting_id": nil})
		seed := func(title string, extra M) M {
			event := q.createEvent(M{"source_id": plugin["source_id"], "source_type": "plugin", "external_id": newID(), "event_type": "meeting_transcript", "body": "Synthetic archived transcript", "occurred_at": "2026-01-01T10:45:00Z", "content_hash": newID(), "semantic_summary": "Synthetic existing summary", "analysis_result": M{"summary": "Synthetic existing summary", "calendar_topic_match": M{"retained": true}}})
			values := M{"source_id": plugin["source_id"], "source_event_id": event["id"], "origin_type": "mts_transcript", "transcript_status": "ready", "title": title, "starts_at": transcript["starts_at"], "ends_at": transcript["ends_at"], "mts_link_keys": []string{"id:222"}}
			for key, value := range extra {
				values[key] = value
			}
			return q.insert("meeting_results", values)
		}
		unknown := seed("Synthetic different topic", nil)
		manual := seed("Synthetic review", M{"calendar_link_manual": true})
		linked := seed("Synthetic semantically confirmed topic", M{"calendar_meeting_id": meeting["id"]})
		// Two distinct parallel occurrences must not be guessed from their room.
		for _, uid := range []string{"synthetic-parallel-a", "synthetic-parallel-b"} {
			q.insert("meetings", M{"source_id": "synthetic_calendar_mail", "source_event_id": meeting["source_event_id"], "external_uid": uid, "last_event_at": "2026-01-01T09:00:00Z", "title": "Synthetic parallel topic", "starts_at": meeting["starts_at"], "ends_at": meeting["ends_at"], "status": "CONFIRMED", "mts_link_keys": []string{"id:222"}})
		}
		ambiguous := seed("Synthetic parallel topic", nil)
		protected := []M{unknown, manual, linked, ambiguous}
		beforeEvents := map[string]string{}
		for _, row := range protected {
			beforeEvents[str(row, "id")] = hash(q.get("communication_events", row["source_event_id"]))
		}
		for i := 0; i < 4; i++ {
			q.linkUnmatchedTranscripts()
		}
		if got := q.get("meeting_results", repair["id"]); got["calendar_meeting_id"] != meeting["id"] || got["analyzed_at"] != nil {
			t.Fatal("archive repair did not restore the deterministic link before analysis")
		}
		for _, row := range protected {
			if hash(q.get("meeting_results", row["id"])) != hash(row) || hash(q.get("communication_events", row["source_event_id"])) != beforeEvents[str(row, "id")] {
				t.Fatal("repair changed an ambiguous/manual/previously confirmed link or its analysis")
			}
		}
		if q.get("communication_events", repair["source_event_id"])["analysis_state"] != "PENDING" {
			t.Fatal("archive repair changed pending analysis")
		}
	})
	if modelCalls.Load() != 0 || policyCount(t, s, "meeting_result_mailings") != 0 || policyCount(t, s, "tasks") != 0 {
		t.Fatal("archive repair invoked a model or created tasks/mail")
	}
}
