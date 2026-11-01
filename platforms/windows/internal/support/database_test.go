package support

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDiagnosticQueriesAgainstSyntheticDatabase(t *testing.T) {
	port, e := strconv.Atoi(os.Getenv("SUPPORT_TEST_DATABASE_PORT"))
	if e != nil {
		t.Skip("run tools/support/test-database.py for an isolated migrated database")
	}
	ctx := context.Background()
	conn, e := pgx.Connect(ctx, fmt.Sprintf("postgres://improver:synthetic-support-password@127.0.0.1:%d/improver?sslmode=disable", port))
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close(ctx)
	var marker string
	if conn.QueryRow(ctx, "SELECT id FROM support_fixture_marker").Scan(&marker) != nil || marker != "synthetic-support-fixture" {
		t.Fatal("refusing a non-fixture database")
	}
	revision, err := diagnosticRevision(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	data := fixtureDir(t)
	os.Mkdir(filepath.Join(data, "secrets"), 0700)
	os.WriteFile(filepath.Join(data, "secrets", "database-password"), []byte("synthetic-support-password"), 0600)
	h := NewLocalHost(fixtureDir(t), data)
	h.Options.DatabasePort = port
	for name := range aggregateSQL {
		t.Run(name, func(t *testing.T) {
			r := h.Probe(ctx, name, 0)
			if r.Status != "ok" {
				t.Fatal("diagnostic query failed", r)
			}
			tool, _ := definition(name)
			if !validResult(tool, r) {
				t.Fatal("invalid projection", r)
			}
		})
	}
	t.Run("mts_link", func(t *testing.T) {
		r := h.Probe(ctx, "mts_link", 0)
		if r.Status != "ok" || len(r.Metrics) != len(mtsLinkMetrics) {
			t.Fatal("empty MTS Link aggregate failed", r)
		}
		testMTSLinkAggregates(t, ctx, conn, revision)
		if revision >= 94 {
			testMTSLinkInitialHistoryQueue(t, ctx, conn)
		}
	})
	t.Run("schema_guards", func(t *testing.T) {
		testDiagnosticSchemaGuards(t, ctx, conn, h, revision)
	})
	readOnly, e := h.db(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = readOnly.Exec(ctx, "INSERT INTO support_fixture_marker VALUES ('must-not-write')"); e == nil {
		t.Fatal("diagnostic connection can write")
	}
	readOnly.Close(ctx)
	secret := "SYNTHETIC_PRIVATE_REASONING synthetic-person@example.test"
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if strings.Contains(fmt.Sprint(body), secret) {
			t.Error("user context in probe")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\ndata: %s\n\ndata: [DONE]\n\n", mustJSON(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"reasoning": secret}}}}), mustJSON(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": `{"support_ok":true}`}, "finish_reason": "stop"}}}))
	}))
	defer model.Close()
	cfg, _ := json.Marshal(map[string]any{"llm": map[string]any{"provider": "lmstudio", "base_url": model.URL, "model": "synthetic-model"}})
	if _, e = conn.Exec(ctx, "INSERT INTO system_settings(id,payload) VALUES (1,$1) ON CONFLICT(id) DO UPDATE SET payload=EXCLUDED.payload", cfg); e != nil {
		t.Fatal(e)
	}
	r := h.Probe(ctx, "llm_probe", 0)
	b, _ := json.Marshal(r)
	if r.Status != "ok" || r.Metrics["structured_valid"] != 1 || r.Metrics["reasoning_fragments"] != 1 || strings.Contains(string(b), secret) {
		t.Fatal("synthetic model privacy/protocol probe failed", r)
	}
	modelCalls := 0
	ollama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		if r.URL.Path != "/api/chat" {
			t.Errorf("unexpected probe endpoint: %s", r.URL.Path)
			return
		}
		modelCalls++
		var payload map[string]any
		json.NewDecoder(r.Body).Decode(&payload)
		options, _ := payload["options"].(map[string]any)
		if options["num_ctx"] != nil || payload["keep_alive"] != float64(-1) || payload["truncate"] != false || payload["shift"] != false {
			t.Error("probe resized or expired the configured runner", options)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		fmt.Fprintln(w, `{"message":{"content":"{\"support_ok\":true}"},"done":true,"done_reason":"stop"}`)
	}))
	defer ollama.Close()
	u, _ := url.Parse(ollama.URL)
	h.Options.APIPort, _ = strconv.Atoi(u.Port())
	cfg, _ = json.Marshal(map[string]any{"llm": map[string]any{"provider": "ollama", "base_url": ollama.URL, "model": "synthetic-model"}})
	if _, e = conn.Exec(ctx, "UPDATE system_settings SET payload=$1 WHERE id=1", cfg); e != nil {
		t.Fatal(e)
	}
	if _, e = conn.Exec(ctx, `INSERT INTO llm_connections(id,label,provider,base_url,model,enabled,settings) VALUES('synthetic-probe-connection','Synthetic Probe','ollama',$1,'synthetic-model',true,'{"context_length":4096}')`, ollama.URL); e != nil {
		t.Fatal(e)
	}
	for _, target := range []int{0, 1} {
		if r := h.Probe(ctx, "llm_probe", target); r.Status != "ok" {
			t.Fatal("fixed-context probe failed", r)
		}
	}
	if modelCalls != 2 {
		t.Fatal("unexpected model probes", modelCalls)
	}
}

