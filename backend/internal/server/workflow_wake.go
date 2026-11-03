package server

import (
	"context"
	"time"
)

// Notifications handle ready work. A one-shot timer handles future deadlines;
// the upper bound also recovers work after an interrupted listener connection.
func (s *Server) workflowNextWake(ctx context.Context) time.Duration {
	paused, err := s.processingPaused(ctx)
	if err != nil {
		return time.Second
	}
	var seconds float64
	err = s.Pool.QueryRow(ctx, `SELECT coalesce(min(CASE WHEN due<=clock_timestamp() AND ready THEN 0.1
 WHEN due>clock_timestamp() THEN least(30,extract(epoch FROM due-clock_timestamp())) END),30)::double precision
 FROM (SELECT CASE WHEN s.state='RUNNING' OR s.operation->>'status'='SENDING' THEN s.lease_until ELSE s.next_at END AS due,
 s.state IN ('PENDING','RETRY','WAITING_TIME','WAITING_CHILDREN') AS ready
 FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id
 WHERE `+workflowQueuePredicate(ctx, "r")+` AND (NOT $1::boolean OR r.object_type='chat') AND r.state NOT IN ('COMPLETED','CANCELLED','REJECTED','FAILED')
 AND s.state IN ('PENDING','RETRY','WAITING_TIME','WAITING_CHILDREN','RUNNING','WAITING_MAIL','WAITING_CALENDAR','WAITING_PLUGIN')
 AND NOT EXISTS(SELECT 1 FROM chat_requests c WHERE r.object_type='chat' AND c.id::text=r.object_id AND c.control_state<>'RUNNING')) deadlines
	`, paused).Scan(&seconds)
	if err != nil {
		return time.Second
	}
	return max(time.Millisecond, time.Duration(seconds*float64(time.Second)))
}

func (s *Server) chatNextWake(ctx context.Context) time.Duration {
	var seconds float64
	err := s.Pool.QueryRow(ctx, `SELECT coalesce(least(30,extract(epoch FROM min(next_attempt_at)-clock_timestamp())),30)::double precision
 FROM chat_requests WHERE status='PENDING' AND control_state='RUNNING' AND next_attempt_at>clock_timestamp()`).Scan(&seconds)
	if err != nil {
		return time.Second
	}
	return max(time.Millisecond, time.Duration(seconds*float64(time.Second)))
}
