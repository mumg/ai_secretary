package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEndlessRoomImportsTranscriptListWithoutActivitySession(t *testing.T) {
	s := testServer(t)
	now := time.Now().UTC()
	started := now.Add(-time.Hour)
	finished := now.Add(-30 * time.Minute)
	var pageTwo bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/eventsessions/schedule":
			writeJSON(w, 200, M{"data": M{"items": []any{}}})
		case "/api/eventsessions/endless":
			writeJSON(w, 200, M{"data": M{"items": []M{{"hasTranscripts": true, "link": "https://mts.mts-link.ru/j/MTC/123/session/456", "eventSession": M{"id": 456, "eventId": 123, "name": "Тестовая встреча", "isEndless": true, "startsAt": now.Add(-24 * time.Hour).Format(time.RFC3339)}}}}})
		case "/api/event-sessions/activity-sessions/transcript-states":
			writeJSON(w, 200, M{"data": []any{}})
		case "/api/event-sessions/456/transcript/list":
			if r.URL.Query().Get("cursor") == "next" {
				pageTwo = true
				writeJSON(w, 200, M{"data": M{"items": []M{{"transcriptId": 999, "createdAt": now.AddDate(0, 0, -40).Format(time.RFC3339)}}}})
			} else {
				writeJSON(w, 200, M{"data": M{"items": []M{{"transcriptId": 789, "createdAt": finished.Format(time.RFC3339)}}, "nextPageCursor": "next"}})
			}
		case "/api/transcript/789/details":
			writeJSON(w, 200, M{"data": M{"transcriptName": "Тестовая встреча", "createdAt": finished.Format(time.RFC3339), "ownerName": "Тестовый пользователь"}})
		case "/api/transcript/789":
			writeJSON(w, 200, M{"data": M{"items": []M{{"nickname": "Участник А", "text": "Обсудили тестовый вопрос", "dateTime": started.Format(time.RFC3339)}, {"nickname": "Участник Б", "text": "Согласовали тестовое решение", "dateTime": finished.Format(time.RFC3339)}}}})
		default:
			t.Errorf("unexpected MTS endpoint: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer upstream.Close()
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mts", "label": "MTS", "source_type": "mts_link", "settings": M{"base_url": upstream.URL}, "credential": "access"}, 201)
	for i := 0; i < 2; i++ {
		_, err := s.job(context.Background(), func(q *request) bool {
			if imported := q.mtsSync(q.get("communication_sources", "mts"), false); imported != 1-i {
				t.Errorf("sync %d imported %d transcripts", i, imported)
			}
			return true
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !pageTwo {
		t.Fatal("transcript list cursor was not followed")
	}
	results := call(t, s, "GET", "/api/v1/meeting-results", nil, 200).(map[string]any)["items"].([]any)
	if len(results) != 1 || results[0].(map[string]any)["title"] != "Тестовая встреча" {
		t.Fatal("endless room transcript missing from results", results)
	}
	var basis string
	if err := s.Pool.QueryRow(context.Background(), "SELECT raw_headers::jsonb->'MTS-Link'->>'time_basis' FROM communication_events WHERE external_id='transcript:789'").Scan(&basis); err != nil || basis != "transcript" {
		t.Fatal("endless room time was not taken from transcript", basis, err)
	}
	_, err := s.job(context.Background(), func(q *request) bool {
		event := q.one("SELECT * FROM communication_events WHERE external_id='transcript:789'")
		result := q.one("SELECT * FROM meeting_results WHERE source_event_id=$1", event["id"])
		invitation := q.insert("communication_events", M{"source_id": "mts", "source_type": "exchange", "external_id": "calendar-789", "event_type": "meeting_invitation", "body": "https://my.mts-link.ru/j/111/222/stream-new/123", "occurred_at": started, "content_hash": "calendar-789"})
		meeting := q.insert("meetings", M{"source_id": "mts", "source_event_id": invitation["id"], "external_uid": "calendar-789", "last_event_at": started, "title": "Обсуждение тестового каталога", "starts_at": started.Add(-time.Minute), "ends_at": finished.Add(time.Minute), "status": "CONFIRMED", "mts_link_keys": []string{"id:123"}})
		q.linkTranscript(result, event, q.calendarCandidates())
		if got := q.get("meeting_results", result["id"]); got["calendar_meeting_id"] != meeting["id"] {
			t.Error("exact occurrence ID was not linked", got)
		}
		// Simulate a transcript imported by an older release with only its
		// permanent room ID; the next sync must repair its calendar link.
		headers := obj(event, "raw_headers")
		delete(obj(headers, "MTS-Link"), "event_id")
		q.update("communication_events", event["id"], M{"raw_headers": headers})
		q.update("meeting_results", result["id"], M{"calendar_meeting_id": nil, "mts_link_keys": []string{"id:456"}})
		if imported := q.mtsSync(q.get("communication_sources", "mts"), false); imported != 0 {
			t.Errorf("duplicate transcript imported: %d", imported)
		}
		if got := q.get("meeting_results", result["id"]); got["calendar_meeting_id"] != meeting["id"] {
			t.Error("older transcript was not linked after resync", got)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMTSSyncClearsErrorAfterRecovery(t *testing.T) {
	s := testServer(t)
	var recovered atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !recovered.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, http.StatusOK, []any{})
	}))
	defer upstream.Close()
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mts", "label": "MTS", "source_type": "mts_link", "settings": M{"base_url": upstream.URL}, "credential": "test-token"}, 201)
	s.syncSources(context.Background())
	var status string
	var sourceError, message *string
	read := func() {
		t.Helper()
		if err := s.Pool.QueryRow(context.Background(), "SELECT s.last_error,c.status,c.message FROM communication_sources s JOIN component_statuses c ON c.id='source-'||s.id WHERE s.id='mts'").Scan(&sourceError, &status, &message); err != nil {
			t.Fatal(err)
		}
	}
	read()
	if status != "ERROR" || sourceError == nil || message == nil {
		t.Fatal("failed sync did not publish an error", status, sourceError, message)
	}
	// Allow the scheduled retry, then simulate the provider recovering.
	if _, err := s.Pool.Exec(context.Background(), "UPDATE component_statuses SET observed_at=now()-interval '1 day' WHERE id='source-mts'"); err != nil {
		t.Fatal(err)
	}
	recovered.Store(true)
	s.syncSources(context.Background())
	read()
	if status != "OK" || sourceError != nil || message != nil {
		t.Fatal("successful sync retained the previous error", status, sourceError, message)
	}
}

func TestMTSFailuresDescribeCauseWithoutExposingResponse(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		body, want string
	}{
		{"authorization", 401, `{"error":"private-token"}`, "SSO"},
		{"server", 503, `{"error":"private-token"}`, "HTTP 503"},
		{"invalid-json", 200, `private-token`, "JSON"},
		{"scalar", 200, `true`, "формат"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t)
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer model.Close()
			call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mts", "label": "MTS", "source_type": "mts_link", "settings": M{"base_url": model.URL}, "credential": "private-token"}, 201)
			result := call(t, s, "POST", "/api/v1/admin/sources/mts/test", nil, 502).(map[string]any)
			if !strings.Contains(str(result, "detail"), tc.want) || strings.Contains(str(result, "detail"), "private") {
				t.Fatal(result)
			}
			// Exercise the background transaction boundary and persisted status too.
			_, err := s.Pool.Exec(context.Background(), "UPDATE communication_sources SET last_error=NULL WHERE id='mts'")
			if err != nil {
				t.Fatal(err)
			}
			s.syncSources(context.Background())
			var message string
			if err = s.Pool.QueryRow(context.Background(), "SELECT last_error FROM communication_sources WHERE id='mts'").Scan(&message); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(message, tc.want) || strings.Contains(message, "private") {
				t.Fatal(message)
			}
			_, err = s.job(context.Background(), func(q *request) bool {
				q.mtsTranscript(q.get("communication_sources", "mts"), "test-transcript")
				return true
			})
			if err == nil {
				t.Fatal("transcript download suppressed an authentication/server/format error")
			}
		})
	}
}

func TestMTSArrayResponseAfterTokenRefresh(t *testing.T) {
	s := testServer(t)
	refreshed := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/accountUcaas/AccountUcaas.Refresh":
			var body M
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body["refreshToken"] != "old-refresh" {
				t.Error("refresh credential missing")
			}
			refreshed = true
			writeJSON(w, 200, M{"type": "Tokens", "value": M{"accessToken": "new-access", "refreshToken": "new-refresh"}})
		default:
			if r.Header.Get("Authorization") == "Bearer old-access" {
				w.WriteHeader(401)
				return
			}
			if r.Header.Get("Authorization") != "Bearer new-access" || r.Header.Get("Cookie") != "access=new-access" {
				t.Error("new credentials missing")
			}
			writeJSON(w, 200, []any{})
		}
	}))
	defer upstream.Close()
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mts", "label": "MTS", "source_type": "mts_link", "settings": M{"base_url": upstream.URL}, "credential": tokenPrefix + `{"access_token":"old-access","refresh_token":"old-refresh"}`}, 201)
	s.syncSources(context.Background())
	_, err := s.job(context.Background(), func(q *request) bool {
		row := q.get("communication_sources", "mts")
		access, refresh := q.sourceTokens(row)
		if access != "new-access" || refresh != "new-refresh" || row["last_error"] != nil || row["last_sync_at"] == nil {
			t.Error("refresh or sync state was not preserved")
		}
		return false
	})
	if err != nil || !refreshed {
		t.Fatal("refresh failed", err)
	}
}

func TestSSOResponseStillRequiresObject(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, []any{}) }))
	defer upstream.Close()
	_, status, err := requestJSON(context.Background(), "POST", upstream.URL, nil, nil)
	if status != 200 || err == nil {
		t.Fatal("SSO accepted an array", status, err)
	}
}
