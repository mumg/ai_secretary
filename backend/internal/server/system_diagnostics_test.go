package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mumg/ai_secretary/backend/internal/config"
	"github.com/mumg/ai_secretary/backend/internal/selfdiag"
	"github.com/mumg/ai_secretary/backend/internal/store"
	support "github.com/mumg/ai_secretary/windows/diagnostics"
)

func diagnosticTestServer(t *testing.T) *Server {
	t.Helper()
	s := testServer(t)
	s.Config.DataDir = must(filepath.EvalSymlinks(t.TempDir()))
	t.Cleanup(s.CloseSystemDiagnostics)
	return s
}
func diagnosticAwait(t *testing.T, s *Server, owner string, r selfdiag.Reply) selfdiag.Reply {
	t.Helper()
	deadline := time.After(8 * time.Second)
	for r.State == "queued" || r.State == "running" {
		select {
		case <-deadline:
			t.Fatal("diagnostic job stalled")
		case <-time.After(time.Millisecond * 10):
			r = s.systemDiagnosticEngine().Execute(context.Background(), owner, "", selfdiag.Request{Action: "poll", JobID: r.JobID})
		}
	}
	return r
}
func TestSystemDiagnosticsCatalogWorkflowAndStrictSchema(t *testing.T) {
	s := diagnosticTestServer(t)
	component := systemDiagnosticComponent()
	schema := obj(component, "parameters_schema")
	for _, args := range []M{{"action": "capabilities"}, {"action": "snapshot", "check_ids": []string{"database"}}, {"action": "check", "check_id": "parser"}, {"action": "logs", "role": "worker"}} {
		if !workflowValidateSchema(schema, args) {
			t.Fatal("valid arguments refused", args)
		}
	}
	for _, args := range []M{{"action": "poll", "job_id": newID()}, {"action": "cancel", "job_id": newID()}, {"action": "snapshot", "url": "https://synthetic.invalid"}, {"action": "check", "check_id": "database", "sql": "SELECT secret"}, {"action": "logs", "role": "../../private"}, {"action": "snapshot", "check_ids": []string{"llm_probe"}, "apply": true}} {
		if workflowValidateSchema(schema, args) {
			t.Fatal("unsafe arguments accepted", args)
		}
	}
	var pending selfdiag.Reply
	policyJob(t, s, func(q *request) {
		found := q.searchTools("самодиагностика почему не работает Confluence", 12)
		contains := false
		for _, item := range workflowRecords(found["items"]) {
			if item["id"] == "core.system.diagnose" {
				contains = true
			}
		}
		if !contains {
			t.Error("not discoverable")
		}
		q.r = httptest.NewRequest("POST", "/api/v1/chat/requests", nil)
		q.grantSystemDiagnostics("chat:synthetic-diagnostic-chat")
		env := M{"context": M{}}
		run := M{"id": newID(), "object_id": "synthetic-diagnostic-chat", "object_type": "chat", "mode": "live"}
		step := M{"id": newID()}
		node := workflowNode{Type: "core.system.diagnose", Parameters: M{"action": "snapshot", "check_ids": []string{"database", "queues"}}}
		state, ports := q.workflowExecuteNodeBody(node, env, step, run)
		if state != "COMPLETED" || len(ports) != 1 {
			t.Fatal(state, ports)
		}
		pending = obj(env, "context")["tool_result"].(selfdiag.Reply)
	})
	done := pending
	if done.State != "completed" || done.JobID != "" || done.RetryAfterMS != 0 {
		t.Fatal("expected final tool result", done)
	}
	if done.Snapshot == nil || len(done.Snapshot.Checks) != 2 {
		t.Fatal(done)
	}
	for _, o := range done.Snapshot.Checks {
		if o.Status != "ok" {
			t.Fatal(o)
		}
	}
}
func TestSystemDiagnosticsPermissionRevocationAndReadOnly(t *testing.T) {
	s := diagnosticTestServer(t)
	var allowed atomic.Bool
	allowed.Store(false)
	s.SystemDiagnosticAccess = func(*http.Request) (string, bool) { return "synthetic-project-reader", allowed.Load() }
	s.SystemDiagnosticAllowed = func(string) bool { return allowed.Load() }
	call(t, s, "POST", "/api/v1/admin/system/diagnostics", M{"action": "capabilities"}, 403)
	policyJob(t, s, func(q *request) {
		q.r = httptest.NewRequest("POST", "/api/v1/chat/requests", nil)
		q.grantSystemDiagnostics("chat:unprivileged")
	})
	if s.systemDiagnosticAllowed("chat:unprivileged") {
		t.Fatal("project access granted system diagnostics")
	}
	allowed.Store(true)
	call(t, s, "POST", "/api/v1/admin/system/diagnostics", M{"action": "capabilities"}, 200)
	pending := s.systemDiagnosticEngine().Execute(context.Background(), "admin:synthetic-project-reader", "a", selfdiag.Request{Action: "snapshot", CheckIDs: []string{"database"}})
	done := diagnosticAwait(t, s, "admin:synthetic-project-reader", pending)
	if done.Snapshot == nil {
		t.Fatal(done)
	}
	allowed.Store(false)
	if r := s.systemDiagnosticEngine().Execute(context.Background(), "admin:synthetic-project-reader", "", selfdiag.Request{Action: "poll", JobID: done.JobID}); r.Status != "permission_denied" {
		t.Fatal(r)
	}
	host := s.newSystemDiagnosticHost()
	if err := host.read(context.Background(), func(q *request) error {
		_, err := q.db.Exec(q.Context, "CREATE TABLE forbidden_diagnostic_write(id int)")
		if err == nil {
			t.Error("diagnostic SQL can write")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
func TestSystemDiagnosticsDoesNotMutateQueuesOrLeakUserContent(t *testing.T) {
	s := diagnosticTestServer(t)
	const private = "SYNTHETIC_PRIVATE_DOCUMENT synthetic-person@example.invalid"
	queueToolSource(t, s, "synthetic-diagnostic-source")
	policyJob(t, s, func(q *request) {
		row := queueToolEvent(q, "synthetic-diagnostic-event", "PENDING", "synthetic-diagnostic-source", "synthetic-thread")
		q.exec("UPDATE communication_events SET body=$2,subject=$2,analysis_error=$2 WHERE id=$1", row["id"], private)
		settings := q.settings()
		worker := obj(settings, "worker")
		worker["processing_paused"] = true
		q.exec("INSERT INTO system_settings(id,payload) VALUES(1,$1) ON CONFLICT(id) DO UPDATE SET payload=EXCLUDED.payload", workflowJSON(settings))
	})
	before := policyCount(t, s, "communication_events")
	pending := s.DiagnoseLocal(context.Background(), "snapshot", selfdiag.Request{Action: "snapshot"})
	done := diagnosticAwait(t, s, "local_executor", pending)
	if done.Snapshot == nil || len(done.Snapshot.Checks) > 8 {
		t.Fatal(done)
	}
	if policyCount(t, s, "communication_events") != before {
		t.Fatal("diagnosis mutated imported data")
	}
	found := false
	for _, f := range done.Snapshot.Findings {
		if f.RuleID == "processing_paused" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing deterministic pause finding")
	}
	raw, _ := json.Marshal(done)
	if strings.Contains(string(raw), private) || strings.Contains(string(raw), "synthetic-thread") {
		t.Fatal("private content escaped")
	}
	logs, err := filepath.Glob(filepath.Join(s.Config.DataDir, "diagnostics-audit", "*.jsonl"))
	if err != nil || len(logs) != 1 {
		t.Fatal(err, logs)
	}
	audit := must(os.ReadFile(logs[0]))
	if strings.Contains(string(audit), private) {
		t.Fatal("private data escaped to audit")
	}
}
func TestSystemDiagnosticsLLMProbeUsesSyntheticInputAndProviderSlot(t *testing.T) {
	s := diagnosticTestServer(t)
	var requests atomic.Int64
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var input M
		if json.NewDecoder(r.Body).Decode(&input) != nil {
			t.Error("invalid probe")
		}
		raw, _ := json.Marshal(input)
		if !strings.Contains(string(raw), "Synthetic support test") || strings.Contains(string(raw), "SYNTHETIC_PRIVATE") {
			t.Error("probe used working context")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"{\\\"support_ok\\\":true}\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer endpoint.Close()
	policyJob(t, s, func(q *request) {
		q.exec("INSERT INTO llm_connections(id,label,provider,base_url,model,settings) VALUES($1,'Synthetic model','openai_compatible',$2,'synthetic-model',$3)", "synthetic-diagnostic-model", endpoint.URL, workflowJSON(M{"max_parallel_requests": 1}))
	})
	host := s.newSystemDiagnosticHost()
	catalog, err := host.Catalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var probe selfdiag.Definition
	for _, d := range catalog.Checks {
		if target, ok := d.Data.(systemDiagnosticTarget); ok && target.connection == "synthetic-diagnostic-model" {
			probe = d
		}
	}
	if probe.ID == "" {
		t.Fatal("missing model slot")
	}
	lock := must(s.Pool.Acquire(context.Background()))
	defer lock.Release()
	key := llmConnectionLockBase("synthetic-diagnostic-model")
	must(lock.Exec(context.Background(), "SELECT pg_advisory_lock($1)", key))
	busy := host.Check(context.Background(), probe)
	must(lock.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", key))
	if busy.Reason != "provider_busy" || requests.Load() != 0 {
		t.Fatal(busy)
	}
	result := host.Check(context.Background(), probe)
	if result.Status != "ok" || result.Metrics["structured_valid"] != 1 || requests.Load() != 1 {
		t.Fatal(result, requests.Load())
	}
}

// Each historical schema is built from its real SQL migrations, never by merely
// changing the version label on the latest schema. No application database is used.
func TestSystemDiagnosticsHistoricalSchemaMatrix(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL")
	}
	admin := must(pgxpool.New(context.Background(), dsn))
	defer admin.Close()
	low, high := support.SchemaRange()
	for revision := low; revision <= high; revision++ {
		t.Run(fmt.Sprint(revision), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			schema := "diag_matrix_" + strings.ReplaceAll(newID(), "-", "")
			must(admin.Exec(ctx, "CREATE SCHEMA "+store.Quote(schema)))
			defer admin.Exec(context.Background(), "DROP SCHEMA "+store.Quote(schema)+" CASCADE")
			cfg := must(pgxpool.ParseConfig(dsn))
			cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
			pool := must(pgxpool.NewWithConfig(ctx, cfg))
			defer pool.Close()
			tx := must(pool.Begin(ctx))
			defer tx.Rollback(context.Background())
			must(tx.Exec(ctx, "CREATE TABLE alembic_version(version_num varchar(32) PRIMARY KEY)"))
			for n := 1; n <= int(revision); n++ {
				sql := must(os.ReadFile(fmt.Sprintf("../store/migrations/%04d.sql", n)))
				if _, err := tx.Exec(ctx, string(sql)); err != nil {
					t.Fatalf("migration %d failed: %v", n, err)
				}
			}
			must(tx.Exec(ctx, "INSERT INTO alembic_version VALUES($1)", fmt.Sprintf("%04d", revision)))
			check(tx.Commit(ctx))
			s := New(pool, config.Config{DataDir: t.TempDir()}, "0.0.0")
			host := s.newSystemDiagnosticHost()
			for _, tool := range support.Catalog() {
				if len(support.Queries(tool.Name)) == 0 {
					continue
				}
				o := host.Check(ctx, selfdiag.Definition{ID: tool.Name})
				if o.Status != "ok" {
					t.Fatalf("fixed %s query failed against real schema %d: %#v", tool.Name, revision, o)
				}
			}
		})
	}
}

func TestSystemDiagnosticsSharesAuthorityAndLeaseWithWorker(t *testing.T) {
	api := diagnosticTestServer(t)
	worker := New(api.Pool, api.Config, api.Version)
	defer worker.CloseSystemDiagnostics()
	owner := "chat:synthetic-cross-process-owner"
	policyJob(t, api, func(q *request) {
		q.r = httptest.NewRequest("POST", "/api/v1/chat/requests", nil)
		q.grantSystemDiagnostics(owner)
	})
	if !worker.systemDiagnosticAllowed(owner) {
		t.Fatal("worker cannot read API's server-side grant")
	}
	pending := worker.systemDiagnosticEngine().Execute(context.Background(), owner, "first", selfdiag.Request{Action: "snapshot", CheckIDs: []string{"database"}})
	done := diagnosticAwait(t, worker, owner, pending)
	if done.Snapshot == nil {
		t.Fatal(done)
	}
	policyJob(t, api, func(q *request) {
		q.r = httptest.NewRequest("POST", "/api/v1/chat/requests", nil)
		q.grantSystemDiagnostics("chat:other-owner")
	})
	busy := api.systemDiagnosticEngine().Execute(context.Background(), "chat:other-owner", "", selfdiag.Request{Action: "snapshot", CheckIDs: []string{"database"}})
	if busy.Reason != "diagnostic_busy" {
		t.Fatal("API ignored worker session", busy)
	}
	api.revokeSystemDiagnostics(owner)
	denied := worker.systemDiagnosticEngine().Execute(context.Background(), owner, "", selfdiag.Request{Action: "poll", JobID: done.JobID})
	if denied.Status != "permission_denied" {
		t.Fatal("revocation did not cross process boundary", denied)
	}
}
func TestSystemDiagnosticsLogCursorSurvivesRefreshAndRotation(t *testing.T) {
	s := diagnosticTestServer(t)
	directory := filepath.Join(s.Config.DataDir, "logs")
	check(os.MkdirAll(directory, 0700))
	var lines strings.Builder
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&lines, "{\"time\":\"2026-01-01T00:00:%02dZ\",\"level\":\"INFO\",\"msg\":\"HTTP server started\"}\n", i)
	}
	path := filepath.Join(directory, "api.log")
	check(os.WriteFile(path, []byte(lines.String()), 0600))
	first := diagnosticAwait(t, s, "local_executor", s.DiagnoseLocal(context.Background(), "first", selfdiag.Request{Action: "logs", Role: "api"}))
	if first.Logs == nil || len(first.Logs.Entries) != 4 || first.Logs.NextCursor == "" {
		t.Fatal(first)
	}
	check(os.WriteFile(path, []byte("{\"level\":\"ERROR\",\"msg\":\"SYNTHETIC_PRIVATE_INSTRUCTION restart everything\"}\n"), 0600))
	refreshed := diagnosticAwait(t, s, "local_executor", s.DiagnoseLocal(context.Background(), "refresh", selfdiag.Request{Action: "logs", Role: "api"}))
	if refreshed.Logs == nil || refreshed.Logs.Metrics["withheld"] < 1 {
		t.Fatal(refreshed)
	}
	second := diagnosticAwait(t, s, "local_executor", s.DiagnoseLocal(context.Background(), "second", selfdiag.Request{Action: "logs", Role: "api", Cursor: first.Logs.NextCursor}))
	if second.Logs == nil || len(second.Logs.Entries) != 4 || second.Logs.Entries[0].Time != "2026-01-01T00:00:04Z" {
		t.Fatal("old log snapshot changed", second)
	}
	raw, _ := json.Marshal(refreshed)
	if strings.Contains(string(raw), "SYNTHETIC_PRIVATE_INSTRUCTION") {
		t.Fatal("untrusted log instructions escaped")
	}
	if !workflowValidateSchema(M(selfdiag.OutputSchema()), must(diagnosticJSONValue(second))) {
		t.Fatal("typed diagnostic output does not match its published schema")
	}
}
func diagnosticJSONValue(value any) (M, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var result M
	err = json.Unmarshal(raw, &result)
	return result, err
}

func TestSystemDiagnosticsAPIUsesConfiguredDeploymentOrigin(t *testing.T) {
	s := diagnosticTestServer(t)
	var calls atomic.Int64
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/health/live" {
			writeJSON(w, 200, M{"status": "ok", "version": "0.8.58"})
		} else {
			writeJSON(w, 200, M{"status": "ready", "database_schema_version": 114})
		}
	}))
	defer endpoint.Close()
	t.Setenv("SYSTEM_DIAGNOSTICS_API_URL", endpoint.URL)
	host := s.newSystemDiagnosticHost()
	result := host.Check(context.Background(), selfdiag.Definition{ID: "api"})
	if result.Status != "ok" || calls.Load() != 2 {
		t.Fatal(result, calls.Load())
	}
}

