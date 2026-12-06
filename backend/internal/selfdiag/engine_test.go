package selfdiag

import (
	"context"
	"encoding/json"
	"errors"
	support "github.com/mumg/ai_secretary/windows/diagnostics"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeAudit struct {
	mu      sync.Mutex
	fail    bool
	records []string
}

func (a *fakeAudit) Append(event string, value any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.fail {
		return errors.New("synthetic private audit detail")
	}
	b, _ := json.Marshal(value)
	a.records = append(a.records, event+string(b))
	return nil
}

type fakeHost struct {
	catalog Catalog
	check   func(context.Context, Definition) Observation
	logs    func(string, int) (LogPage, error)
}

func (h *fakeHost) Catalog(context.Context) (Catalog, error) { return h.catalog, nil }
func (h *fakeHost) Check(ctx context.Context, d Definition) Observation {
	if h.check != nil {
		return h.check(ctx, d)
	}
	return Observation{Status: "ok", Reason: "observed", Metrics: map[string]int64{"count": 1}}
}
func (h *fakeHost) Logs(_ context.Context, role string, page int) (LogPage, error) {
	if h.logs != nil {
		return h.logs(role, page)
	}
	return LogPage{Role: role, Entries: []support.LogEntry{}, Metrics: map[string]int64{"withheld": 3}}, nil
}
func fakeDefinition(id, kind string) Definition {
	return Definition{ID: id, Version: 1, Kind: kind, Metrics: map[string]Metric{"count": {Type: "integer", Unit: "count"}}, Supported: true, Available: true, Reason: "available", TimeoutSeconds: 2, MaxCalls: 20}
}
func fixtureEngine(t *testing.T, h *fakeHost) (*Engine, *fakeAudit) {
	t.Helper()
	a := &fakeAudit{}
	e := New(Options{Host: func(string) Host { return h }, Allowed: func(owner string) bool { return owner != "denied" }, Audit: a})
	t.Cleanup(func() { e.Revoke("owner"); e.Revoke("other") })
	return e, a
}
func await(t *testing.T, e *Engine, owner string, r Reply) Reply {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for r.State == "queued" || r.State == "running" {
		select {
		case <-deadline:
			t.Fatal("diagnostic job did not finish")
		case <-time.After(time.Millisecond):
			r = e.Execute(context.Background(), owner, "", Request{Action: "poll", JobID: r.JobID})
		}
	}
	return r
}
func TestDiagnosticStrictInputs(t *testing.T) {
	for _, raw := range []string{`{"action":"check","check_id":"database","sql":"SELECT secret"}`, `{"action":"snapshot","url":"https://example.invalid"}`, `{"action":"logs","role":"../private"}`, `{"action":"poll","job_id":"SQL"}`, `{"action":"check","check_id":"database","target":1}`, `{"action":"capabilities","job_id":"00000000-0000-0000-0000-000000000000"}`, `{"action":"snapshot","check_ids":null}`, `{"action":"check","check_id":"database","target":1.5}`, `{"action":"compare","baseline_id":"x"}`, `{"action":"snapshot"} {}`} {
		if _, err := Parse([]byte(raw)); err == nil {
			t.Errorf("accepted invalid input: %s", raw)
		}
	}
}
func TestDiagnosticDiscoveryPaginationAndPermission(t *testing.T) {
	h := &fakeHost{catalog: Catalog{Revision: 1, Checks: []Definition{}}}
	for _, id := range strings.Fields("a b c d e f g h i j k l m n o p q r s t u") {
		h.catalog.Checks = append(h.catalog.Checks, fakeDefinition(id, "passive"))
	}
	e, _ := fixtureEngine(t, h)
	first := e.Execute(context.Background(), "owner", "", Request{Action: "capabilities"})
	if first.Status != "ok" || len(first.Catalog.Checks) != 20 || first.NextCursor == "" {
		t.Fatal(first)
	}
	if got := e.Execute(context.Background(), "other", "", Request{Action: "capabilities", Cursor: first.NextCursor}); got.Status != "permission_denied" {
		t.Fatal(got)
	}
	next := e.Execute(context.Background(), "owner", "", Request{Action: "capabilities", Cursor: first.NextCursor})
	if len(next.Catalog.Checks) != 1 || next.NextCursor != "" {
		t.Fatal(next)
	}
	if got := e.Execute(context.Background(), "denied", "", Request{Action: "snapshot"}); got.Status != "permission_denied" {
		t.Fatal(got)
	}
	h.catalog.Revision++
	if got := e.Execute(context.Background(), "owner", "", Request{Action: "capabilities", Cursor: first.NextCursor}); got.Reason != "catalog_revision_changed" {
		t.Fatal(got)
	}
}
func TestDiagnosticPassiveSnapshotIdempotenceAndBusy(t *testing.T) {
	var probes, calls atomic.Int64
	h := &fakeHost{catalog: Catalog{Revision: 1, Checks: []Definition{fakeDefinition("database", "passive"), fakeDefinition("llm_probe", "probe")}}}
	h.check = func(_ context.Context, d Definition) Observation {
		calls.Add(1)
		if d.Kind == "probe" {
			probes.Add(1)
		}
		return Observation{Status: "ok", Reason: "observed", Metrics: map[string]int64{"count": 2}}
	}
	e, _ := fixtureEngine(t, h)
	r := Request{Action: "snapshot", CheckIDs: []string{"database"}}
	first := e.Execute(context.Background(), "owner", "step", r)
	repeated := e.Execute(context.Background(), "owner", "step", r)
	if first.JobID != repeated.JobID {
		t.Fatal("duplicate job")
	}
	done := await(t, e, "owner", first)
	if calls.Load() != 1 || probes.Load() != 0 || done.Snapshot == nil || done.Snapshot.CoverageComplete {
		t.Fatal(done, calls.Load())
	}
	if got := e.Execute(context.Background(), "owner", "step", Request{Action: "snapshot", CheckIDs: []string{"llm_probe"}}); got.Status != "invalid_request" {
		t.Fatal(got)
	}
	if got := e.Execute(context.Background(), "other", "", r); got.Reason != "diagnostic_busy" {
		t.Fatal(got)
	}
	if got := e.Execute(context.Background(), "other", "", Request{Action: "poll", JobID: first.JobID}); got.Status != "permission_denied" {
		t.Fatal(got)
	}
}
func TestDiagnosticAddressedRevisionBudgetAndCompare(t *testing.T) {
	d := fakeDefinition("plugin_check", "passive")
	d.Target = 1
	h := &fakeHost{catalog: Catalog{Revision: 7, Placement: "synthetic_server", Checks: []Definition{fakeDefinition("database", "passive"), d}}}
	var count atomic.Int64
	count.Store(5)
	h.check = func(context.Context, Definition) Observation {
		return Observation{Status: "ok", Reason: "observed", Metrics: map[string]int64{"count": count.Load()}}
	}
	e, _ := fixtureEngine(t, h)
	if got := e.Execute(context.Background(), "owner", "", Request{Action: "check", CheckID: "plugin_check", Target: 1, CatalogRevision: 6}); got.Reason != "catalog_revision_changed" {
		t.Fatal(got)
	}
	first := await(t, e, "owner", e.Execute(context.Background(), "owner", "a", Request{Action: "snapshot", CheckIDs: []string{"database"}}))
	count.Store(2)
	other := await(t, e, "owner", e.Execute(context.Background(), "owner", "b", Request{Action: "compare", BaselineID: first.Snapshot.ID}))
	if other.Comparison == nil || other.Comparison.Deltas[0].Change != -3 || other.Comparison.Interpretation != "counter_changes_do_not_prove_recovery" {
		t.Fatal(other)
	}
	if got := e.Execute(context.Background(), "other", "", Request{Action: "compare", BaselineID: first.Snapshot.ID}); got.Reason != "diagnostic_busy" && got.Status != "permission_denied" {
		t.Fatal(got)
	}
	e.options.Limits.Checks = 2
	if got := e.Execute(context.Background(), "owner", "c", Request{Action: "snapshot", CheckIDs: []string{"database"}}); got.Reason != "check_budget_exhausted" {
		t.Fatal(got)
	}
}
func TestDiagnosticAuditAndProjectionFailClosed(t *testing.T) {
	h := &fakeHost{catalog: Catalog{Revision: 1, Checks: []Definition{fakeDefinition("database", "passive")}}, check: func(context.Context, Definition) Observation {
		return Observation{Status: "ok", Reason: "SYNTHETIC_PRIVATE_REASON", Metrics: map[string]int64{"private_metric": 42}}
	}}
	e, a := fixtureEngine(t, h)
	a.fail = true
	if got := e.Execute(context.Background(), "owner", "", Request{Action: "snapshot", CheckIDs: []string{"database"}}); got.Reason != "audit_unavailable" {
		t.Fatal(got)
	}
	a.fail = false
	done := await(t, e, "owner", e.Execute(context.Background(), "owner", "a", Request{Action: "snapshot", CheckIDs: []string{"database"}}))
	raw, _ := json.Marshal(done)
	if strings.Contains(string(raw), "SYNTHETIC_PRIVATE") || strings.Contains(string(raw), "private_metric") || done.Snapshot.Checks[0].Reason != "invalid_projection" {
		t.Fatal(string(raw))
	}
	if strings.Contains(strings.Join(a.records, ""), "SYNTHETIC_PRIVATE") {
		t.Fatal("private data in audit")
	}
}
func TestDiagnosticParallelCancellationTimeoutAndRevocation(t *testing.T) {
	var active, maxActive atomic.Int64
	start := make(chan struct{}, 8)
	h := &fakeHost{catalog: Catalog{Revision: 1, Checks: []Definition{fakeDefinition("a", "passive"), fakeDefinition("b", "passive"), fakeDefinition("c", "passive")}}}
	h.check = func(ctx context.Context, d Definition) Observation {
		n := active.Add(1)
		defer active.Add(-1)
		for old := maxActive.Load(); n > old; old = maxActive.Load() {
			if maxActive.CompareAndSwap(old, n) {
				break
			}
		}
		start <- struct{}{}
		<-ctx.Done()
		return Observation{Status: "unavailable", Reason: "deadline"}
	}
	e, _ := fixtureEngine(t, h)
	first := e.Execute(context.Background(), "owner", "a", Request{Action: "snapshot", CheckIDs: []string{"a", "b", "c"}})
	<-start
	<-start
	got := e.Execute(context.Background(), "owner", "", Request{Action: "cancel", JobID: first.JobID})
	if got.State != "cancelled" {
		t.Fatal(got)
	}
	if maxActive.Load() > 2 {
		t.Fatal("parallel budget exceeded")
	}
	e.Revoke("owner")
	if got := e.Execute(context.Background(), "owner", "", Request{Action: "poll", JobID: first.JobID}); got.Reason != "job_expired" {
		t.Fatal(got)
	}
	timed := New(Options{Host: func(string) Host { return h }, Allowed: func(string) bool { return true }, Audit: &fakeAudit{}, Limits: Limits{SessionSeconds: 1}})
	defer timed.Revoke("owner")
	done := await(t, timed, "owner", timed.Execute(context.Background(), "owner", "a", Request{Action: "snapshot", CheckIDs: []string{"a"}}))
	if done.State != "timed_out" && done.State != "cancelled" {
		t.Fatal(done)
	}
}
func TestDiagnosticDependenciesAndEightStatuses(t *testing.T) {
	for _, status := range []string{"ok", "warning", "failed", "unavailable", "unsupported", "permission_denied", "denied", "invalid_request"} {
		t.Run(status, func(t *testing.T) {
			dep := fakeDefinition("queues", "passive")
			dep.Dependencies = []string{"database"}
			var calls atomic.Int64
			h := &fakeHost{catalog: Catalog{Revision: 1, Checks: []Definition{fakeDefinition("database", "passive"), dep}}, check: func(_ context.Context, d Definition) Observation {
				calls.Add(1)
				return Observation{Status: status, Reason: "observed", Metrics: map[string]int64{"count": 0}}
			}}
			e, _ := fixtureEngine(t, h)
			done := await(t, e, "owner", e.Execute(context.Background(), "owner", "", Request{Action: "snapshot", CheckIDs: []string{"queues"}}))
			if done.Snapshot.Checks[0].Status != status {
				t.Fatal(done)
			}
			if status != "ok" {
				if calls.Load() != 1 || done.Snapshot.Checks[1].Reason != "dependency_unavailable" || done.Snapshot.Checks[1].Metrics != nil {
					t.Fatal(done)
				}
			}
		})
	}
}
func TestDiagnosticExpiryAndInstructions(t *testing.T) {
	now := time.Now()
	h := &fakeHost{catalog: Catalog{Revision: 1, Checks: []Definition{fakeDefinition("database", "passive")}}}
	e, _ := fixtureEngine(t, h)
	e.options.Now = func() time.Time { return now }
	done := await(t, e, "owner", e.Execute(context.Background(), "owner", "", Request{Action: "snapshot", CheckIDs: []string{"database"}}))
	e.mu.Lock()
	now = now.Add(16 * time.Minute)
	e.mu.Unlock()
	if got := e.Execute(context.Background(), "owner", "", Request{Action: "poll", JobID: done.JobID}); got.Reason != "job_expired" {
		t.Fatal(got)
	}
	source, err := os.ReadFile("../../../tools/support/prompts/self-diagnosis.ru.md")
	if err != nil || string(source) != Instructions {
		t.Fatal("embedded diagnostic instruction differs from its canonical source")
	}
}

func TestDiagnosticCacheExpiresAndRevokesWithoutReading(t *testing.T) {
	h := &fakeHost{catalog: Catalog{Revision: 1, Checks: []Definition{fakeDefinition("database", "passive")}}}
	var allowed atomic.Bool
	allowed.Store(true)
	e := New(Options{Host: func(string) Host { return h }, Allowed: func(string) bool { return allowed.Load() }, Audit: &fakeAudit{}})
	defer e.Close()
	done := await(t, e, "owner", e.Execute(context.Background(), "owner", "", Request{Action: "snapshot", CheckIDs: []string{"database"}}))
	if done.Snapshot == nil {
		t.Fatal(done)
	}
	allowed.Store(false)
	deadline := time.After(time.Second)
	for {
		e.mu.Lock()
		count := len(e.snapshots) + len(e.jobs)
		e.mu.Unlock()
		if count == 0 {
			break
		}
		select {
		case <-deadline:
			t.Fatal("revoked completed results remain cached")
		case <-time.After(10 * time.Millisecond):
		}
	}
	allowed.Store(true)
	expiring := New(Options{Host: func(string) Host { return h }, Allowed: func(string) bool { return true }, Audit: &fakeAudit{}, Limits: Limits{RetentionSeconds: 1}})
	defer expiring.Close()
	first := await(t, expiring, "owner", expiring.Execute(context.Background(), "owner", "", Request{Action: "snapshot", CheckIDs: []string{"database"}}))
	if first.Snapshot == nil {
		t.Fatal(first)
	}
	// The second job expires later than the first session cleanup timer.
	time.Sleep(250 * time.Millisecond)
	second := await(t, expiring, "owner", expiring.Execute(context.Background(), "owner", "second", Request{Action: "snapshot", CheckIDs: []string{"database"}}))
	if second.Snapshot == nil {
		t.Fatal(second)
	}
	deadline = time.After(2 * time.Second)
	for {
		expiring.mu.Lock()
		count := len(expiring.snapshots) + len(expiring.jobs)
		expiring.mu.Unlock()
		if count == 0 {
			break
		}
		select {
		case <-deadline:
			t.Fatal("late snapshots outlived their retention without another request")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestDiagnosticMissingMetricsCannotBecomeHealthy(t *testing.T) {
	h := &fakeHost{catalog: Catalog{Revision: 1, Checks: []Definition{fakeDefinition("database", "passive")}}, check: func(context.Context, Definition) Observation { return Observation{Status: "ok", Reason: "observed"} }}
	e, _ := fixtureEngine(t, h)
	done := await(t, e, "owner", e.Execute(context.Background(), "owner", "", Request{Action: "snapshot", CheckIDs: []string{"database"}}))
	if done.Status != "warning" || done.Snapshot.Checks[0].Status != "unavailable" || done.Snapshot.Checks[0].Reason != "no_observations" || done.Snapshot.Checks[0].Metrics != nil {
		t.Fatal("missing observations were reported healthy", done)
	}
}

func TestDiagnosticIdentifiersAreOpaqueUUIDs(t *testing.T) {
	for i := 0; i < 32; i++ {
		id := opaque()
		if !isID(id) || id[14] != '4' || !strings.ContainsRune("89ab", rune(id[19])) {
			t.Fatal("invalid diagnostic UUID", id)
		}
	}
}

func TestDiagnosticCheckDeadlineIncludesWaitingForSlot(t *testing.T) {
	var calls atomic.Int64
	defs := []Definition{fakeDefinition("a", "passive"), fakeDefinition("b", "passive"), fakeDefinition("c", "passive")}
	for i := range defs {
		defs[i].TimeoutSeconds = 1
	}
	h := &fakeHost{catalog: Catalog{Revision: 1, Checks: defs}, check: func(ctx context.Context, _ Definition) Observation {
		calls.Add(1)
		<-ctx.Done()
		return Observation{Status: "unavailable", Reason: "deadline"}
	}}
	e, _ := fixtureEngine(t, h)
	start := time.Now()
	done := await(t, e, "owner", e.Execute(context.Background(), "owner", "", Request{Action: "snapshot", CheckIDs: []string{"a", "b", "c"}}))
	if elapsed := time.Since(start); elapsed > 1800*time.Millisecond {
		t.Fatal("slot wait was outside the advertised deadline", elapsed)
	}
	if done.Snapshot == nil {
		t.Fatal(done)
	}
	for _, o := range done.Snapshot.Checks {
		if o.Reason != "deadline" {
			t.Fatal(o)
		}
	}
}

func TestDiagnosticCallerCancellationStopsProbe(t *testing.T) {
	started, stopped := make(chan struct{}), make(chan struct{})
	host := &fakeHost{catalog: Catalog{Revision: 1, Checks: []Definition{fakeDefinition("database", "passive")}}}
	host.check = func(ctx context.Context, _ Definition) Observation {
		close(started)
		<-ctx.Done()
		close(stopped)
		return Observation{}
	}
	engine, _ := fixtureEngine(t, host)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	result := make(chan Reply, 1)
	go func() {
		result <- engine.ExecuteAndWait(ctx, "owner", "check", Request{Action: "check", CheckID: "database"})
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("probe did not start")
	}
	stop()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("probe survived stop")
	}
	select {
	case reply := <-result:
		if reply.JobID != "" || reply.Reason != "cancelled" {
			t.Fatal(reply)
		}
	case <-time.After(time.Second):
		t.Fatal("caller still waiting")
	}
}

func TestStableCheckIDSurvivesReordering(t *testing.T) {
	target := fakeDefinition("plugin_check", "passive")
	target.StableID, target.Target = "plugin_abc123", 1
	h := &fakeHost{catalog: Catalog{Revision: 1, Checks: []Definition{target}}}
	e, _ := fixtureEngine(t, h)
	ctx := context.Background()
	c := e.ExecuteAndWait(ctx, "owner", "", Request{Action: "capabilities"})
	if c.Catalog == nil || c.Catalog.Checks[0].ID != target.StableID || c.Catalog.Checks[0].Target != 0 {
		t.Fatal(c)
	}
	h.catalog.Checks[0].Target = 3
	h.catalog.Revision++
	req, err := Parse([]byte(`{"action":"check","check_id":"plugin_abc123"}`))
	if err != nil {
		t.Fatal(err)
	}
	got := e.ExecuteAndWait(ctx, "owner", "", req)
	if got.Snapshot == nil || got.Snapshot.Checks[0].ID != target.StableID || got.Snapshot.Checks[0].Status != "ok" {
		t.Fatal(got)
	}
	h.catalog.Checks = nil
	if r := e.ExecuteAndWait(ctx, "owner", "", req); r.Reason != "unknown_check" {
		t.Fatal(r)
	}
}
