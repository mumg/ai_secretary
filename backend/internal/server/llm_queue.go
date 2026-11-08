package server

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mumg/ai_secretary/backend/internal/store"
)

var errLLMRoutingChanged = errors.New("LLM routing changed while queued")

type llmQueueObserverKey struct{}

func notifyLLMQueue(ctx context.Context, waiting bool) {
	if observer, ok := ctx.Value(llmQueueObserverKey{}).(func(bool)); ok {
		observer(waiting)
	}
}

// A queued request contains work and a routing purpose, never a frozen model.
// One pending history row survives changes of settings while it waits.
type llmPendingRequest struct {
	id      int64
	started time.Time
	active  bool
}

type llmRoutingAdmission struct {
	signature string
	pending   llmPendingRequest
}

type llmReservedSlot struct {
	tx      pgx.Tx
	pending *llmPendingRequest
	started time.Time
	used    bool
}

func (q *request) runLLMRoute(call AnalysisRequest) (response AnalysisResponse, err error) {
	call.routing = &llmRoutingAdmission{}
	defer func() {
		if cause := recover(); cause != nil {
			if cancelled := q.Context.Err(); cancelled != nil {
				response, err = AnalysisResponse{}, cancelled
				q.finishPendingLLM(&call.routing.pending, err)
				return
			}
			q.finishPendingLLM(&call.routing.pending, &llmFailure{message: "Не удалось подготовить запрос LLM", unavailable: true})
			panic(cause)
		}
		// The transport normally consumes this ticket. Cancellation or a new
		// invalid route can terminate the queue before a transport attempt starts.
		if call.routing.pending.active {
			q.finishPendingLLM(&call.routing.pending, err)
		}
	}()
	for {
		response, err = q.runLLMRouteSnapshot(call)
		if cancelled := q.Context.Err(); cancelled != nil {
			var failure *llmFailure
			if !errors.As(err, &failure) {
				return AnalysisResponse{}, cancelled
			}
		}
		if !errors.Is(err, errLLMRoutingChanged) {
			return response, err
		}
		if err = q.Context.Err(); err != nil {
			return AnalysisResponse{}, err
		}
	}
}

func (q *request) finishPendingLLM(pending *llmPendingRequest, err error) {
	if !pending.active {
		return
	}
	if cancelled := q.Context.Err(); cancelled != nil {
		err = cancelled
	}
	measurement := llmMeasurement{wait: time.Since(pending.started)}
	q.server.finishLLMRecent(pending.id, measurement, llmOutcome(err))
	pending.active = false
	pending.id = 0
}

