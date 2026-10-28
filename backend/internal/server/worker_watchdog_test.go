package server

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func watchdogTestJob(t *testing.T, s *Server, fn func(*request)) {
	t.Helper()
	policyJob(t, s, func(q *request) {
		defer func() {
			if e := recover(); e != nil {
				t.Fatalf("synthetic watchdog SQL: %v", e)
			}
		}()
		fn(q)
	})
}

func TestWorkerWatchdogRecoversAbandonedFinalizationAndMailQueue(t *testing.T) {
	s := testServer(t)
	run, step := workflowClaimTestRun(t, s)
	policySQL(t, s, "UPDATE wf_steps SET state='RUNNING',lease_token=$2,lease_until=now()+interval '30 minutes',updated_at=now()-interval '1 minute' WHERE id=$1", step, newID())
	watchdogTestJob(t, s, func(q *request) {
		if got := q.recoverWatchdogClaims(); got != 1 {
			t.Fatal("abandoned claim not recovered", got)
		}
		if !boolean(q.watchdogQueueSnapshot(), "runnable") {
			t.Fatal("ready recovered work hidden")
		}
	})
	if !New(s.Pool, s.Config, s.Version).processWorkflowStep(t.Context(), run) {
		t.Fatal("executor did not resume")
	}
	watchdogTestJob(t, s, func(q *request) {
		if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", run)["state"] != "COMPLETED" {
			t.Fatal("run did not finish")
		}
		ready := q.rows(eventClaimSQL(), false)
		if len(ready) != 1 || str(ready[0], "external_id") != "synthetic-following-mail" {
			t.Fatal("mail queue still blocked")
		}
		if num(q.wfOne("SELECT count(*) AS n FROM wf_history WHERE run_id=$1 AND node_id='step-1' AND kind='running'", run), "n") != 1 {
			t.Fatal("saved analysis repeated")
		}
	})
}
func TestWorkerWatchdogNeverReclaimsLockedActiveWork(t *testing.T) {
	s := testServer(t)
	run, step := workflowClaimTestRun(t, s)
	policySQL(t, s, "UPDATE wf_steps SET state='RUNNING',lease_token=$2,lease_until=now()-interval '1 second',updated_at=now()-interval '10 minutes' WHERE id=$1", step, newID())
	tx := must(s.Pool.Begin(t.Context()))
	defer tx.Rollback(context.Background())
	_, err := tx.Exec(t.Context(), "SELECT id FROM wf_runs WHERE id=$1 FOR UPDATE", run)
	check(err)
	_, err = tx.Exec(t.Context(), "SELECT id FROM wf_steps WHERE id=$1 FOR UPDATE", step)
	check(err)
	watchdogTestJob(t, s, func(q *request) {
		if q.recoverWatchdogClaims() != 0 {
			t.Fatal("active executor stolen")
		}
		if boolean(q.watchdogQueueSnapshot(), "runnable") {
			t.Fatal("locked execution misclassified as idle runnable work")
		}
	})
}
func TestWorkerWatchdogHonorsPauseAndUnknownExternalEffects(t *testing.T) {
	s := testServer(t)
	run, step := workflowClaimTestRun(t, s)
	policySQL(t, s, "UPDATE wf_steps SET state='RUNNING',lease_token=$2,lease_until=now()-interval '1 second',updated_at=now()-interval '1 minute' WHERE id=$1", step, newID())
	call(t, s, "PUT", "/api/v1/system/processing/pause", M{"paused": true}, 200)
	watchdogTestJob(t, s, func(q *request) {
		if q.recoverWatchdogClaims() != 0 {
			t.Fatal("background pause bypassed")
		}
		if boolean(q.watchdogQueueSnapshot(), "runnable") {
			t.Fatal("paused queue is runnable")
		}
	})
	policySQL(t, s, "UPDATE wf_runs SET object_type='chat' WHERE id=$1", run)
	watchdogTestJob(t, s, func(q *request) {
		if q.recoverWatchdogClaims() != 1 {
			t.Fatal("chat recovery incorrectly paused")
		}
	})
	call(t, s, "PUT", "/api/v1/system/processing/pause", M{"paused": false}, 200)
	policySQL(t, s, "UPDATE wf_steps SET state='WAITING_EFFECT',lease_until=now()-interval '1 hour',updated_at=now()-interval '1 hour' WHERE id=$1", step)
	watchdogTestJob(t, s, func(q *request) {
		if q.recoverWatchdogClaims() != 0 {
			t.Fatal("unknown external effect automatically replayed")
		}
		if q.wfOne("SELECT state FROM wf_steps WHERE id=$1", step)["state"] != "WAITING_EFFECT" {
			t.Fatal("external reconciliation lost")
		}
	})
}
func TestWorkerWatchdogCancelsUnresponsiveCallAndKeepsLongLLM(t *testing.T) {
	for _, productive := range []bool{false, true} {
		t.Run(map[bool]string{false: "stalled", true: "long-llm"}[productive], func(t *testing.T) {
			s := &Server{}
			entered := make(chan struct{})
			done := make(chan bool, 1)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			go func() {
				done <- s.runWorkerCall(ctx, "synthetic", func(c context.Context) bool {
					if productive {
						restore := workerPhase(c, "llm_running", "synthetic-provider", time.Hour)
						defer restore()
					}
					close(entered)
					<-c.Done()
					return false
				})
			}()
			<-entered
			_, restart := s.inspectWorkers(time.Now().Add(workerSilenceLimit + time.Second))
			if restart {
				t.Fatal("did not allow cooperative cancellation")
			}
			select {
			case <-done:
				if productive {
					t.Fatal("productive long LLM cancelled")
				}
			case <-time.After(100 * time.Millisecond):
				if !productive {
					t.Fatal("stalled worker not cancelled")
				}
			}
			if productive {
				cancel()
				<-done
			}
		})
	}
}
func TestWorkerWatchdogRequestsProcessRestartForNonCooperativeCall(t *testing.T) {
	s := &Server{}
	entered, release := make(chan struct{}), make(chan struct{})
	done := make(chan bool, 1)
	defer close(release)
	go func() {
		done <- s.runWorkerCall(t.Context(), "synthetic-stuck", func(context.Context) bool { close(entered); <-release; return false })
	}()
	<-entered
	now := time.Now().Add(workerSilenceLimit + time.Second)
	if _, fatal := s.inspectWorkers(now); fatal {
		t.Fatal("cancellation grace skipped")
	}
	s.watchdog.mu.Lock()
	span := s.watchdog.workers["synthetic-stuck"]
	s.watchdog.mu.Unlock()
	span.mu.Lock()
	span.progress = now.Add(workerCancelGrace)
	span.mu.Unlock()
	if _, fatal := s.inspectWorkers(now.Add(workerCancelGrace + time.Second)); !fatal {
		t.Fatal("noncooperative worker has no restart escalation")
	}
}
func TestWorkerWatchdogQueueIdleIsBoundedAndExpectedWaitIsHealthy(t *testing.T) {
	s := &Server{}
	s.watchdog.ready = true
	now := time.Now()
	for i := 0; i < 20; i++ {
		if wake, fatal := s.observeQueueWatchdog(now.Add(time.Duration(i)*time.Minute), "stable", true, true); wake || fatal {
			t.Fatal("expected wait triggers repair")
		}
	}
	s.observeQueueWatchdog(now.Add(time.Hour), "stable", true, false)
	for _, seconds := range []int{30, 40, 50} {
		wake, fatal := s.observeQueueWatchdog(now.Add(time.Hour+time.Duration(seconds)*time.Second), "stable", true, false)
		if !wake || fatal {
			t.Fatal("bounded queue wake-up missing", seconds)
		}
	}
	if _, fatal := s.observeQueueWatchdog(now.Add(time.Hour+60*time.Second), "stable", true, false); !fatal {
		t.Fatal("idle runnable queue never escalates")
	}
	if wake, fatal := s.observeQueueWatchdog(now.Add(2*time.Hour), "new-progress", true, false); wake || fatal {
		t.Fatal("progress did not reset suspicion")
	}
}
func TestWorkerWatchdogDoesNotCountSourceHeartbeatAsProgress(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_watch_source", "label": "Synthetic source", "source_type": "imap", "enabled": true, "settings": M{"host": "mail.example.test", "port": 993, "username": "synthetic@example.test"}, "credential": "synthetic-password"}, 201)
	old := time.Now().Add(-time.Minute)
	span := &workerWatchSpan{progress: old}
	ctx := context.WithValue(t.Context(), workerWatchKey{}, span)
	stop := s.sourceHeartbeat(ctx, "synthetic_watch_source", time.Hour)
	stop()
	if !span.progress.Equal(old) {
		t.Fatal("helper heartbeat hid missing import progress")
	}
}
func TestWorkerWatchdogIndependentPoolSurvivesWorkerPoolExhaustion(t *testing.T) {
	s := testServer(t)
	cfg := s.Pool.Config().Copy()
	cfg.MaxConns = 2
	cfg.MinConns = 0
	monitor := must(pgxpool.NewWithConfig(t.Context(), cfg))
	defer monitor.Close()
	held := []*pgxpool.Conn{}
	defer func() {
		for _, c := range held {
			c.Release()
		}
	}()
	for i := int32(0); i < s.Pool.Config().MaxConns; i++ {
		held = append(held, must(s.Pool.Acquire(t.Context())))
	}
	s.watchdog.instance = newID()
	s.workerWatchdogTick(t.Context(), monitor, time.Now())
	var state string
	check(monitor.QueryRow(t.Context(), "SELECT state FROM worker_watchdog_instances WHERE id=$1", s.watchdog.instance).Scan(&state))
	if state != "running" {
		t.Fatal("monitor blocked behind main pool", state)
	}
}
func TestWorkerWatchdogStatusDoesNotReportMissingHeartbeatHealthy(t *testing.T) {
	s := testServer(t)
	policySQL(t, s, "INSERT INTO worker_watchdog_instances(id,state,heartbeat_at) VALUES($1,'running',now()-interval '2 minutes')", newID())
	watchdogTestJob(t, s, func(q *request) {
		if q.workerWatchdogComponent()["status"] != "ERROR" {
			t.Fatal("dead worker appears healthy")
		}
	})
	policySQL(t, s, "INSERT INTO worker_watchdog_instances(id,state,workers) VALUES($1,'running','[{\"name\":\"synthetic\",\"phase\":\"idle\"}]')", newID())
	watchdogTestJob(t, s, func(q *request) {
		if q.workerWatchdogComponent()["status"] != "OK" {
			t.Fatal("dead predecessor hid healthy replacement")
		}
	})
}

