package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/mumg/ai_secretary/backend/internal/store"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func TestAsyncFiltersPersistWithoutArchiveLocks(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/external-task-sources/manual", M{"label": "Synthetic mail"}, 200)
	event := call(t, s, "POST", "/api/v1/events", M{"source_id": "manual", "source_type": "external_tasks", "external_id": "filter-lock", "author": "notice@example.test", "subject": "Synthetic notice", "body": "служебный текст", "occurred_at": "2026-10-01T10:00:00Z"}, 202).(map[string]any)
	ctx := context.Background()
	blocker, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback(ctx)
	if _, err = blocker.Exec(ctx, "SELECT id FROM communication_events WHERE id=$1 FOR UPDATE", event["id"]); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"settings":{"analysis_filters":{"stop_words":["служебный"],"excluded_addresses":["notice@example.test"]}}}`)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("PUT", "/api/v1/admin/settings", bytes.NewReader(body)))
		done <- w
	}()
	select {
	case response := <-done:
		if response.Code != 200 {
			t.Fatalf("save failed: %d %s", response.Code, response.Body.String())
		}
		var saved M
		if err = json.Unmarshal(response.Body.Bytes(), &saved); err != nil {
			t.Fatal(err)
		}
		if str(obj(saved, "filter_reconciliation"), "state") != "queued" {
			t.Fatal(saved)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("saving exclusions waited for a locked archive event")
	}
	persisted := call(t, s, "GET", "/api/v1/admin/settings", nil, 200).(map[string]any)
	filters := obj(obj(persisted, "settings"), "analysis_filters")
	if !reflect.DeepEqual(filters["excluded_addresses"], []any{"notice@example.test"}) || !reflect.DeepEqual(filters["stop_words"], []any{"служебный"}) {
		t.Fatal(filters)
	}
	// A newly created worker resumes the durable job after an API/worker restart.
	worker := New(s.Pool, s.Config, s.Version)
	if worker.processFilterReconciliation(ctx) {
		t.Fatal("a locked event must remain queued")
	}
	var count int
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM analysis_filter_jobs").Scan(&count); err != nil || count != 1 {
		t.Fatalf("job lost: %d %v", count, err)
	}
	if err = blocker.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if !worker.processFilterReconciliation(ctx) {
		t.Fatal("background job did not resume")
	}
	var state string
	if err = s.Pool.QueryRow(ctx, "SELECT analysis_state FROM communication_events WHERE id=$1", event["id"]).Scan(&state); err != nil || state != "SKIPPED" {
		t.Fatalf("filter not applied: %s %v", state, err)
	}
}

func TestFilterReconciliationResumesBatchesAndNewestSettings(t *testing.T) {
	s := testServer(t)
	ctx := context.Background()
	call(t, s, "PUT", "/api/v1/external-task-sources/manual", M{"label": "Synthetic archive"}, 200)
	seed := call(t, s, "POST", "/api/v1/events", M{"source_id": "manual", "source_type": "external_tasks", "external_id": "seed", "author": "notice@example.test", "subject": "Synthetic archive notice", "body": "neutral content", "occurred_at": "2026-10-01T10:00:00Z"}, 202).(map[string]any)
	_, err := s.job(ctx, func(q *request) bool {
		original := q.get("communication_events", seed["id"])
		for i := 1; i <= 204; i++ {
			copy := M{}
			for key := range store.Models["communication_events"] {
				if value, ok := original[key]; ok {
					copy[key] = value
				}
			}
			copy["id"] = store.UUID()
			copy["external_id"] = fmt.Sprintf("bulk-%d", i)
			copy["thread_external_id"] = copy["external_id"]
			q.insert("communication_events", copy)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"analysis_filters": M{"excluded_addresses": []string{"notice@example.test"}}}}, 200)
	if !s.processFilterReconciliation(ctx) {
		t.Fatal("first batch did not run")
	}
	var remaining int
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM communication_events WHERE analysis_state<>'SKIPPED'").Scan(&remaining); err != nil || remaining != 105 {
		t.Fatalf("expected a bounded batch: %d %v", remaining, err)
	}
	// Replacing the exclusions supersedes the old cursor and rechecks earlier rows too.
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"analysis_filters": M{"excluded_addresses": []string{}}}}, 200)
	restarted := New(s.Pool, s.Config, s.Version)
	for i := 0; i < 5; i++ {
		if !restarted.processFilterReconciliation(ctx) {
			break
		}
	}
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM analysis_filter_jobs").Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("jobs remain: %d %v", remaining, err)
	}
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM communication_events WHERE analysis_state='PENDING'").Scan(&remaining); err != nil || remaining != 205 {
		t.Fatalf("newest filters not applied to all rows: %d %v", remaining, err)
	}
}

func TestExcludedMailIsSkippedDuringImport(t *testing.T) {
	s := testServer(t)
	source := call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Fictional mail", "source_type": "imap", "enabled": false}, 201).(map[string]any)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"analysis_filters": M{
		"excluded_addresses": []string{"blocked@example.test"},
	}}}, 200)
	mail := func(id, from, to string) parsedMail {
		return parsedMail{Event: M{"external_id": id, "thread_external_id": id,
			"event_type": "email", "author": from,
			"participants": []M{{"address": from, "role": "from"}, {"address": to, "role": "to"}},
			"subject":      "Neutral update", "body": "A routine update.", "occurred_at": time.Now().UTC(), "raw_headers": M{}}}
	}
	_, err := s.job(context.Background(), func(q *request) bool {
		return q.persistMail(source, "INCOMING", mail("excluded", "Blocked <blocked@example.test>", "reader@example.test"))
	})
	if err != nil {
		t.Fatal(err)
	}
	var state, kind string
	if err = s.Pool.QueryRow(context.Background(), `SELECT analysis_state,analysis_result->'filter'->>'kind'
		FROM communication_events WHERE external_id='excluded'`).Scan(&state, &kind); err != nil || state != "SKIPPED" || kind != "address" {
		t.Fatalf("excluded mail entered analysis queue: state=%s kind=%s err=%v", state, kind, err)
	}
	if items := call(t, s, "GET", "/api/v1/threads", nil, 200).(map[string]any)["items"].([]any); len(items) != 0 {
		t.Fatal("excluded mail created a conversation")
	}
	_, err = s.job(context.Background(), func(q *request) bool {
		return q.persistMail(source, "INCOMING", mail("excluded-recipient", "Colleague <colleague@example.test>", "blocked@example.test"))
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Pool.QueryRow(context.Background(), "SELECT analysis_state FROM communication_events WHERE external_id='excluded-recipient'").Scan(&state); err != nil || state != "SKIPPED" {
		t.Fatalf("excluded participant entered analysis queue: state=%s err=%v", state, err)
	}
	_, err = s.job(context.Background(), func(q *request) bool {
		return q.persistMail(source, "INCOMING", mail("ordinary", "Colleague <colleague@example.test>", "reader@example.test"))
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Pool.QueryRow(context.Background(), "SELECT analysis_state FROM communication_events WHERE external_id='ordinary'").Scan(&state); err != nil || state != "PENDING" {
		t.Fatalf("ordinary mail was filtered: state=%s err=%v", state, err)
	}
}