// Resolve routing on a fresh connection: a workflow transaction or a previous
// operation must not pin settings while this work waits for capacity.
func (q *request) reserveCurrentLLM(call AnalysisRequest) (M, pgx.Tx, error) {
	restore := workerPhase(q.Context, "waiting_llm", "", workerSilenceLimit)
	defer restore()
	waiting := false
	defer func() {
		if waiting {
			llmWaiting.Add(-1)
			notifyLLMQueue(q.Context, false)
		}
	}()
	for {
		if err := q.Context.Err(); err != nil {
			return nil, nil, err
		}
		workerProgress(q.Context)
		current, err := q.currentLLMRouteOn(q.server.Pool, string(call.Purpose))
		if err != nil {
			return nil, nil, err
		}
		if hash(llmStableRoute(current)) != call.routing.signature {
			return nil, nil, errLLMRoutingChanged
		}
		cfg := current
		if w := workerSpan(q.Context); w != nil {
			w.mu.Lock()
			w.connection = telemetryConnectionID(cfg)
			w.mu.Unlock()
		}
		if err = q.server.setLLMQueueHint(call.routing.pending.id, cfg); err != nil {
			return nil, nil, err
		}
		workerProgress(q.Context)
		allowed, err := q.llmAdmissionAllowed(q.server.Pool, call, cfg)
		if err != nil {
			return nil, nil, err
		}
		if allowed {
			if message := str(cfg, "connection_error"); message != "" {
				return nil, nil, &llmFailure{message: message, unavailable: true}
			}
			tx, e := q.server.Pool.Begin(q.Context)
			if e != nil {
				return nil, nil, e
			}
			capacity := max(1, int(num(cfg, "max_parallel_requests")))
			base := llmConnectionLockBase(telemetryConnectionID(cfg))
			for slot := 0; slot < capacity; slot++ {
				var acquired bool
				e = tx.QueryRow(q.Context, "SELECT pg_try_advisory_xact_lock($1)", base+int64(slot)).Scan(&acquired)
				if e != nil {
					_ = tx.Rollback(context.Background())
					return nil, nil, e
				}
				if !acquired {
					continue
				}
				// Check after admission as well: settings or pause can change while a
				// pool connection or advisory-lock query is in flight.
				current, e = q.currentLLMRouteOn(tx, string(call.Purpose))
				if e != nil {
					_ = tx.Rollback(context.Background())
					return nil, nil, e
				}
				if hash(llmStableRoute(current)) != call.routing.signature {
					_ = tx.Rollback(context.Background())
					return nil, nil, errLLMRoutingChanged
				}
				allowed, e = q.llmAdmissionAllowed(tx, call, current)
				if e != nil {
					_ = tx.Rollback(context.Background())
					return nil, nil, e
				}
				if !allowed {
					break
				}

				if e = q.renewChatPriority(call, current); e != nil {
					_ = tx.Rollback(context.Background())
					return nil, nil, e
				}
				return current, tx, nil
			}
			_ = tx.Rollback(context.Background())
		}
		if !waiting {
			llmWaiting.Add(1)
			waiting = true
			notifyLLMQueue(q.Context, true)
		}
		select {
		case <-q.Context.Done():
			return nil, nil, q.Context.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (q *request) queuedConfiguredLLM(call AnalysisRequest, cfg M) (answer M, err error) {
	call = q.chatPrepareCompaction(call, cfg)
	pending := &call.routing.pending
	if !pending.active {
		pending.started = time.Now()
		pending.id = q.server.startLLMRecentOnQueue(call.Schema, string(call.Purpose), call.Input, string(call.Retry.Kind), call.Retry.ID, q.llmQueuePriority(call), telemetryConnectionID(cfg))
		pending.active = true
	}
	selected, tx, err := q.reserveCurrentLLM(call)
	if err != nil {
		if !errors.Is(err, errLLMRoutingChanged) {
			q.finishPendingLLM(pending, err)
		}
		return nil, err
	}
	defer tx.Rollback(context.Background())
	// executeAnalysis reports the model that actually executed, not the
	// snapshot which existed before waiting.
	for key := range cfg {
		delete(cfg, key)
	}
	for key, value := range selected {
		cfg[key] = value
	}
	reservation := &llmReservedSlot{tx: tx, pending: pending, started: pending.started}
	call.reservation = reservation
	if call.routingSelected != nil {
		if err = call.routingSelected(call.routing.signature); err != nil {
			q.finishPendingLLM(pending, err)
			return nil, err
		}
	}
	answer, err = q.configuredLLM(call, cfg)
	if !reservation.used {
		q.finishPendingLLM(pending, err)
	}
	return answer, err
}

func (q *request) attemptRecent(call AnalysisRequest, cfg M) int64 {
	if lease := call.reservation; lease != nil && !lease.used {
		return lease.pending.id
	}
	return q.server.startLLMRecentOnQueue(call.Schema, string(call.Purpose), call.Input, string(call.Retry.Kind), call.Retry.ID, q.llmQueuePriority(call), telemetryConnectionID(cfg))
}
func (q *request) attemptWaitStarted(call AnalysisRequest) time.Time {
	if lease := call.reservation; lease != nil && !lease.used {
		return lease.started
	}
	return time.Now()
}
func (q *request) attemptSlot(call AnalysisRequest, cfg M) (pgx.Tx, error) {
	if lease := call.reservation; lease != nil && !lease.used {
		lease.used = true
		lease.pending.active = false
		lease.pending.id = 0
		return lease.tx, nil
	}
	// Explicit connection probes and subsequent calls inside an already running
	// document analysis retain the model selected for that operation.
	return q.acquireAnalysisSlot(q.Context, cfg, call)
}

func (q *request) currentLLMRouteOn(db store.DB, purpose string) (cfg M, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			if cancelled := q.Context.Err(); cancelled != nil {
				err = cancelled
				return
			}
			if failure, ok := cause.(error); ok {
				err = failure
				return
			}
			panic(cause)
		}
	}()
	reader := *q
	reader.db = db
	cfg = reader.llmRoute(purpose)
	return cfg, nil
}

// Priority belongs to the requesting operation, not its selected provider.
// Archive answers also run in background meeting-context workflows, so their
// purpose alone must not promote them to chat priority.
func (q *request) llmQueuePriority(call AnalysisRequest) int {
	if str(q.workflowRun, "object_type") == "chat" ||
		(q.r != nil && strings.HasPrefix(q.r.URL.Path, "/api/v1/chat/")) {
		return 100
	}
	switch call.Purpose {
	case "chat_conversation", "chat_intent", "chat_analytics", "chat_address_book", "chat_tools", "chat_program_plan", "chat_program_step", "chat_program_correct", "chat_program_final", "chat_program_policy", "context_reference_selection":
		return 100
	}
	return 0
}

func (s *Server) setLLMQueueHint(id int64, cfg M) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `UPDATE llm_recent_requests SET queue_key=$2 WHERE id=$1 AND outcome='pending' AND queue_key IS DISTINCT FROM $2`, id, telemetryConnectionID(cfg))
	return err
}