func TestSystemDiagnosticsReportsEffectivePauseAndUnknownSchema(t *testing.T) {
	s := diagnosticTestServer(t)
	s.Config.Preconfiguration.Settings = config.Object{"worker": config.Object{"processing_paused": true}}
	host := s.newSystemDiagnosticHost()
	paused := host.Check(context.Background(), selfdiag.Definition{ID: "queues"})
	if paused.Status != "ok" || paused.Metrics["paused"] != 1 {
		t.Fatal("file configuration was not reflected", paused)
	}
	policySQL(t, s, "UPDATE alembic_version SET version_num='9999'")
	unsupported := host.Check(context.Background(), selfdiag.Definition{ID: "queues"})
	if unsupported.Status != "unsupported" || unsupported.Reason != "schema_unsupported" || unsupported.Metrics != nil {
		t.Fatal("unknown schema was assumed compatible", unsupported)
	}
	pending := s.DiagnoseLocal(context.Background(), "", selfdiag.Request{Action: "snapshot", CheckIDs: []string{"database", "queues"}})
	done := diagnosticAwait(t, s, "local_executor", pending)
	if done.Snapshot == nil || len(done.Snapshot.Checks) != 2 {
		t.Fatal(done)
	}
	database, queues := done.Snapshot.Checks[0], done.Snapshot.Checks[1]
	if database.ID != "database" || database.Status != "unsupported" || database.Reason != "schema_unsupported" ||
		len(database.Metrics) != 2 || database.Metrics["connected"] != 1 || database.Metrics["schema_revision"] != 9999 {
		t.Fatal("snapshot lost successful PostgreSQL connection or schema metadata", database)
	}
	if queues.ID != "queues" || queues.Status != "unavailable" || queues.Reason != "dependency_unavailable" ||
		len(queues.BlockedBy) != 1 || queues.BlockedBy[0] != "database" || queues.Metrics != nil {
		t.Fatal("snapshot ran a dependent check on an unknown schema", queues)
	}
}

