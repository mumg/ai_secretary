package server

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLLMSemaphoreAllowsConfiguredParallelRequests(t *testing.T) {
	s := testServer(t)
	ctx := context.Background()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"max_parallel_requests": 2}}}, 200)
	first, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Rollback(ctx)
	second, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Rollback(ctx)
	// Unrelated signed advisory keys are exposed as unsigned halves by
	// pg_locks. Reading all providers must not overflow bigint or count them.
	if _, err := second.Exec(ctx, "SELECT pg_advisory_xact_lock(-1::bigint)"); err != nil {
		t.Fatal(err)
	}
	if err := acquireLLMSlot(ctx, first, 2); err != nil {
		t.Fatal(err)
	}
	if err := acquireLLMSlot(ctx, second, 2); err != nil {
		t.Fatal(err)
	}
	var metrics M
	_, err = s.job(ctx, func(q *request) bool { metrics = obj(q.semaphoreStatus(), "metrics"); return false })
	if err != nil {
		t.Fatal(err)
	}
	if num(metrics, "capacity") != 2 || num(metrics, "in_use") != 2 {
		t.Fatalf("unexpected semaphore metrics: %v", metrics)
	}
	third, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	if err := acquireLLMSlot(short, third, 2); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("third request acquired full semaphore: %v", err)
	}
	_ = third.Rollback(ctx)
	if err := first.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	fourth, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer fourth.Rollback(ctx)
	if err := acquireLLMSlot(ctx, fourth, 2); err != nil {
		t.Fatalf("released slot unavailable: %v", err)
	}
}
