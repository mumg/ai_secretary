package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestChatStopInterruptsInferenceAcrossProcessors(t *testing.T) {
	s := testServer(t)
	entered, cancelled := make(chan struct{}), make(chan struct{})
	var first sync.Once
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		first.Do(func() { close(entered) })
		select {
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
		select {
		case <-cancelled:
		default:
			close(cancelled)
		}
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic"}}}, 200)
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Объясни синтетический пример"}, 202).(map[string]any))
	other := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Другой независимый запрос"}, 202).(map[string]any))
	// Distinct Server instance: an API-local cancel function alone cannot pass.
	worker := New(s.Pool, s.Config, s.Version)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan bool, 1)
	go func() { done <- worker.processChat(ctx) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("inference not started")
	}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		call(t, s, "POST", "/api/v1/chat/requests/"+str(turn, "id")+"/control", M{"action": "cancel"}, 200)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("stop waited for model response")
	}
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("upstream HTTP request was not aborted")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not stop")
	}
	call(t, s, "POST", "/api/v1/chat/requests/"+str(turn, "id")+"/control", M{"action": "cancel"}, 200)
	ragJob(t, s, func(q *request) {
		row := q.get("chat_requests", turn["id"])
		if row["status"] != "FAILED" || row["control_state"] != "CANCELLED" || row["next_attempt_at"] != nil {
			t.Fatal("cancelled request scheduled again", row["status"], row["control_state"])
		}
		if len(q.wfRows(`SELECT id FROM wf_runs WHERE object_type='chat' AND object_id=$1 AND state<>'CANCELLED'`, turn["id"])) != 0 {
			t.Fatal("workflow survived stop")
		}
		if q.get("chat_requests", other["id"])["control_state"] != "RUNNING" {
			t.Fatal("unrelated request cancelled")
		}
	})
}

func TestChatStopCancelsQueuedRequestAndRejectsLateCompletion(t *testing.T) {
	s := testServer(t)
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Синтетический ожидающий запрос"}, 202).(map[string]any))
	id := str(turn, "id")
	call(t, s, "POST", "/api/v1/chat/requests/"+id+"/control", M{"action": "cancel"}, 200)
	ragJob(t, s, func(q *request) {
		var caught apiError
		func() {
			defer func() { caught, _ = recover().(apiError) }()
			q.updateChatRequest(id, M{"status": "COMPLETED", "answer": "Поздний ответ"})
		}()
		if caught.Status != 409 {
			t.Fatal("late completion overwrote stop", caught)
		}
	})
}
