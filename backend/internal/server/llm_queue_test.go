package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type queuedAnalysisResult struct {
	response AnalysisResponse
	err      error
}

func startQueuedAnalysis(s *Server, ctx context.Context, purpose AnalysisPurpose) <-chan queuedAnalysisResult {
	return startScopedQueuedAnalysis(s, ctx, purpose, nil)
}
func startScopedQueuedAnalysis(s *Server, ctx context.Context, purpose AnalysisPurpose, scope *AnalysisScope) <-chan queuedAnalysisResult {
	done := make(chan queuedAnalysisResult, 1)
	go func() {
		var response AnalysisResponse
		var failure error
		_, err := s.job(ctx, func(q *request) bool {
			response, failure = q.analyze(AnalysisRequest{Scope: scope, Purpose: purpose, Prompt: "Synthetic queue task", Input: M{"body": "Synthetic document"}})
			return false
		})
		if err != nil && failure == nil {
			failure = err
		}
		done <- queuedAnalysisResult{response, failure}
	}()
	return done
}
func waitUnboundLLM(t *testing.T, s *Server, ctx context.Context) int64 {
	t.Helper()
	for {
		var id int64
		var model, provider, connection string
		var running bool
		err := s.Pool.QueryRow(ctx, `SELECT id,model,provider,connection_id,running_at IS NOT NULL FROM llm_recent_requests WHERE outcome='pending' AND phase='waiting' ORDER BY id DESC LIMIT 1`).Scan(&id, &model, &provider, &connection, &running)
		if err == nil {
			if model != "" || provider != "" || connection != "" || running {
				t.Fatalf("waiting work already has a model: model=%q provider=%q connection=%q running=%t", model, provider, connection, running)
			}
			return id
		}
		select {
		case <-ctx.Done():
			t.Fatal("no unbound queued request", ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
}
func queuedResult(t *testing.T, ctx context.Context, done <-chan queuedAnalysisResult, want string) {
	t.Helper()
	select {
	case result := <-done:
		if result.err != nil || result.response.Model.Name != want {
			t.Fatalf("wrong execution model: want=%s result=%+v err=%v", want, result.response.Model, result.err)
		}
	case <-ctx.Done():
		t.Fatal("queued request did not complete", ctx.Err())
	}
}

func TestQueuedLLMUsesCurrentDefaultWithoutInterruptingRunningRequest(t *testing.T) {
	s := testServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	var oldCalls, currentCalls, cancelled atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		check(json.NewDecoder(r.Body).Decode(&payload))
		messages := payload["messages"].([]any)
		prompt := str(M(messages[0].(map[string]any)), "content")
		switch str(payload, "model") {
		case "synthetic-old":
			oldCount := oldCalls.Add(1)
			if r.Header.Get("Authorization") != "Bearer synthetic-old-key" {
				t.Error("old call lost its credentials")
			}
			if oldCount == 1 {
				close(started)
				select {
				case <-release:
				case <-r.Context().Done():
					cancelled.Add(1)
					return
				}
			}
		case "synthetic-current":
			currentCalls.Add(1)
			if r.Header.Get("Authorization") != "Bearer synthetic-current-key" || num(obj(payload, "options"), "temperature") != 0.7 {
				t.Error("new settings were not resolved at execution")
			}
			if !strings.Contains(prompt, "SYNTHETIC_CURRENT_POLICY") || strings.Contains(prompt, "SYNTHETIC_OLD_POLICY") {
				t.Error("prompt was assembled using the old model settings")
			}
		default:
			t.Error("unexpected model")
		}
		writeJSON(w, 200, M{"message": M{"content": "Synthetic complete answer"}, "done": true})
	}))
	defer upstream.Close()
	old := routingConnection(t, s, "Synthetic old", "ollama", upstream.URL, "synthetic-old", "synthetic-old-key", M{"prompt_correction": "SYNTHETIC_OLD_POLICY"})
	current := routingConnection(t, s, "Synthetic current", "ollama", upstream.URL, "synthetic-current", "synthetic-current-key", M{"temperature": 0.7, "prompt_correction": "SYNTHETIC_CURRENT_POLICY"})
	call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(old, "id")+"/default", nil, 200)
	worker := New(s.Pool, s.Config, s.Version)
	running := startQueuedAnalysis(worker, ctx, "archive_answer")
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("first request did not start")
	}
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	scope := &AnalysisScope{ID: analysisScopeID("synthetic-queued", M{"fixture": 1}), Key: "queued"}
	queued := startScopedQueuedAnalysis(worker, ctx, "archive_answer", scope)
	id := waitUnboundLLM(t, s, ctx)
	call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(current, "id")+"/default", nil, 200)
	// A new provider has its own slot; the old request remains running.
	queuedResult(t, ctx, queued, "synthetic-current")
	close(release)
	queuedResult(t, ctx, running, "synthetic-old")
	if oldCalls.Load() != 1 || currentCalls.Load() != 1 || cancelled.Load() != 0 {
		t.Fatal("running work was interrupted or pending work replayed", oldCalls.Load(), currentCalls.Load(), cancelled.Load())
	}
	var model, connection, outcome string
	var wait float64
	var count int
	check(s.Pool.QueryRow(ctx, "SELECT model,connection_id,outcome,wait_ms FROM llm_recent_requests WHERE id=$1", id).Scan(&model, &connection, &outcome, &wait))
	check(s.Pool.QueryRow(ctx, "SELECT count(*) FROM llm_recent_requests").Scan(&count))
	if model != "synthetic-current" || connection != str(current, "id") || outcome != "success" || wait <= 0 || count != 2 {
		t.Fatal("history did not retain actual execution and one waiting ticket", model, connection, outcome, wait, count)
	}
	// A checkpoint must be keyed by the route used at execution, not the old
	// route which existed when this request first joined the queue.
	queuedResult(t, ctx, startScopedQueuedAnalysis(worker, ctx, "archive_answer", scope), "synthetic-current")
	if currentCalls.Load() != 1 {
		t.Fatal("checkpoint missed the actual current model")
	}
	call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(old, "id")+"/default", nil, 200)
	queuedResult(t, ctx, startScopedQueuedAnalysis(worker, ctx, "archive_answer", scope), "synthetic-old")
	if oldCalls.Load() != 2 {
		t.Fatal("checkpoint returned another model's result under the old route")
	}

}

