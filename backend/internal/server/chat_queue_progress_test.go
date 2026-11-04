package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestChatIntentReportsProviderQueueAndResumes(t *testing.T) {
	s := testServer(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	var requests atomic.Int32
	intentStarted := make(chan struct{}, 1)
	intentRelease := make(chan struct{})
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		messages := workflowRecords(body["messages"])
		var input M
		check(json.Unmarshal([]byte(str(messages[len(messages)-1], "content")), &input))
		content := "Synthetic complete answer"
		if boolean(input, "classification_only") {
			intentStarted <- struct{}{}
			select {
			case <-intentRelease:
			case <-r.Context().Done():
				return
			}
			content = `{"category":"search"}`
		} else if body["format"] != nil {
			content = `{"reference_ids":[],"search_queries":[]}`
		}
		writeJSON(w, 200, M{"message": M{"content": content}, "done": true, "done_reason": "stop"})
	}))
	defer func() { cancel(); provider.Close() }()
	connection := routingConnection(t, s, "Synthetic chat provider", "ollama", provider.URL, "synthetic-chat", "", M{})
	call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(connection, "id")+"/default", nil, 200)
	held := must(s.Pool.Begin(ctx))
	defer held.Rollback(context.Background())
	check(acquireLLMConnectionSlot(ctx, held, 1, str(connection, "id")))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Synthetic neutral question"}, 202).(map[string]any))
	done := make(chan bool, 1)
	go func() { done <- s.processChat(ctx) }()
	for {
		var stage string
		check(s.Pool.QueryRow(ctx, "SELECT stage FROM chat_request_live WHERE request_id=$1", turn["id"]).Scan(&stage))
		if stage == "waiting_llm" {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("chat never reported its provider queue", ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
	if requests.Load() != 0 {
		t.Fatal("chat bypassed the occupied provider slot")
	}
	var priority int
	check(s.Pool.QueryRow(ctx, "SELECT priority FROM llm_recent_requests WHERE request_type='chat_intent' AND outcome='pending' AND phase='waiting'").Scan(&priority))
	if priority != 100 {
		t.Fatal("waiting chat lost its priority", priority)
	}
	check(held.Rollback(context.Background()))
	select {
	case <-intentStarted:
	case <-ctx.Done():
		t.Fatal("classification did not reach the provider", ctx.Err())
	}
	var resumedStage string
	check(s.Pool.QueryRow(ctx, "SELECT stage FROM chat_request_live WHERE request_id=$1", turn["id"]).Scan(&resumedStage))
	if resumedStage != "intent" {
		t.Fatal("queue admission did not restore intent classification", resumedStage)
	}
	close(intentRelease)
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("chat did not resume after provider release", ctx.Err())
	}
	var status, answer string
	check(s.Pool.QueryRow(ctx, "SELECT status,answer FROM chat_requests WHERE id=$1", turn["id"]).Scan(&status, &answer))
	if status != "COMPLETED" || answer != "Synthetic complete answer" {
		t.Fatal("chat failed after queue release", status, answer)
	}
}

func TestFixedLLMQueueObserverStopsOnCancellation(t *testing.T) {
	s := testServer(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	held := must(s.Pool.Begin(ctx))
	defer held.Rollback(context.Background())
	check(acquireLLMConnectionSlot(ctx, held, 1, "default"))
	notifications := make(chan bool, 4)
	requestContext, stop := context.WithCancel(context.WithValue(ctx, llmQueueObserverKey{}, func(waiting bool) { notifications <- waiting }))
	defer stop()
	done := make(chan error, 1)
	go func() {
		q := &request{Context: requestContext, server: s}
		_, err := q.reserveFixedLLM(AnalysisRequest{Purpose: "chat_intent"}, M{"max_parallel_requests": 1})
		done <- err
	}()
	select {
	case waiting := <-notifications:
		if !waiting {
			t.Fatal("queue observer did not start")
		}
	case <-ctx.Done():
		t.Fatal("no queue notification")
	}
	stop()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatal("cancellation was lost", err)
		}
	case <-ctx.Done():
		t.Fatal("cancelled queue did not return")
	}
	if waiting := <-notifications; waiting {
		t.Fatal("queue observer did not stop")
	}
}
