package server

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestChatIntakeQueuesMessagesWithoutExecutingTheirModels(t *testing.T) {
	s := testServer(t)
	var modelCalls atomic.Int64
	chatWorkflowModel(t, s, func(M) any { modelCalls.Add(1); return M{"category": "conversation"} })
	for range 2 {
		call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Synthetic queued message"}, 202)
	}
	for range 2 {
		if !s.processChatQueued(t.Context()) {
			t.Fatal("chat intake failed to queue a message")
		}
	}
	var processing, runs int
	check(s.Pool.QueryRow(t.Context(), "SELECT count(*) FROM chat_requests WHERE status='PROCESSING'").Scan(&processing))
	check(s.Pool.QueryRow(t.Context(), "SELECT count(*) FROM wf_runs WHERE object_type='chat' AND parent_id IS NULL").Scan(&runs))
	if processing != 2 || runs != 2 || modelCalls.Load() != 0 {
		t.Fatal("intake ran a model or waited behind another conversation", processing, runs, modelCalls.Load())
	}
}

func TestChatWorkflowQueueSurvivesExhaustedBackgroundPool(t *testing.T) {
	s := testServer(t)
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Synthetic isolated queue question"}, 202).(map[string]any))
	var chat, background string
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		definition := q.wfOne("SELECT * FROM wf_definitions WHERE id='builtin.chat'")
		graph := workflowLinear([]string{"core.trigger", "core.finish"})
		env := M{"date": q.now(), "source": M{}, "sender": nil, "participants": []any{}, "title": "Synthetic queued task", "original": q.get("chat_requests", row["id"]), "context": M{}}
		chat = str(q.workflowStart(definition, graph, graph.Nodes[0].ID, env, newID(), "live", "chat", str(row, "id"), "", nil), "id")
		background = str(q.workflowStart(definition, graph, graph.Nodes[0].ID, env, newID(), "live", "event", newID(), "", nil), "id")
	})
	config := s.Pool.Config().Copy()
	config.MaxConns, config.MinConns = 2, 0
	monitor := must(pgxpool.NewWithConfig(t.Context(), config))
	t.Cleanup(monitor.Close)
	held := []*pgxpool.Conn{}
	for range s.Pool.Config().MaxConns {
		held = append(held, must(s.Pool.Acquire(t.Context())))
	}
	t.Cleanup(func() {
		for _, conn := range held {
			conn.Release()
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); s.workflowExecutor(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		var state, other string
		check(monitor.QueryRow(t.Context(), "SELECT state FROM wf_runs WHERE id=$1", chat).Scan(&state))
		check(monitor.QueryRow(t.Context(), "SELECT state FROM wf_runs WHERE id=$1", background).Scan(&other))
		if state == "COMPLETED" {
			if other == "COMPLETED" {
				t.Fatal("the chat queue stole background work")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("chat workflow waited behind exhausted background database connections")
}