func TestWorkerMainStatusUsesIndependentHeartbeat(t *testing.T) {
	s := testServer(t)
	watchdogTestJob(t, s, func(q *request) {
		q.component("worker-main", M{"label": "Фоновая обработка", "component_type": "worker", "status": "OK", "observed_at": time.Now().Add(-10 * time.Minute), "ttl_seconds": 180})
	})
	instance := newID()
	policySQL(t, s, `INSERT INTO worker_watchdog_instances(id,state,workers) VALUES($1,'running','[{"name":"maintenance","phase":"working"},{"name":"events-0","phase":"llm_running"}]')`, instance)
	read := func() M {
		t.Helper()
		status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
		var worker M
		for _, component := range workflowRecords(status["components"]) {
			if component["id"] == "worker-main" {
				if worker != nil {
					t.Fatal("duplicate background processing cards")
				}
				worker = component
			}
		}
		if worker == nil {
			t.Fatal("missing background processing card")
		}
		return worker
	}
	worker := read()
	if worker["status"] != "OK" || worker["expires_at"] != nil || time.Since(*timestamp(worker["observed_at"])) > time.Minute {
		t.Fatal("blocked maintenance hid a live worker", worker)
	}
	policySQL(t, s, "DELETE FROM component_statuses WHERE id='worker-main'")
	if read()["status"] != "OK" {
		t.Fatal("fresh installation requires a legacy maintenance heartbeat")
	}
	for _, tc := range []struct {
		state, want string
		age         time.Duration
	}{
		{"running", "BUSY", 30 * time.Second},
		{"running", "ERROR", 2 * time.Minute},
		{"restart_required", "ERROR", 0},
		{"stopped", "BUSY", 0},
	} {
		policySQL(t, s, "UPDATE worker_watchdog_instances SET state=$2,heartbeat_at=$3,state_since=now()-interval '2 minutes' WHERE id=$1", instance, tc.state, time.Now().Add(-tc.age))
		if worker := read(); worker["status"] != tc.want {
			t.Fatalf("missing or failed worker appears healthy: state=%s age=%v worker=%v", tc.state, tc.age, worker)
		}
	}
}