func (q *request) llmAdmissionAllowed(db store.DB, call AnalysisRequest, cfg M) (bool, error) {
	if !q.interactiveAnalysis(call) {
		paused, err := q.server.processingPausedOn(q.Context, db)
		if err != nil || paused {
			if paused {
				if w := workerSpan(q.Context); w != nil {
					w.mu.Lock()
					w.phase = "paused"
					w.mu.Unlock()
				}
			}
			return false, err
		}
	}
	if w := workerSpan(q.Context); w != nil {
		w.mu.Lock()
		if w.phase == "paused" {
			w.phase = "waiting_llm"
		}
		w.mu.Unlock()
	}
	var higher bool
	err := db.QueryRow(q.Context, `SELECT EXISTS(SELECT 1 FROM llm_recent_requests
        WHERE outcome='pending' AND (phase='waiting' OR ($1<100 AND priority>=100)) AND lease_until>clock_timestamp() AND priority>$1 AND queue_key=$2)
 OR ($1<100 AND EXISTS(SELECT 1 FROM llm_chat_priority WHERE connection_id=$2 AND blocked_until>clock_timestamp()))`,
		q.llmQueuePriority(call), telemetryConnectionID(cfg)).Scan(&higher)
	return !higher, err
}

// Internal document stages keep their selected model but yield to chat between
// requests. Try-lock polling avoids PostgreSQL's FIFO lock queue admitting an
// older background waiter before a later interactive question.
func (q *request) reserveFixedLLM(call AnalysisRequest, cfg M) (pgx.Tx, error) {
	restore := workerPhase(q.Context, "waiting_llm", telemetryConnectionID(cfg), workerSilenceLimit)
	defer restore()
	llmWaiting.Add(1)
	defer llmWaiting.Add(-1)
	waiting := false
	defer func() {
		if waiting {
			notifyLLMQueue(q.Context, false)
		}
	}()
	for {
		if err := q.Context.Err(); err != nil {
			return nil, err
		}
		workerProgress(q.Context)
		allowed, err := q.llmAdmissionAllowed(q.server.Pool, call, cfg)
		if err != nil {
			return nil, err
		}
		if allowed {
			tx, err := q.server.Pool.Begin(q.Context)
			if err != nil {
				return nil, err
			}
			base := llmConnectionLockBase(telemetryConnectionID(cfg))
			for slot := 0; slot < max(1, int(num(cfg, "max_parallel_requests"))); slot++ {
				var acquired bool
				err = tx.QueryRow(q.Context, "SELECT pg_try_advisory_xact_lock($1)", base+int64(slot)).Scan(&acquired)
				if err != nil {
					_ = tx.Rollback(context.Background())
					return nil, err
				}
				if !acquired {
					continue
				}
				allowed, err = q.llmAdmissionAllowed(tx, call, cfg)
				if err != nil {
					_ = tx.Rollback(context.Background())
					return nil, err
				}
				if allowed {
					if err = q.renewChatPriority(call, cfg); err != nil {
						_ = tx.Rollback(context.Background())
						return nil, err
					}
					return tx, nil
				}
				break
			}
			_ = tx.Rollback(context.Background())
		}
		if !waiting {
			waiting = true
			notifyLLMQueue(q.Context, true)
		}
		select {
		case <-q.Context.Done():
			return nil, q.Context.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}
