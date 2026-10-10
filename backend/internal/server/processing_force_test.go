package server

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestForceLLMProcessingReleasesRetriesAndSkipsActiveRows(t *testing.T) {
	s := testServer(t)
	s.Config.DatabaseURL = s.Pool.Config().ConnConfig.ConnString()
	ctx := context.Background()
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "sample", "label": "Sample", "source_type": "imap", "enabled": false}, 201)
	ids := map[string]any{}
	policyJob(t, s, func(q *request) {
		for _, state := range []string{"PENDING", "PROCESSING", "COMPLETED", "FAILED", "IGNORED", "SKIPPED", "locked"} {
			actual := state
			if state == "locked" {
				actual = "PENDING"
			}
			row := q.insert("communication_events", M{"source_id": "sample", "source_type": "imap", "external_id": state, "event_type": "email", "body": "Sample body", "direction": "INCOMING", "participants": []M{}, "raw_headers": M{}, "occurred_at": time.Now(), "content_hash": state, "analysis_state": actual, "next_analysis_at": time.Now().Add(time.Hour)})
			ids[state] = row["id"]
		}
		q.update("communication_events", ids["COMPLETED"], M{"analysis_result": M{"summary": "Saved result", "task_extraction": M{"status": "PENDING", "next_at": time.Now().Add(time.Hour), "attempts": 2}}})
		q.insert("chat_requests", M{"query": "Sample question", "next_attempt_at": time.Now().Add(time.Hour)})
		q.insert("chat_requests", M{"query": "Active question", "status": "PROCESSING", "next_attempt_at": time.Now().Add(time.Hour)})
		for _, status := range []string{"FAILED", "PROCESSING", "READY"} {
			q.insert("conversation_threads", M{"source_id": "sample", "source_type": "imap", "thread_external_id": status, "first_event_at": time.Now(), "last_event_at": time.Now(), "topic_summary_status": status, "topic_summary_attempts": 3, "topic_summary_retry_at": time.Now().Add(time.Hour)})
		}
	})
	locked, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer locked.Rollback(ctx)
	if _, err = locked.Exec(ctx, "SELECT id FROM communication_events WHERE id=$1 FOR UPDATE", ids["locked"]); err != nil {
		t.Fatal(err)
	}
	listener, err := pgx.Connect(ctx, s.Config.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close(ctx)
	if _, err = listener.Exec(ctx, "LISTEN improver_processing_wake"); err != nil {
		t.Fatal(err)
	}
	result := call(t, s, "POST", "/api/v1/system/processing/force", nil, 200).(map[string]any)
	if num(result, "released") != 4 {
		t.Fatal(result)
	}
	wait, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if _, err = listener.WaitForNotification(wait); err != nil {
		t.Fatal("committed request did not wake worker", err)
	}
	policyJob(t, s, func(q *request) {
		for _, state := range []string{"PROCESSING", "FAILED", "IGNORED", "SKIPPED", "locked"} {
			row := q.get("communication_events", ids[state])
			if row["next_analysis_at"] == nil {
				t.Fatalf("changed %s", state)
			}
		}
		if q.get("communication_events", ids["PENDING"])["next_analysis_at"] != nil {
			t.Fatal("event still delayed")
		}
		result := obj(q.get("communication_events", ids["COMPLETED"]), "analysis_result")
		if str(result, "summary") != "Saved result" || obj(result, "task_extraction")["next_at"] != nil {
			t.Fatal(result)
		}
		if num(q.one("SELECT count(*) AS n FROM conversation_threads WHERE topic_summary_status='PENDING' AND topic_summary_attempts=0 AND topic_summary_retry_at IS NULL"), "n") != 1 {
			t.Fatal("topic retry not released")
		}
		if num(q.one("SELECT count(*) AS n FROM chat_requests WHERE status='PENDING' AND next_attempt_at IS NULL"), "n") != 1 {
			t.Fatal("chat retry not released")
		}
	})
	result = call(t, s, "POST", "/api/v1/system/processing/force", nil, 200).(map[string]any)
	if num(result, "released") != 0 {
		t.Fatal("repeated click changed the queue again", result)
	}
}

func TestProcessingWakeBroadcastAcrossDatabase(t *testing.T) {
	s := testServer(t)
	s.Config.DatabaseURL = s.Pool.Config().ConnConfig.ConnString()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	initial := s.processingWake.snapshot()
	go func() { defer close(done); s.listenProcessingWake(ctx) }()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("listener did not stop")
		}
	}()
	select {
	case <-initial:
	case <-time.After(3 * time.Second):
		t.Fatal("listener did not initialize")
	}
	first, second := s.processingWake.snapshot(), s.processingWake.snapshot()
	if _, err := s.Pool.Exec(ctx, "SELECT pg_notify('improver_processing_wake','')"); err != nil {
		t.Fatal(err)
	}
	for _, wake := range []<-chan struct{}{first, second} {
		select {
		case <-wake:
		case <-time.After(3 * time.Second):
			t.Fatal("worker was not woken")
		}
	}
	select {
	case <-s.processingWake.snapshot():
		t.Fatal("new worker signal already closed")
	default:
	}
}
