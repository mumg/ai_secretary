package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestLLMMetricsSurviveAnalysisRollback(t *testing.T) {
	s := testServer(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":{"content":"Test answer"}}`))
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL, "model": "test-model"}}}, 200)
	_, err := s.job(context.Background(), func(q *request) bool {
		answer, e := q.llm("Test prompt", "Private input", "", nil)
		if e != nil || str(answer, "answer") != "Test answer" {
			t.Fatalf("LLM result: %v %v", answer, e)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.job(context.Background(), func(q *request) bool {
		_, e := q.llm("Test prompt", "Private input", "", nil)
		if e != nil {
			t.Fatal(e)
		}
		panic(errors.New("rollback"))
	})
	if err == nil {
		t.Fatal("expected transaction rollback")
	}
	row := s.Pool.QueryRow(context.Background(), `SELECT attempts,input_bytes,output_bytes,http_requests FROM llm_metrics WHERE provider='ollama' AND model='test-model' AND request_type='' AND outcome='success'`)
	var count, input, output, httpCalls int
	if err := row.Scan(&count, &input, &output, &httpCalls); err != nil {
		t.Fatal(err)
	}
	if count != 2 || input <= 0 || output <= 0 || httpCalls != 2 {
		t.Fatalf("metrics after rollback: %d %d %d %d", count, input, output, httpCalls)
	}
}

func TestLLMRecentShowsPendingAndCompletedRequest(t *testing.T) {
	s := testServer(t)
	started := make(chan struct{})
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"models":[{"name":"test-model"}]}`))
			return
		}
		close(started)
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":{"content":"Test answer"}}`))
	}))
	// The regular defer releases this handler before test cleanups close it.
	t.Cleanup(upstream.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL, "model": "test-model"}}}, 200)
	finished := make(chan error, 1)
	go func() {
		var callErr error
		_, err := s.job(context.Background(), func(q *request) bool {
			_, callErr = q.llm("Test prompt", M{"subject": "Project Orion", "body": "private body"}, "", nil, "message_analysis")
			return false
		})
		if callErr != nil {
			finished <- callErr
		} else {
			finished <- err
		}
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("LLM request did not start")
	}
	status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	for _, component := range status["components"].([]any) {
		if row := component.(map[string]any); row["id"] == "processing" &&
			(row["metrics"].(map[string]any)["llm_active"] != float64(1) ||
				row["metrics"].(map[string]any)["llm_running"] != float64(1)) {
			t.Fatal("running LLM call is absent from processing status", row)
		}
	}
	rows := status["llm_recent"].([]any)
	if len(rows) == 0 || rows[0].(map[string]any)["outcome"] != "pending" || rows[0].(map[string]any)["phase"] != "running" || rows[0].(map[string]any)["subject"] != "Project Orion" || rows[0].(map[string]any)["input_bytes"].(float64) <= 0 {
		t.Fatalf("pending request missing: %v", rows)
	}
	close(release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	status = call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	rows = status["llm_recent"].([]any)
	row := rows[0].(map[string]any)
	if row["outcome"] != "success" || row["request_type"] != "message_analysis" || row["input_bytes"].(float64) <= 0 || row["output_bytes"].(float64) <= 0 || row["duration_ms"].(float64) <= 0 {
		t.Fatalf("completed request metadata: %v", row)
	}
}

