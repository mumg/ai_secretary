package server

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func (s *Server) startWorkerWatchdog(parent context.Context) func() {
	ctx, cancel := context.WithCancel(parent)
	cfg := s.Pool.Config().Copy()
	cfg.MaxConns = 2
	cfg.MinConns = 0
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		cancel()
		slog.Error("cannot initialize independent worker watchdog")
		return func() {}
	}
	s.watchdog.mu.Lock()
	s.watchdog.instance = newID()
	s.watchdog.state = "starting"
	s.watchdog.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer pool.Close()
		tick := func() { s.workerWatchdogTick(ctx, pool, time.Now()) }
		tick()
		timer := time.NewTicker(workerWatchdogInterval)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				end, stop := context.WithTimeout(context.Background(), 3*time.Second)
				defer stop()
				s.watchdog.mu.Lock()
				id := s.watchdog.instance
				s.watchdog.mu.Unlock()
				_, _ = pool.Exec(end, "UPDATE worker_watchdog_instances SET state='stopped',heartbeat_at=now() WHERE id=$1", id)
				return
			case <-timer.C:
				tick()
			}
		}
	}()
	return func() { cancel(); <-done }
}

func (s *Server) reportWorkerHeartbeat(now time.Time, state, reason string) {
	s.watchdog.mu.Lock()
	s.watchdog.state = state
	s.watchdog.reason = reason
	if state == "restart_required" && s.watchdog.fatalReason == "" {
		s.watchdog.fatalReason = reason
	}
	reporter := s.watchdog.reporter
	id := s.watchdog.instance
	s.watchdog.mu.Unlock()
	if reporter != nil {
		reporter(WorkerHeartbeat{Instance: id, Time: now.UTC(), State: state, Reason: reason})
	}
}