func TestDiagnosticSchemaRangeCoversCurrentMigrations(t *testing.T) {
	paths, err := filepath.Glob("../../../../backend/internal/store/migrations/*.sql")
	if err != nil || len(paths) == 0 {
		t.Fatalf("Application migrations unavailable: %v", err)
	}
	latest := int64(0)
	for _, path := range paths {
		revision, err := strconv.ParseInt(strings.TrimSuffix(filepath.Base(path), ".sql"), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if revision > latest {
			latest = revision
		}
	}
	if diagnosticMaxRevision != latest {
		t.Fatalf("Diagnostic schema range ends at %04d, application is %04d; review queries and run tools/support/test-database.py before extending support", diagnosticMaxRevision, latest)
	}
}

func testDiagnosticSchemaGuards(t *testing.T, ctx context.Context, conn *pgx.Conn, host *LocalHost, original int64) {
	t.Helper()
	set := func(value string) {
		t.Helper()
		if _, err := conn.Exec(ctx, "DELETE FROM alembic_version"); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, "INSERT INTO alembic_version VALUES ($1)", value); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { set(fmt.Sprintf("%04d", original)) })
	for _, value := range []string{fmt.Sprintf("%04d", diagnosticMinRevision-1), fmt.Sprintf("%04d", diagnosticMaxRevision+1), "9999"} {
		set(value)
		for name := range aggregateSQL {
			r := host.Probe(ctx, name, 0)
			if name == "database" {
				if r.Status != "ok" || r.Metrics["schema_revision"] == 0 {
					t.Fatalf("schema %s: database metadata unavailable: %+v", value, r)
				}
			} else if r.Status != "unsupported" || len(r.Metrics) != 0 {
				t.Fatalf("schema %s: %s ran unreviewed aggregates: %+v", value, name, r)
			}
		}
		for _, target := range []int{0, 1} {
			if r := host.Probe(ctx, "mts_link", target); r.Status != "unsupported" || len(r.Metrics) != 0 {
				t.Fatalf("schema %s: MTS aggregate accepted: %+v", value, r)
			}
		}
	}
	for _, value := range []string{"malformed", "-1", "10000"} {
		set(value)
		if r := host.Probe(ctx, "processing", 0); r.Status != "failed" || len(r.Metrics) != 0 {
			t.Fatalf("malformed schema accepted: %+v", r)
		}
	}
	set(fmt.Sprintf("%04d", original))
	if _, err := conn.Exec(ctx, "INSERT INTO alembic_version VALUES ('9999')"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"processing", "mts_link"} {
		if r := host.Probe(ctx, name, 0); r.Status != "failed" || len(r.Metrics) != 0 {
			t.Fatalf("multiple schema heads accepted: %+v", r)
		}
	}
}

func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