func TestLLMStatusShowsRequestsWaitingForSlot(t *testing.T) {
	s := testServer(t)
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"models":[{"name":"test-model"}]}`))
			return
		}
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":{"content":"Test answer"}}`))
	}))
	defer upstream.Close()
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{
		"provider": "ollama", "base_url": upstream.URL, "model": "test-model", "max_parallel_requests": 1,
	}}}, 200)
	run := func(subject string) <-chan error {
		done := make(chan error, 1)
		go func() {
			var callErr error
			_, err := s.job(context.Background(), func(q *request) bool {
				_, callErr = q.llm("Test prompt", M{"subject": subject}, "", nil)
				return false
			})
			if callErr != nil {
				done <- callErr
			} else {
				done <- err
			}
		}()
		return done
	}
	first := run("Project Orion")
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("first LLM call did not start")
	}
	second := run("Project Vega")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
		for _, component := range status["components"].([]any) {
			row := component.(map[string]any)
			if row["id"] != "processing" {
				continue
			}
			metrics := row["metrics"].(map[string]any)
			if metrics["llm_waiting"] == float64(1) && metrics["llm_running"] == float64(1) {
				for _, raw := range status["llm_recent"].([]any) {
					entry := raw.(map[string]any)
					if entry["subject"] == "Project Vega" && entry["phase"] == "waiting" {
						if entry["duration_ms"] != float64(0) {
							t.Fatal("slot wait counted as model execution", entry)
						}
						time.Sleep(200 * time.Millisecond)
						close(release)
						if err := <-first; err != nil {
							t.Fatal(err)
						}
						if err := <-second; err != nil {
							t.Fatal(err)
						}
						completed := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
						for _, raw := range completed["llm_recent"].([]any) {
							row := raw.(map[string]any)
							if row["subject"] == "Project Vega" {
								if row["wait_ms"].(float64) < 150 || row["duration_ms"].(float64) >= row["wait_ms"].(float64) {
									t.Fatal("slot wait and execution were not separated", row)
								}
								return
							}
						}
						t.Fatal("completed request missing from LLM history")
					}
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("waiting LLM call was absent from status")
}

func TestTimedOutLLMRequestCanQueueEventImmediately(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "sample", "label": "Sample", "source_type": "imap", "enabled": false}, 201)
	event := call(t, s, "POST", "/api/v1/events", M{"source_id": "sample", "source_type": "imap", "external_id": "sample-message", "event_type": "email", "subject": "Sample catalog", "body": "Review the sample catalog.", "author": "colleague@example.test", "occurred_at": "2026-10-10T09:00:00Z"}, 202).(map[string]any)
	_, err := s.Pool.Exec(context.Background(), "UPDATE communication_events SET next_analysis_at=now()+interval '1 hour' WHERE id=$1", event["id"])
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	err = s.Pool.QueryRow(context.Background(), `INSERT INTO llm_recent_requests(request_type,subject,outcome,retry_kind,retry_id)
		VALUES('message_analysis','Sample catalog','timeout','event',$1) RETURNING id`, event["id"]).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	recent := status["llm_recent"].([]any)[0].(map[string]any)
	if recent["retryable"] != true {
		t.Fatalf("timeout is not retryable: %v", recent)
	}
	result := call(t, s, "POST", "/api/v1/system/llm-requests/"+fmt.Sprint(id)+"/retry", nil, 200).(map[string]any)
	if result["queued"] != true {
		t.Fatal(result)
	}
	var next *time.Time
	if err := s.Pool.QueryRow(context.Background(), "SELECT next_analysis_at FROM communication_events WHERE id=$1", event["id"]).Scan(&next); err != nil || next != nil {
		t.Fatalf("timeout retry is still delayed: %v %v", next, err)
	}
	_, err = s.Pool.Exec(context.Background(), "UPDATE llm_recent_requests SET outcome='success' WHERE id=$1", id)
	if err != nil {
		t.Fatal(err)
	}
	call(t, s, "POST", "/api/v1/system/llm-requests/"+fmt.Sprint(id)+"/retry", nil, 409)
	_, err = s.Pool.Exec(context.Background(), `UPDATE communication_events SET analysis_state='COMPLETED',
		analysis_result='{"task_extraction":{"status":"PENDING","attempts":2,"next_at":"2026-10-11T12:00:00Z"}}'::jsonb WHERE id=$1`, event["id"])
	if err != nil {
		t.Fatal(err)
	}
	var focusedID int64
	err = s.Pool.QueryRow(context.Background(), `INSERT INTO llm_recent_requests(request_type,subject,outcome,retry_kind,retry_id)
		VALUES('task_extraction','Sample catalog','timeout','task_extraction',$1) RETURNING id`, event["id"]).Scan(&focusedID)
	if err != nil {
		t.Fatal(err)
	}
	result = call(t, s, "POST", "/api/v1/system/llm-requests/"+fmt.Sprint(focusedID)+"/retry", nil, 200).(map[string]any)
	if result["queued"] != true {
		t.Fatal(result)
	}
	var retryAfter *time.Time
	if err := s.Pool.QueryRow(context.Background(), `SELECT (analysis_result::jsonb->'task_extraction'->>'next_at')::timestamptz
		FROM communication_events WHERE id=$1`, event["id"]).Scan(&retryAfter); err != nil || retryAfter != nil {
		t.Fatalf("focused extraction retry is still delayed: %v %v", retryAfter, err)
	}
}
