package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFailedMailRemainsLocalToThread(t *testing.T) {
	s := testServer(t)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, M{"models": []M{{"name": "test-model"}}})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": model.URL, "model": "test-model"}}}, 200)
	source := call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201).(map[string]any)
	reason := "Анализ не будет выполнен: ответ модели обрезан по лимиту токенов."
	if _, err := s.job(context.Background(), func(q *request) bool {
		q.persistMail(source, "INCOMING", threadTestMail(t, "failed", ""))
		q.exec("UPDATE communication_events SET analysis_state='FAILED',analysis_error=$1", reason)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	threads := call(t, s, "GET", "/api/v1/threads", nil, 200).(map[string]any)["items"].([]any)
	thread := call(t, s, "GET", "/api/v1/threads/"+str(threads[0].(map[string]any), "id"), nil, 200).(map[string]any)
	event := thread["events"].([]any)[0].(map[string]any)
	if event["analysis_error"] != reason {
		t.Fatal("thread lost the failed message's reason", event)
	}
	full := call(t, s, "GET", "/api/v1/events/"+str(event, "id"), nil, 200).(map[string]any)
	if full["analysis_error"] != reason || full["analysis_state"] != "FAILED" {
		t.Fatal("message failure was hidden or reset", full)
	}
	status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	if status["overall_status"] != "OK" {
		t.Fatal("message failure degraded system health", status)
	}
	for _, tc := range []struct{ state, age, want string }{
		{"FAILED", "0 minutes", "OK"},
		{"PENDING", "0 minutes", "BUSY"},
		{"PROCESSING", "16 minutes", "BUSY"},
	} {
		if _, err := s.job(context.Background(), func(q *request) bool {
			q.exec("UPDATE communication_events SET analysis_state=$1,updated_at=now()-$2::interval", tc.state, tc.age)
			got := q.processingStatus()
			if got["status"] != tc.want {
				t.Errorf("%s: got %v, want %s", tc.state, got, tc.want)
			}
			if tc.state == "FAILED" && (got["message"] != nil || num(obj(got, "metrics"), "events_failed") != 1) {
				t.Error("failure should remain a diagnostic count without a system warning", got)
			}
			return true
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestQueuedWorkflowIsNotStuckProcessing(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_queue", "label": "Synthetic queue", "source_type": "imap", "enabled": false}, 201)
	event := call(t, s, "POST", "/api/v1/events", M{"source_id": "synthetic_queue", "source_type": "imap", "external_id": "queued-event", "event_type": "email", "subject": "Synthetic queued analysis", "body": "Synthetic content", "occurred_at": workflowDate()}, 202).(map[string]any)
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		id := q.workflowStartEvent(q.get("communication_events", event["id"]))
		for _, tc := range []struct {
			run, step string
			stuck     float64
		}{
			{"PENDING", "PENDING", 0},
			{"RUNNING", "PENDING", 1},
			{"PENDING", "RUNNING", 1},
		} {
			q.wfExec("UPDATE wf_runs SET state=$2 WHERE id=$1", id, tc.run)
			q.wfExec("UPDATE wf_steps SET state=$2 WHERE run_id=$1", id, tc.step)
			q.exec("UPDATE communication_events SET analysis_state='PROCESSING',updated_at=now()-interval '16 minutes' WHERE id=$1", event["id"])
			got := q.processingStatus()
			if got["status"] != "BUSY" {
				t.Errorf("run=%s step=%s: got %v, want BUSY", tc.run, tc.step, got)
			}
			if num(obj(got, "metrics"), "stuck") != tc.stuck {
				t.Errorf("run=%s step=%s: wrong stalled execution count: %v", tc.run, tc.step, got)
			}
		}
		q.exec("UPDATE communication_events SET wf_run_id=NULL WHERE id=$1", event["id"])
		if got := q.processingStatus(); got["status"] != "BUSY" || num(obj(got, "metrics"), "stuck") != 1 {
			t.Error("orphaned processing event should remain diagnostic without a system error", got)
		}
	})
}

func TestStalledProcessingRemainsDiagnostic(t *testing.T) {
	s := testServer(t)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, M{"models": []M{{"name": "test-model"}}})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": model.URL, "model": "test-model"}}}, 200)
	source := call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_diagnostic", "label": "Synthetic diagnostic", "source_type": "imap", "enabled": false}, 201).(map[string]any)
	policyJob(t, s, func(q *request) {
		q.persistMail(source, "INCOMING", threadTestMail(t, "slow-analysis", ""))
		q.exec("UPDATE communication_events SET analysis_state='PROCESSING',updated_at=now()-interval '16 minutes'")
		got := q.processingStatus()
		if got["status"] != "BUSY" || got["message"] != "Очереди обрабатываются" {
			t.Error("old processing entry became a user-facing error", got)
		}
		if num(obj(got, "metrics"), "stuck") != 1 || num(obj(got, "metrics"), "events_processing") != 1 {
			t.Error("slow processing diagnostics were lost", got)
		}
	})
	status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	if status["overall_status"] != "BUSY" {
		t.Fatal("slow processing degraded overall system health", status)
	}
	call(t, s, "PUT", "/api/v1/system/components/synthetic-failure", M{"label": "Synthetic failure", "component_type": "external", "status": "ERROR", "message": "Synthetic component unavailable"}, 200)
	status = call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	if status["overall_status"] != "ERROR" {
		t.Fatal("actual component failure was hidden", status)
	}
}
