package server

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mumg/ai_secretary/backend/internal/config"
	"github.com/mumg/ai_secretary/backend/internal/store"
)

func (q *request) processingPaused() bool {
	return boolean(obj(q.settings(), "worker"), "processing_paused")
}

func (s *Server) processingPaused(ctx context.Context) (bool, error) {
	return s.processingPausedOn(ctx, s.Pool)
}

func (s *Server) processingPausedOn(ctx context.Context, db store.DB) (bool, error) {
	var paused bool
	fallback, _ := config.Section(s.Config.Defaults(), "worker")["processing_paused"].(bool)
	err := db.QueryRow(ctx, `SELECT COALESCE((SELECT payload::jsonb->'worker'->>'processing_paused'
 FROM system_settings WHERE id=1)::boolean,$1::boolean)`, fallback).Scan(&paused)
	return paused, err
}

func (q *request) interactiveAnalysis(call AnalysisRequest) bool {
	// Queued chat requests also run in the worker process.
	switch call.Purpose {
	case "chat_conversation", "chat_intent", "chat_analytics", "archive_reference_selection", "archive_answer", "workflow_edit":
		return true
	}
	return q.r != nil && !strings.HasPrefix(q.r.URL.Path, "/api/v1/plugins/")
}

// A pause never occupies a model slot or consumes a model timeout/retry.
func (q *request) acquireAnalysisSlot(ctx context.Context, cfg M, call AnalysisRequest) (pgx.Tx, error) {
	interactive := q.interactiveAnalysis(call)
	for {
		if !interactive {
			for {
				paused, err := q.server.processingPaused(ctx)
				if err != nil {
					return nil, err
				}
				if !paused {
					break
				}
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(500 * time.Millisecond):
				}
			}
		}
		tx, err := q.server.Pool.Begin(ctx)
		if err != nil {
			return nil, err
		}
		err = acquireLLMConnectionSlot(ctx, tx, int(num(cfg, "max_parallel_requests")), str(cfg, "connection_id"))
		if err == nil && !interactive {
			var paused bool
			paused, err = q.server.processingPausedOn(ctx, tx)
			if err == nil && paused {
				_ = tx.Rollback(context.Background())
				continue // It was paused while this request waited for a slot.
			}
		}
		if err != nil {
			_ = tx.Rollback(context.Background())
			return nil, err
		}
		return tx, nil
	}
}

func (q *request) setProcessingPaused() M {
	m := q.body()
	paused, ok := m["paused"].(bool)
	if !ok {
		fail(422, "paused must be boolean")
	}
	q.exec(`INSERT INTO system_settings(id,payload) VALUES(1,jsonb_build_object('worker',jsonb_build_object('processing_paused',$1::boolean)))
 ON CONFLICT(id) DO UPDATE SET payload=jsonb_set(system_settings.payload::jsonb,'{worker}',
 COALESCE(system_settings.payload::jsonb->'worker','{}'::jsonb)||jsonb_build_object('processing_paused',$1::boolean))
 WHERE system_settings.payload::jsonb->'worker'->>'processing_paused' IS DISTINCT FROM $1::text`, paused)
	q.exec("SELECT pg_notify('improver_processing_wake','')")
	q.exec("SELECT pg_notify('improver_changes','status')")
	return M{"paused": paused}
}
