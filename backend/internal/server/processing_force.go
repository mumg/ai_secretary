package server

import (
	"context"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// Broadcast a wake-up to all local analysis loops. PostgreSQL notifications
// carry the signal between the API and the separately running worker process.
type processingWake struct {
	mu sync.Mutex
	ch chan struct{}
}

func (w *processingWake) snapshot() <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ch == nil {
		w.ch = make(chan struct{})
	}
	return w.ch
}

func (w *processingWake) signal() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ch != nil {
		close(w.ch)
	}
	w.ch = make(chan struct{})
}

func (s *Server) listenProcessingWake(ctx context.Context) {
	for ctx.Err() == nil {
		conn, err := pgx.ConnectConfig(ctx, s.Pool.Config().ConnConfig.Copy())
		var schema string
		if err == nil {
			err = conn.QueryRow(ctx, "SELECT current_schema()").Scan(&schema)
		}
		if err == nil {
			channel := "improver_processing_wake"
			if s.chatProcessor {
				channel = "improver_chat_processing_wake"
			}
			_, err = conn.Exec(ctx, "LISTEN "+channel)
		}
		if err == nil {
			// Also recheck the queue after reconnecting: a notification could
			// have arrived before LISTEN. Regular polling remains the fallback.
			s.processingWake.signal()
			for ctx.Err() == nil {
				notification, waitErr := conn.WaitForNotification(ctx)
				if err = waitErr; err != nil {
					break
				}
				if notification.Payload == "" || notification.Payload == schema {
					s.processingWake.signal()
				}
			}
		}
		if conn != nil {
			closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = conn.Close(closeCtx)
			cancel()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (q *request) forceLLMProcessing() M {
	if q.processingPaused() {
		fail(409, "Сначала возобновите обработку")
	}
	counts := M{}
	var released int64
	update := func(kind, sql string) {
		tag, err := q.db.Exec(q.Context, sql)
		check(err)
		counts[kind] = tag.RowsAffected()
		released += tag.RowsAffected()
	}
	// Never wait for or change rows locked by an active analysis. In
	// particular, focused extraction keeps COMPLETED events locked while
	// calling the model. Existing worker claims retain ordering and limits.
	update("events", `UPDATE communication_events SET next_analysis_at=NULL,updated_at=now()
		WHERE id IN (SELECT id FROM communication_events WHERE analysis_state='PENDING'
		AND next_analysis_at IS NOT NULL FOR UPDATE SKIP LOCKED)`)
	update("task_extraction", `UPDATE communication_events SET analysis_result=jsonb_set(
		analysis_result::jsonb,'{task_extraction}',(analysis_result::jsonb->'task_extraction') - 'next_at'),updated_at=now()
		WHERE id IN (SELECT id FROM communication_events WHERE analysis_state='COMPLETED'
		AND analysis_result::jsonb->'task_extraction'->>'status'='PENDING'
		AND analysis_result::jsonb->'task_extraction' ? 'next_at' FOR UPDATE SKIP LOCKED)`)
	update("thread_topics", `UPDATE conversation_threads SET topic_summary_status='PENDING',
		topic_summary_retry_at=NULL,topic_summary_attempts=0,topic_summary_error=NULL,updated_at=now()
		WHERE id IN (SELECT id FROM conversation_threads WHERE topic_summary_status IN ('PENDING','FAILED')
		AND (topic_summary_retry_at IS NOT NULL OR topic_summary_status='FAILED') FOR UPDATE SKIP LOCKED)`)
	update("chat", `UPDATE chat_requests SET next_attempt_at=NULL,updated_at=now()
		WHERE id IN (SELECT id FROM chat_requests WHERE status='PENDING'
		AND next_attempt_at IS NOT NULL FOR UPDATE SKIP LOCKED)`)
	// Delivered only when this request's transaction commits.
	q.exec("SELECT pg_notify('improver_processing_wake','')")
	return M{"released": released, "queues": counts}
}