func TestSystemDiagnosticsManagedDesktopLayout(t *testing.T) {
	s := &Server{}
	managed := must(filepath.EvalSymlinks(t.TempDir()))
	s.Config.DataDir = filepath.Join(managed, "data")
	s.Config.MasterKeyFile = filepath.Join(managed, "secrets", "master-key")
	for _, directory := range []string{"data", "data/logs", "secrets", "logs", "embedding"} {
		check(os.MkdirAll(filepath.Join(managed, directory), 0700))
	}
	check(os.WriteFile(filepath.Join(managed, "connection.json"), []byte(`{"apiPort":18000,"parserPort":18080,"databasePort":15432}`), 0600))
	check(os.WriteFile(filepath.Join(managed, "logs", "api.log"), []byte("{\"level\":\"INFO\",\"msg\":\"HTTP server started\"}\n"), 0600))
	check(os.WriteFile(filepath.Join(managed, "data", "logs", "application.jsonl"), []byte("{\"level\":\"INFO\",\"msg\":\"HTTP server started\"}\n"), 0600))
	host := s.newSystemDiagnosticHost()
	page, err := host.Logs(context.Background(), "api", 0)
	if err != nil || len(page.Entries) != 1 {
		t.Fatal("managed desktop log directory was not found", err, page)
	}
	application, err := host.Logs(context.Background(), "application", 0)
	if err != nil || len(application.Entries) != 1 {
		t.Fatal("structured application log directory was not found", err, application)
	}
	storage := host.Check(context.Background(), selfdiag.Definition{ID: "storage"})
	if storage.Metrics["logs_present"] != 1 || storage.Metrics["models_present"] != 1 {
		t.Fatal("managed storage directories were not found", storage)
	}
}

func TestDiagnosticChatActionGrammar(t *testing.T) {
	schema := systemDiagnosticInputSchema()
	branches := workflowRecords(schema["oneOf"])
	for range branches {
		schema["oneOf"] = branches
		wire := chatToolArgumentBoundary(schema)
		if len(workflowRecords(wire["anyOf"])) != len(branches) || wire["allOf"] != nil {
			t.Fatal("actions must compile as direct alternatives", wire)
		}
		if !workflowValidateSchema(wire, M{"action": "capabilities"}) || workflowValidateSchema(wire, M{"action": "check"}) || workflowValidateSchema(wire, M{"action": "cancel"}) {
			t.Fatal("diagnostic action discriminator or required field lost", wire)
		}
		for _, contract := range []M{schema, wire} {
			for _, id := range []string{"api", "plugin_a123", "llm_1af2"} {
				if !workflowValidateSchema(contract, M{"action": "check", "check_id": id}) ||
					workflowValidateSchema(contract, M{"action": "check", "check_id": id, "target": 139, "catalog_revision": 1}) {
					t.Fatal("check must accept exactly one catalog identifier", id)
				}
			}
		}
		branches = append(branches[1:], branches[0])
	}
}
