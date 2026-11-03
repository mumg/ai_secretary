package server

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReadyChatDiscoveryResumesAfterClaimRollbackWithoutNotify(t *testing.T) {
	s := testServer(t)
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Synthetic discovery"}, 202).(map[string]any))
	var runID string
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		g := workflowLinear([]string{"core.trigger", "core.application.capabilities", "core.finish"})
		g.Nodes[1].Parameters = M{"section": "plugins", "offset": 0, "limit": 20}
		env := M{"date": q.now(), "source": M{}, "sender": nil, "participants": []any{}, "title": "Synthetic discovery", "original": q.get("chat_requests", row["id"]), "context": M{}}
		runID = str(q.workflowStart(q.wfOne("SELECT * FROM wf_definitions WHERE id='builtin.chat'"), g, g.Nodes[0].ID, env, newID(), "live", "chat", str(row, "id"), "", nil), "id")
	})
	if !s.processWorkflowStep(t.Context(), runID) {
		t.Fatal("trigger was not completed")
	}
	blocker := must(s.Pool.Begin(t.Context()))
	t.Cleanup(func() { blocker.Rollback(context.Background()) })
	_, err := blocker.Exec(t.Context(), "SELECT id FROM wf_steps WHERE run_id=$1 AND node_id='step-1' FOR UPDATE", runID)
	check(err)
	tracer := &chatSnapshotQueries{}
	config := s.Pool.Config().Copy()
	config.ConnConfig.Tracer = tracer
	pool := must(pgxpool.NewWithConfig(t.Context(), config))
	t.Cleanup(pool.Close)
	executor := New(pool, s.Config, s.Version)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); executor.workflowExecutor(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	deadline := time.Now().Add(2 * time.Second)
	for tracer.workflowCount.Load() < 4 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if tracer.workflowCount.Load() < 4 {
		t.Fatal("executors did not inspect the locked ready step")
	}
	time.Sleep(50 * time.Millisecond)
	// Rolling back a competing claim does not generate any NOTIFY. The step
	// was already ready; it must not wait for an unrelated 30-second timer.
	check(blocker.Rollback(t.Context()))
	start := time.Now()
	deadline = start.Add(time.Second)
	for time.Now().Before(deadline) {
		var state string
		check(s.Pool.QueryRow(t.Context(), "SELECT state FROM wf_runs WHERE id=$1", runID).Scan(&state))
		if state == "COMPLETED" {
			t.Logf("Claim rollback to discovery completion: %s", time.Since(start))
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("ready discovery slept until the fallback timer after a claim rollback")
}

func TestPausedBackgroundReadyWorkKeepsIdleWake(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		g := workflowLinear([]string{"core.trigger", "core.finish"})
		env := M{"date": q.now(), "source": M{}, "sender": nil, "participants": []any{}, "title": "Synthetic paused task", "original": M{}, "context": M{}}
		q.workflowStart(q.wfOne("SELECT * FROM wf_definitions WHERE id='builtin.chat'"), g, g.Nodes[0].ID, env, newID(), "live", "event", newID(), "", nil)
	})
	ctx := withWorkflowQueue(t.Context(), backgroundWorkflowQueue)
	call(t, s, "PUT", "/api/v1/system/processing/pause", M{"paused": true}, 200)
	if delay := s.workflowNextWake(ctx); delay < time.Second {
		t.Fatal("paused background queue entered a fast retry loop", delay)
	}
	call(t, s, "PUT", "/api/v1/system/processing/pause", M{"paused": false}, 200)
	if delay := s.workflowNextWake(ctx); delay > 100*time.Millisecond {
		t.Fatal("ready resumed work waits for an idle timer", delay)
	}
}
