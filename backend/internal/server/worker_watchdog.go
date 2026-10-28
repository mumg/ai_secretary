package server

import (
	"context"
	"log/slog"
	"sort"
	"sync"
	"time"
)

const workerWatchdogInterval = 5 * time.Second
const workerSilenceLimit = 5 * time.Minute
const workerCancelGrace = 15 * time.Second

type WorkerHeartbeat struct {
	Instance string    `json:"instance"`
	Time     time.Time `json:"time"`
	State    string    `json:"state"`
	Reason   string    `json:"reason,omitempty"`
}
type workerWatchKey struct{}
type workerWatchSpan struct {
	mu                                     sync.Mutex
	name, phase, connection                string
	started, progress, activity, cancelled time.Time
	budget                                 time.Duration
	cancel                                 context.CancelFunc
}
type workerWatchState struct {
	fatalReason                           string
	panicStreak                           map[string]int
	providerIdle                          map[string]time.Time
	ready                                 bool
	idleWakes                             int
	parentRestart                         int
	mu                                    sync.Mutex
	instance                              string
	workers                               map[string]*workerWatchSpan
	reporter                              func(WorkerHeartbeat)
	state, reason                         string
	cancelled, recovered, wakeups, panics int64
	lastQueueProgress                     time.Time
	queueSignature                        string
	idleSince, lastWake                   time.Time
}

func (s *Server) SetWorkerParentRestarted(restarted bool) {
	s.watchdog.mu.Lock()
	defer s.watchdog.mu.Unlock()
	if restarted {
		s.watchdog.parentRestart = 1
	}
}

func (s *Server) SetWorkerHeartbeatReporter(reporter func(WorkerHeartbeat)) {
	s.watchdog.mu.Lock()
	defer s.watchdog.mu.Unlock()
	s.watchdog.reporter = reporter
}
func workerSpan(ctx context.Context) *workerWatchSpan {
	v, _ := ctx.Value(workerWatchKey{}).(*workerWatchSpan)
	return v
}
func workerProgress(ctx context.Context) {
	if w := workerSpan(ctx); w != nil {
		w.mu.Lock()
		w.progress = time.Now()
		w.activity = w.progress
		w.mu.Unlock()
	}
}
func workerPhase(ctx context.Context, phase, connection string, budget time.Duration) func() {
	w := workerSpan(ctx)
	if w == nil {
		return func() {}
	}
	w.mu.Lock()
	oldPhase, oldConnection, oldBudget := w.phase, w.connection, w.budget
	if connection == "" && (phase == "llm_running" || phase == "waiting_llm") {
		connection = "default"
	}
	w.phase, w.connection, w.budget = phase, connection, budget
	w.progress = time.Now()
	w.activity = w.progress
	w.mu.Unlock()
	return func() {
		w.mu.Lock()
		w.phase, w.connection, w.budget = oldPhase, oldConnection, oldBudget
		w.progress = time.Now()
		w.activity = w.progress
		w.mu.Unlock()
	}
}
func (s *Server) runWorkerCall(ctx context.Context, name string, fn func(context.Context) bool) (worked bool) {
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	now := time.Now()
	span := &workerWatchSpan{name: name, phase: "working", started: now, progress: now, activity: now, budget: workerSilenceLimit, cancel: cancel}
	if name == "sources" {
		span.budget = 10 * time.Minute
	}
	s.watchdog.mu.Lock()
	if s.watchdog.workers == nil {
		s.watchdog.workers = map[string]*workerWatchSpan{}
	}
	s.watchdog.workers[name] = span
	s.watchdog.mu.Unlock()
	defer func() {
		panicked := false
		if cause := recover(); cause != nil {
			panicked = true
			s.watchdog.mu.Lock()
			s.watchdog.panics++
			if s.watchdog.panicStreak == nil {
				s.watchdog.panicStreak = map[string]int{}
			}
			s.watchdog.panicStreak[name]++
			if s.watchdog.panicStreak[name] >= 3 {
				s.watchdog.state = "restart_required"
				s.watchdog.reason = "worker_repeated_panic"
				s.watchdog.fatalReason = "worker_repeated_panic"
			}
			s.watchdog.mu.Unlock()
			slog.Error("worker loop panicked; retry scheduled", "worker", name)
		}
		span.mu.Lock()
		wasCancelled := !span.cancelled.IsZero()
		span.phase = "idle"
		if panicked {
			span.phase = "faulted"
		}
		span.connection = ""
		span.progress = time.Now()
		span.activity = span.progress
		span.mu.Unlock()
		if !panicked {
			s.watchdog.mu.Lock()
			delete(s.watchdog.panicStreak, name)
			s.watchdog.mu.Unlock()
		}
		if wasCancelled {
			s.watchdog.mu.Lock()
			s.watchdog.recovered++
			s.watchdog.mu.Unlock()
		}
	}()
	return fn(context.WithValue(child, workerWatchKey{}, span))
}

// Inspect local goroutines independently of their database pool. Activity is
// meaningful progress/checkpoints, not a heartbeat issued by a helper goroutine.
func (s *Server) inspectWorkers(now time.Time) ([]M, bool) {
	s.watchdog.mu.Lock()
	spans := make([]*workerWatchSpan, 0, len(s.watchdog.workers))
	for _, w := range s.watchdog.workers {
		spans = append(spans, w)
	}
	s.watchdog.mu.Unlock()
	rows := []M{}
	restart := false
	for _, w := range spans {
		w.mu.Lock()
		if w.phase != "idle" && w.phase != "faulted" && !w.cancelled.IsZero() {
			if now.Round(0).Sub(w.cancelled.Round(0)) > workerCancelGrace {
				restart = true
			}
		} else if w.phase != "idle" && w.phase != "faulted" && now.Round(0).Sub(w.progress.Round(0)) > w.budget {
			if w.cancelled.IsZero() {
				w.cancelled = now
				w.cancel()
				s.watchdog.mu.Lock()
				s.watchdog.cancelled++
				s.watchdog.mu.Unlock()
				slog.Warn("watchdog cancelled unresponsive worker", "worker", w.name)
			}
		}
		state := w.phase
		if !w.cancelled.IsZero() && w.phase != "idle" {
			state = "cancelling"
		}
		rows = append(rows, M{"name": w.name, "phase": state, "connection_id": w.connection, "progress_age_seconds": max(0, now.Round(0).Sub(w.progress.Round(0)).Seconds())})
		w.mu.Unlock()
	}
	sort.Slice(rows, func(i, j int) bool { return str(rows[i], "name") < str(rows[j], "name") })
	return rows, restart
}