func (s *Server) workerWatchdogTick(parent context.Context, pool *pgxpool.Pool, now time.Time) {
	defer func() {
		if recover() != nil {
			s.reportWorkerHeartbeat(now, "database_unavailable", "monitor_query")
			slog.Warn("watchdog database check failed; retry scheduled")
		}
	}()
	workers, restart := s.inspectWorkers(now)
	s.watchdog.mu.Lock()
	priorFatal := s.watchdog.fatalReason != ""
	priorReason := s.watchdog.fatalReason
	s.watchdog.mu.Unlock()
	if restart || priorFatal {
		reason := priorReason
		if restart || reason == "" {
			reason = "worker_did_not_cancel"
		}
		s.reportWorkerHeartbeat(now, "restart_required", reason)
		ctx, done := context.WithTimeout(parent, 3*time.Second)
		defer done()
		s.watchdog.mu.Lock()
		id := s.watchdog.instance
		metrics := M{"recovered": s.watchdog.recovered, "cancelled": s.watchdog.cancelled, "wakeups": s.watchdog.wakeups, "panics": s.watchdog.panics, "process_restarts": s.watchdog.parentRestart}
		s.watchdog.mu.Unlock()
		_, _ = pool.Exec(ctx, `INSERT INTO worker_watchdog_instances(id,state,reason,workers,metrics) VALUES($1,'restart_required',$2,$3,$4)
 ON CONFLICT(id) DO UPDATE SET heartbeat_at=now(),state='restart_required',reason=excluded.reason,workers=excluded.workers,metrics=excluded.metrics,state_since=CASE WHEN worker_watchdog_instances.state='restart_required' THEN worker_watchdog_instances.state_since ELSE now() END`, id, reason, workflowJSON(workers), workflowJSON(metrics))
		return
	}
	s.reportWorkerHeartbeat(now, "running", "")
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		s.reportWorkerHeartbeat(now, "database_unavailable", "monitor_database")
		return
	}
	defer tx.Rollback(context.Background())
	_, err = tx.Exec(ctx, "SET LOCAL lock_timeout='100ms'; SET LOCAL statement_timeout='2000ms'")
	if err != nil {
		return
	}
	q := &request{Context: ctx, db: tx, server: s}
	// Use the same transaction boundary/privacy handling as worker jobs, on an
	// independent pool. No source data is persisted in watchdog telemetry.
	repaired := q.recoverWatchdogClaims()
	queue := q.watchdogQueueSnapshot()
	runnable := boolean(queue, "runnable")
	active := 0
	for _, w := range workers {
		if phase := str(w, "phase"); phase != "idle" && phase != "faulted" {
			active++
		}
	}
	// Include other healthy worker processes before deciding that a queue is idle.
	peerRows := q.rows(`SELECT workers FROM worker_watchdog_instances WHERE id<>$1 AND heartbeat_at>now()-interval '20 seconds' AND state NOT IN ('stopped','restart_required')`, s.watchdog.instance)
	combined := append([]M{}, workers...)
	for _, peer := range peerRows {
		combined = append(combined, workflowRecords(peer["workers"])...)
	}
	runningConnections := map[string]bool{}
	for _, request := range q.rows(`SELECT connection_id FROM llm_recent_requests WHERE outcome='pending' AND phase='running' AND lease_until>now()`) {
		connection := str(request, "connection_id")
		if connection == "" {
			connection = "default"
		}
		runningConnections[connection] = true
	}
	providerStuck := s.observeProviderWatchdog(now, combined, runningConnections)
	var peersBusy bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM worker_watchdog_instances i CROSS JOIN LATERAL jsonb_array_elements(i.workers) w
 WHERE i.id<>$1 AND i.heartbeat_at>now()-interval '20 seconds' AND i.state NOT IN ('stopped','restart_required') AND w->>'phase'<>'idle')`, s.watchdog.instance).Scan(&peersBusy)
	if err != nil {
		return
	}
	wake, fatal := s.observeQueueWatchdog(now, fmt.Sprint(queue["signature"]), runnable, active > 0 || peersBusy || num(queue, "llm_active") > 0)
	state, reason := "running", ""
	if providerStuck {
		state, reason = "restart_required", "provider_slots_idle"
	} else if fatal {
		state, reason = "restart_required", "runnable_queue_idle"
	} else if repaired > 0 {
		state = "recovering"
	}
	s.watchdog.mu.Lock()
	s.watchdog.recovered += repaired
	metrics := M{"recovered": s.watchdog.recovered, "cancelled": s.watchdog.cancelled, "wakeups": s.watchdog.wakeups, "panics": s.watchdog.panics, "process_restarts": s.watchdog.parentRestart, "active": active, "workers": len(workers), "pending_events": queue["pending_events"], "runnable": 0}
	if runnable {
		metrics["runnable"] = 1
	}
	if !s.watchdog.lastQueueProgress.IsZero() {
		metrics["queue_progress_age_seconds"] = max(0, now.Round(0).Sub(s.watchdog.lastQueueProgress.Round(0)).Seconds())
	}
	id := s.watchdog.instance
	s.watchdog.mu.Unlock()
	_, err = tx.Exec(ctx, `INSERT INTO worker_watchdog_instances(id,state,reason,workers,metrics) VALUES($1,$2,$3,$4,$5)
 ON CONFLICT(id) DO UPDATE SET heartbeat_at=now(),state=excluded.state,reason=excluded.reason,workers=excluded.workers,metrics=excluded.metrics,state_since=CASE WHEN worker_watchdog_instances.state=excluded.state THEN worker_watchdog_instances.state_since ELSE now() END`, id, state, reason, workflowJSON(workers), workflowJSON(metrics))
	if err != nil {
		return
	}
	if wake || repaired > 0 {
		_, err = tx.Exec(ctx, "SELECT pg_notify('improver_processing_wake','')")
		if err != nil {
			return
		}
	}
	_, err = tx.Exec(ctx, "DELETE FROM worker_watchdog_instances WHERE heartbeat_at<now()-interval '30 days'")
	if err != nil {
		return
	}
	if err = tx.Commit(ctx); err != nil {
		return
	}
	if wake || repaired > 0 {
		s.processingWake.signal()
	}
	s.reportWorkerHeartbeat(now, state, reason)
}

func (s *Server) observeQueueWatchdog(now time.Time, signature string, runnable, busy bool) (wake, fatal bool) {
	s.watchdog.mu.Lock()
	defer s.watchdog.mu.Unlock()
	if signature != s.watchdog.queueSignature {
		s.watchdog.queueSignature = signature
		s.watchdog.lastQueueProgress = now
		s.watchdog.idleSince = time.Time{}
		s.watchdog.idleWakes = 0
	}
	if !s.watchdog.ready || !runnable || busy {
		s.watchdog.idleSince = time.Time{}
		s.watchdog.idleWakes = 0
		return
	}
	if s.watchdog.idleSince.IsZero() {
		s.watchdog.idleSince = now
		return
	}
	if now.Round(0).Sub(s.watchdog.idleSince.Round(0)) < 30*time.Second {
		return
	}
	if s.watchdog.idleWakes >= 3 {
		return false, true
	}
	if s.watchdog.lastWake.IsZero() || now.Round(0).Sub(s.watchdog.lastWake.Round(0)) >= 10*time.Second {
		s.watchdog.lastWake = now
		s.watchdog.idleWakes++
		s.watchdog.wakeups++
		wake = true
	}
	return
}

func (q *request) recoverWatchdogClaims() int64 {
	var total int64
	steps := q.wfRows(`SELECT s.id,s.run_id,s.node_id FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id
 WHERE r.state NOT IN ('COMPLETED','CANCELLED','REJECTED','FAILED') AND s.state='RUNNING' AND s.updated_at<now()-interval '30 seconds'
 AND (NOT $1::boolean OR r.object_type='chat') FOR UPDATE OF r,s SKIP LOCKED LIMIT 50`, q.processingPaused())
	for _, step := range steps {
		q.wfExec(`UPDATE wf_steps SET state='RETRY',lease_token=NULL,lease_until=NULL,next_at=now(),updated_at=now() WHERE id=$1`, step["id"])
		q.wfHistory(step["run_id"], step["id"], str(step, "node_id"), "watchdog_recovered", M{"reason": "executor_lost"})
	}
	total += int64(len(steps))
	if q.processingPaused() {
		return total
	}
	// Reconcile terminal workflows before releasing old source-order barriers.
	for _, run := range q.wfRows(`SELECT r.* FROM communication_events e JOIN wf_runs r ON r.id=e.wf_run_id
 WHERE e.analysis_state='PROCESSING' AND r.state IN ('COMPLETED','FAILED','CANCELLED','REJECTED')
 AND NOT EXISTS(SELECT 1 FROM wf_runs sibling WHERE sibling.object_type='event' AND sibling.object_id=r.object_id AND sibling.event_key=r.event_key AND sibling.mode='live' AND sibling.state NOT IN ('COMPLETED','FAILED','CANCELLED','REJECTED'))
 FOR UPDATE OF e,r SKIP LOCKED LIMIT 50`) {
		q.workflowEventGroupState(run)
		total++
	}
	tag := must(q.db.Exec(q.Context, `WITH candidates AS (SELECT e.id FROM communication_events e WHERE e.analysis_state='PROCESSING'
 AND e.updated_at<now()-interval '30 seconds' AND NOT EXISTS(SELECT 1 FROM wf_runs r WHERE r.id=e.wf_run_id)
 FOR NO KEY UPDATE OF e SKIP LOCKED LIMIT 50)
 UPDATE communication_events SET analysis_state='PENDING',next_analysis_at=NULL,analysis_error=NULL,updated_at=now() WHERE id IN(SELECT id FROM candidates)`))
	total += tag.RowsAffected()
	// Whole-chat summaries keep an advisory transaction lock while the model
	// runs. The row remains available so imports can append messages; its age
	// alone is not evidence that its owner disappeared.
	for _, thread := range q.rows(`SELECT t.id,t.topic_summary_attempts FROM conversation_threads t WHERE t.topic_summary_status='PROCESSING'
 AND t.updated_at<now()-interval '30 seconds' AND EXISTS(SELECT 1 FROM communication_events e WHERE e.source_id=t.source_id AND e.thread_external_id=t.thread_external_id AND e.event_type='message')
 FOR UPDATE OF t SKIP LOCKED LIMIT 50`) {
		var acquired bool
		check(q.db.QueryRow(q.Context, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))`, "chat-summary:"+str(thread, "id")).Scan(&acquired))
		if !acquired {
			continue
		}
		q.update("conversation_threads", thread["id"], M{"topic_summary_status": "PENDING", "topic_summary_retry_at": nil, "topic_summary_attempts": max(0, num(thread, "topic_summary_attempts")-1)})
		total++
	}
	return total
}
func (q *request) watchdogQueueSnapshot() M {
	paused := q.processingPaused()
	metrics := q.one(`SELECT count(*) FILTER(WHERE analysis_state='PENDING') AS pending_events,
 count(*) FILTER(WHERE analysis_state IN ('COMPLETED','SKIPPED','IGNORED','FAILED','CANCELLED')) AS finished_events FROM communication_events`)
	eventQuery := eventClaimSQL()
	eventQuery = strings.Replace(eventQuery, "SELECT * FROM communication_events e", "SELECT 1 FROM communication_events e", 1)

	eventReady := false
	if !paused {
		sql, args := q.sourceQuery("SELECT EXISTS("+eventQuery+")", []any{false})
		check(q.db.QueryRow(q.Context, sql, args...).Scan(&eventReady))
	}
	ready := q.wfOne(`SELECT EXISTS(SELECT s.id FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE r.state NOT IN ('COMPLETED','FAILED','CANCELLED','REJECTED')
 AND (NOT $1::boolean OR r.object_type='chat') AND ((s.state IN ('PENDING','RETRY') AND s.next_at<=now()) OR(s.state='RUNNING' AND s.lease_until<now())) FOR UPDATE OF r,s SKIP LOCKED LIMIT 1) AS ready`, paused)
	llm := q.one("SELECT count(*) AS n FROM llm_recent_requests WHERE outcome='pending' AND lease_until>now()")
	last := q.wfOne("SELECT coalesce(max(updated_at)::text,'') AS latest FROM wf_runs WHERE state IN ('COMPLETED','FAILED','CANCELLED','REJECTED')")
	topicReady := false
	if !paused {
		query := strings.Replace(threadTopicsClaimSQL, "SELECT t.*, stats.message_count,stats.is_chat,stats.expected_version", "SELECT 1", 1)
		sql, args := q.sourceQuery("SELECT EXISTS("+query+")", nil)
		check(q.db.QueryRow(q.Context, sql, args...).Scan(&topicReady))
	}
	metrics["runnable"] = eventReady || boolean(ready, "ready") || topicReady
	metrics["llm_active"] = llm["n"]
	metrics["signature"] = fmt.Sprint(metrics["finished_events"], last["latest"])
	return metrics
}

// A healthy provider must not hide another provider's dead admission slot.
// Pause is represented by its own phase and is never treated as starvation.
func (s *Server) observeProviderWatchdog(now time.Time, workers []M, running map[string]bool) bool {
	waiting := map[string]bool{}
	for _, w := range workers {
		connection := str(w, "connection_id")
		if connection == "" {
			connection = "default"
		}
		switch str(w, "phase") {
		case "llm_running":
			running[connection] = true
		case "waiting_llm":
			waiting[connection] = true
		}
	}
	s.watchdog.mu.Lock()
	defer s.watchdog.mu.Unlock()
	if s.watchdog.providerIdle == nil {
		s.watchdog.providerIdle = map[string]time.Time{}
	}
	for connection := range s.watchdog.providerIdle {
		if !waiting[connection] || running[connection] {
			delete(s.watchdog.providerIdle, connection)
		}
	}
	fatal := false
	for connection := range waiting {
		if running[connection] {
			continue
		}
		start, exists := s.watchdog.providerIdle[connection]
		if !exists {
			s.watchdog.providerIdle[connection] = now
		} else if now.Round(0).Sub(start.Round(0)) > 60*time.Second {
			fatal = true
		}
	}
	return fatal
}