func TestPausedLLMResolvesModelAfterResume(t *testing.T) {
	s := testServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var requests atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		if str(body, "model") != "synthetic-current" {
			t.Error("paused request pinned old model")
		}
		writeJSON(w, 200, M{"message": M{"content": "Complete"}})
	}))
	defer up.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": up.URL, "model": "synthetic-old"}}}, 200)
	call(t, s, "PUT", "/api/v1/system/processing/pause", M{"paused": true}, 200)
	pending := startQueuedAnalysis(New(s.Pool, s.Config, s.Version), ctx, "message_analysis")
	waitUnboundLLM(t, s, ctx)
	// Pausing must not reserve capacity needed by an interactive request.
	tx := must(s.Pool.Begin(ctx))
	var available bool
	check(tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock($1)", int64(llmLockBase)).Scan(&available))
	_ = tx.Rollback(context.Background())
	if !available || requests.Load() != 0 {
		t.Fatal("paused work occupied a model slot")
	}
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": up.URL, "model": "synthetic-current"}}}, 200)
	call(t, s, "PUT", "/api/v1/system/processing/pause", M{"paused": false}, 200)
	queuedResult(t, ctx, pending, "synthetic-current")
}

func TestQueuedLLMUsesCurrentCascadeWithoutWaitingForRemovedConnection(t *testing.T) {
	s := testServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var requests atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		if str(body, "model") != "synthetic-current" {
			t.Error("old cascade was executed")
		}
		writeJSON(w, 200, M{"message": M{"content": "Complete"}})
	}))
	defer up.Close()
	old := routingConnection(t, s, "Synthetic old", "ollama", up.URL, "synthetic-old", "", M{})
	current := routingConnection(t, s, "Synthetic current", "ollama", up.URL, "synthetic-current", "", M{})
	routingSteps(t, s, "archive_answer", M{}, M{"connection_id": old["id"], "settings": M{}})
	held := must(s.Pool.Begin(ctx))
	defer held.Rollback(context.Background())
	check(acquireLLMConnectionSlot(ctx, held, 1, str(old, "id")))
	pending := startQueuedAnalysis(New(s.Pool, s.Config, s.Version), ctx, "archive_answer")
	id := waitUnboundLLM(t, s, ctx)
	routingSteps(t, s, "archive_answer", M{}, M{"connection_id": current["id"], "settings": M{}})
	// The old connection stays occupied. Its removal from the route must wake
	// work onto the current connection without requiring that old slot to free.
	queuedResult(t, ctx, pending, "synthetic-current")
	var count int
	var model string
	check(s.Pool.QueryRow(ctx, "SELECT count(*) FROM llm_cascade_waits").Scan(&count))
	check(s.Pool.QueryRow(ctx, "SELECT model FROM llm_recent_requests WHERE id=$1", id).Scan(&model))
	if count != 0 || model != "synthetic-current" || requests.Load() != 1 {
		t.Fatal("stale cursor/model or repeated attempt", count, model, requests.Load())
	}
}

func TestQueuedLLMCancellationLeavesNoModelOrSlot(t *testing.T) {
	s := testServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("cancelled queued request reached transport")
		w.WriteHeader(500)
	}))
	defer up.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": up.URL, "model": "synthetic-old"}}}, 200)
	held := must(s.Pool.Begin(ctx))
	defer held.Rollback(context.Background())
	check(acquireLLMConnectionSlot(ctx, held, 1, "default"))
	pendingCtx, stop := context.WithCancel(ctx)
	done := startQueuedAnalysis(New(s.Pool, s.Config, s.Version), pendingCtx, "archive_answer")
	id := waitUnboundLLM(t, s, ctx)
	stop()
	select {
	case result := <-done:
		if !errors.Is(result.err, context.Canceled) {
			t.Fatal(result.err)
		}
	case <-ctx.Done():
		t.Fatal("cancellation did not release pending work")
	}
	var model, outcome string
	var duration float64
	var finished bool
	check(s.Pool.QueryRow(ctx, "SELECT model,outcome,duration_ms,finished_at IS NOT NULL FROM llm_recent_requests WHERE id=$1", id).Scan(&model, &outcome, &duration, &finished))
	if model != "" || outcome != "cancelled" || duration != 0 || !finished {
		t.Fatal("queued cancellation attributed work to a model", model, outcome, duration, finished)
	}
	_ = held.Rollback(context.Background())
	tx := must(s.Pool.Begin(ctx))
	defer tx.Rollback(context.Background())
	var free bool
	check(tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock($1)", int64(llmLockBase)).Scan(&free))
	if !free {
		t.Fatal("model reservation leaked")
	}
}