func TestWorkerWatchdogProviderIsolationAndIntentionalWait(t *testing.T) {
	now := time.Now()
	waiting := M{"phase": "waiting_llm", "connection_id": "synthetic-a"}
	other := M{"phase": "llm_running", "connection_id": "synthetic-b"}
	s := &Server{}
	if s.observeProviderWatchdog(now, []M{waiting, other}, map[string]bool{}) {
		t.Fatal("starvation grace skipped")
	}
	if !s.observeProviderWatchdog(now.Add(61*time.Second), []M{waiting, other}, map[string]bool{}) {
		t.Fatal("different provider hid an idle slot")
	}
	for _, tc := range []struct {
		name    string
		workers []M
		running map[string]bool
	}{
		{"same-provider", []M{waiting, {"phase": "llm_running", "connection_id": "synthetic-a"}}, map[string]bool{}},
		{"api-request", []M{waiting}, map[string]bool{"synthetic-a": true}},
		{"paused", []M{{"phase": "paused", "connection_id": "synthetic-a"}}, map[string]bool{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &Server{}
			for _, elapsed := range []time.Duration{0, time.Hour} {
				if s.observeProviderWatchdog(now.Add(elapsed), tc.workers, tc.running) {
					t.Fatal("intentional wait restarted worker")
				}
			}
		})
	}
	// A running request resets the old suspicion; a later wait gets a new grace.
	s.observeProviderWatchdog(now.Add(62*time.Second), []M{waiting}, map[string]bool{"synthetic-a": true})
	if s.observeProviderWatchdog(now.Add(2*time.Minute), []M{waiting}, map[string]bool{}) {
		t.Fatal("old idle interval survived real execution")
	}
}

func TestWorkerWatchdogPanicEscalationAndRestartLatch(t *testing.T) {
	s := &Server{}
	for range 3 {
		s.runWorkerCall(t.Context(), "synthetic", func(context.Context) bool { panic("synthetic failure") })
	}
	if s.watchdog.fatalReason != "worker_repeated_panic" || s.watchdog.panics != 3 {
		t.Fatal("repeated panic left worker apparently healthy")
	}
	s.reportWorkerHeartbeat(time.Now(), "running", "")
	if s.watchdog.fatalReason != "worker_repeated_panic" {
		t.Fatal("heartbeat masked restart request")
	}
	s = &Server{}
	s.runWorkerCall(t.Context(), "synthetic", func(context.Context) bool { panic("synthetic failure") })
	s.runWorkerCall(t.Context(), "synthetic", func(context.Context) bool { return false })
	s.runWorkerCall(t.Context(), "synthetic", func(context.Context) bool { panic("synthetic failure") })
	if s.watchdog.fatalReason != "" {
		t.Fatal("recovered loop retained consecutive panic streak")
	}
}
