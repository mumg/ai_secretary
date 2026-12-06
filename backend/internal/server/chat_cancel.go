package server

import (
	"context"
	"time"
)

// The stop marker commits before waiting for workflow row locks. Otherwise a
// cancellation request would wait behind the very inference it must interrupt.
func (s *Server) stopChat(ctx context.Context, id string) error {
	_, err := s.job(ctx, func(q *request) bool {
		row := q.one("SELECT status,control_state FROM chat_requests WHERE id=$1 FOR NO KEY UPDATE", id)
		if row["control_state"] == "CANCELLED" {
			return false
		}
		if row["status"] == "COMPLETED" || row["status"] == "FAILED" {
			fail(409, "Execution has finished")
		}
		q.exec(`UPDATE chat_requests SET control_state='CANCELLED',status='FAILED',error='Выполнение отменено пользователем',next_attempt_at=NULL,updated_at=now() WHERE id=$1`, id)
		q.historyEvent(id, "chat.cancelled", M{"reason": "user_stop"})
		q.exec(`UPDATE chat_activity SET details=details || '{"pending":false}'::jsonb WHERE request_id=$1 AND kind='user' AND details->>'pending'='true'`, id)
		q.exec(`SELECT pg_notify('improver_processing_wake',current_schema()),pg_notify('improver_chat_processing_wake',current_schema())`)
		return true
	})
	return err
}

// A child workflow can operate on a domain object of its own. Its parent
// chain still identifies the chat request that owns its execution.
func (q *request) workflowChatRequestID(run M) string {
	if run["mode"] != "live" {
		return ""
	}
	if run["object_type"] == "chat" {
		return str(run, "object_id")
	}
	if run["parent_id"] == nil {
		return ""
	}
	rows := q.wfRows(`WITH RECURSIVE ancestors AS (
		SELECT id,parent_id,object_type,object_id FROM wf_runs WHERE id=$1
		UNION ALL SELECT p.id,p.parent_id,p.object_type,p.object_id FROM wf_runs p
		JOIN ancestors a ON a.parent_id=p.id WHERE a.object_type IS DISTINCT FROM 'chat'
	) SELECT object_id FROM ancestors WHERE object_type='chat' LIMIT 1`, run["parent_id"])
	if len(rows) == 0 {
		return ""
	}
	return str(rows[0], "object_id")
}

// Notification wakes the check across API/worker processes; the short poll
// closes startup/reconnect races and also works without a LISTEN loop.
func (s *Server) chatCancellationContext(parent context.Context, id string) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	if !validUUID(id) {
		return ctx, cancel
	}
	stopped := func() bool {
		probe, done := context.WithTimeout(ctx, time.Second)
		defer done()
		var cancelled bool
		err := s.Pool.QueryRow(probe, `SELECT EXISTS(SELECT 1 FROM chat_requests WHERE id=$1 AND control_state='CANCELLED')`, id).Scan(&cancelled)
		if err != nil {
			return ctx.Err() != nil
		}
		return cancelled
	}
	wake := s.processingWake.snapshot()
	if stopped() {
		cancel()
		return ctx, cancel
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-wake:
			case <-ticker.C:
			}
			wake = s.processingWake.snapshot()
			if stopped() {
				cancel()
				return
			}
		}
	}()
	return ctx, func() { cancel(); <-done }
}
