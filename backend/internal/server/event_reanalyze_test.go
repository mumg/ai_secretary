package server

import (
	"context"
	"testing"
	"time"
)

// FAILED events are never picked by the worker again; the analyze route is
// the only way to return them to the queue.
func TestFailedEventReanalyze(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail-retry", "label": "Почта", "source_type": "imap", "enabled": false}, 201)
	created := M(call(t, s, "POST", "/api/v1/events", M{
		"source_id": "mail-retry", "source_type": "imap", "external_id": "failed-1",
		"thread_external_id": "failed-thread", "event_type": "email", "direction": "INCOMING",
		"body": "Синтетическое письмо для проверки повторного анализа.", "author": "sender@example.test",
		"occurred_at": time.Date(2026, 10, 16, 9, 0, 0, 0, time.UTC).Format(time.RFC3339),
	}, 202).(map[string]any))
	id := created["id"].(string)

	// Until the event has failed, re-analysis is refused.
	call(t, s, "POST", "/api/v1/events/"+id+"/analyze", nil, 409)

	if _, err := s.Pool.Exec(context.Background(),
		`UPDATE communication_events SET analysis_state='FAILED',analysis_attempts=8,
		 analysis_error='Модель вернула HTTP 400',next_analysis_at=NULL WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	queued := M(call(t, s, "POST", "/api/v1/events/"+id+"/analyze", nil, 200).(map[string]any))
	if queued["analysis_state"] != "PENDING" || queued["analysis_error"] != nil {
		t.Fatalf("event not requeued: %v", queued)
	}
	// A second click must not reset an in-flight analysis.
	call(t, s, "POST", "/api/v1/events/"+id+"/analyze", nil, 409)
	var state string
	var attempts int
	if err := s.Pool.QueryRow(context.Background(),
		"SELECT analysis_state,analysis_attempts FROM communication_events WHERE id=$1", id).Scan(&state, &attempts); err != nil {
		t.Fatal(err)
	}
	if state != "PENDING" || attempts != 0 {
		t.Fatalf("expected PENDING with reset attempts, got %s/%d", state, attempts)
	}
}
