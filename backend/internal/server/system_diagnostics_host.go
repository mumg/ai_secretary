package server

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mumg/ai_secretary/backend/internal/selfdiag"
	support "github.com/mumg/ai_secretary/windows/diagnostics"
)

type systemDiagnosticHost struct {
	server          *Server
	local           *support.LocalHost
	applicationLogs *support.LocalHost
}
type systemDiagnosticTarget struct {
	binding        *supportDiagnosticBinding
	connection     string
	pluginRevision uint64
}

var errSystemDiagnostic = errors.New("diagnostic observation unavailable")

func (s *Server) newSystemDiagnosticHost() *systemDiagnosticHost {
	root := os.Getenv("APP_INSTALL_ROOT")
	if root == "" {
		if exe, err := os.Executable(); err == nil {
			root = filepath.Dir(filepath.Dir(exe))
		}
	}
	// Desktop services keep backend records in <installation-data>/data,
	// while connection metadata, logs, certificates and models are siblings.
	// Derive that fixed layout only when the configured master-key path agrees;
	// container deployments retain their explicitly configured data root.
	supportData := s.Config.DataDir
	managedData := filepath.Dir(filepath.Clean(s.Config.DataDir))
	if filepath.Base(filepath.Clean(s.Config.DataDir)) == "data" && filepath.Clean(s.Config.MasterKeyFile) == filepath.Join(managedData, "secrets", "master-key") {
		if connection, err := support.SafePath(managedData, "connection.json"); err == nil && fileExists(connection) {
			supportData = managedData
		}
	}
	h := &systemDiagnosticHost{server: s, local: support.NewLocalHost(root, supportData)}
	h.applicationLogs = h.local
	if supportData != s.Config.DataDir {
		h.applicationLogs = support.NewLocalHost(root, s.Config.DataDir)
	}
	// macOS stores camelCase connection keys; the Support host reads the Windows
	// form. Both adapters use the same fixed network/certificate probe thereafter.
	if path, err := support.SafePath(supportData, "connection.json"); err == nil {
		if raw, err := os.ReadFile(path); err == nil && len(raw) <= 64<<10 {
			var connection struct {
				PublicHost string `json:"publicHost"`
			}
			if json.Unmarshal(raw, &connection) == nil && connection.PublicHost != "" {
				h.local.Options.PublicHost = connection.PublicHost
			}
		}
	}
	if _, port, err := net.SplitHostPort(s.Config.Listen); err == nil {
		if n, err := strconv.Atoi(port); err == nil {
			h.local.Options.APIPort = n
		}
	}
	if endpoint, err := url.Parse(s.Config.ParserURL); err == nil {
		if n, err := strconv.Atoi(endpoint.Port()); err == nil {
			h.local.Options.ParserPort = n
		}
	}
	if endpoint, err := url.Parse(s.Config.PublicURL); err == nil && endpoint.Scheme == "https" && endpoint.Hostname() != "localhost" {
		h.local.Options.PublicHost = endpoint.Hostname()
	}
	return h
}

// Every SQL observation gets its own bounded read-only transaction, separate
// from the workflow's execution transaction. Raw errors never leave this seam.
func (h *systemDiagnosticHost) read(ctx context.Context, fn func(*request) error) (err error) {
	defer func() {
		if recover() != nil {
			err = errSystemDiagnostic
		}
	}()
	tx, err := h.server.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return errSystemDiagnostic
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if _, err = tx.Exec(ctx, "SET LOCAL statement_timeout='5000ms'; SET LOCAL lock_timeout='500ms'"); err != nil {
		return errSystemDiagnostic
	}
	q := &request{Context: ctx, db: tx, server: h.server}
	return fn(q)
}
func metricDefinitions(names []string) map[string]selfdiag.Metric {
	result := map[string]selfdiag.Metric{}
	flags := map[string]bool{}
	for _, v := range strings.Fields("connected pgvector pg_trgm paused configured live reachable writable data_present config_valid logs_present models_present tls dns tcp certificate_valid mtls_live anonymous_denied authorized auth_required auth_configured plugin_enabled configuration_ready settings_readable synthetic_valid streaming structured_valid context_error auth_error provider_error invalid_stream token_limit") {
		flags[v] = true
	}
	for _, name := range names {
		unit := "count"
		if flags[name] {
			unit = "boolean"
		}
		if strings.HasSuffix(name, "_ms") {
			unit = "milliseconds"
		}
		if strings.HasSuffix(name, "_mb") {
			unit = "mebibytes"
		}
		if strings.HasSuffix(name, "_bytes") {
			unit = "bytes"
		}
		if strings.HasSuffix(name, "_days") {
			unit = "days"
		}
		result[name] = selfdiag.Metric{Type: "integer", Unit: unit}
	}
	return result
}
func diagnosticPlacement() string {
	if os.Getenv("container") != "" || fileExists("/.dockerenv") {
		return "docker_server"
	}
	return runtime.GOOS + "_server"
}
func fileExists(path string) bool { _, err := os.Stat(path); return err == nil }
func (h *systemDiagnosticHost) Catalog(ctx context.Context) (selfdiag.Catalog, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	low, high := support.SchemaRange()
	c := selfdiag.Catalog{ToolVersion: 1, ExecutorVersion: h.server.Version, Platform: runtime.GOOS, Placement: diagnosticPlacement(), SchemaMin: low, SchemaMax: high, Checks: []selfdiag.Definition{}, LogRoles: []string{"application", "api", "worker", "database", "parser", "embedding", "setup", "proxy"}}
	signature := []any{h.server.Version, c.Placement}
	base := map[string]support.Tool{}
	for _, tool := range support.Catalog() {
		base[tool.Name] = tool
		if tool.Repair || tool.Name == "snapshot" || tool.Name == "compare" || tool.Name == "capabilities" || tool.Name == "plugin_catalog" || tool.Name == "plugin_check" || tool.Name == "log_read" || tool.Name == "llm_probe" {
			continue
		}
		d := selfdiag.Definition{ID: tool.Name, Version: 1, Name: tool.Description, Instructions: tool.Description, Platform: runtime.GOOS, Placement: c.Placement, Kind: "passive", Dependencies: []string{}, Metrics: metricDefinitions(tool.Metrics), TimeoutSeconds: tool.TimeoutSeconds, Cost: "local_read", Supported: true, Available: true, Reason: "available", MaxCalls: 20}
		if len(support.Queries(tool.Name)) > 0 && tool.Name != "database" {
			d.Dependencies = []string{"database"}
		}
		switch tool.Name {
		case "api", "ports", "parser", "embedding", "network", "ui":
			d.Kind = "probe"
			d.MaxCalls = 2
			d.Cost = "network_request"
			d.SyntheticInput = "fixed_technical_probe"
			if tool.Name == "parser" {
				d.SyntheticInput = "neutral_docx_support_test"
			}
			if tool.Name == "embedding" {
				d.SyntheticInput = "Synthetic support test"
				d.Cost = "configured_provider_may_charge"
			}
		case "storage":
			d.Instructions = "Read fixed directory metadata only. This passive check never creates a file."
			d.Metrics = metricDefinitions([]string{"data_present", "logs_present", "models_present"})
		}
		switch tool.Name {
		case "installation", "integrity", "processes", "services", "certificates", "ports", "ui":
			if runtime.GOOS != "windows" {
				d.Supported = false
				d.Available = false
				d.Reason = "platform_adapter_unavailable"
			}
		case "mts_link":
			d.Supported = false
			d.Available = false
			d.Reason = "use_plugin_check"
		case "network":
			if h.local.Options.PublicHost == "" {
				d.Available = false
				d.Reason = "endpoint_not_configured"
			}
		case "parser":
			if h.server.Config.ParserURL == "" {
				d.Available = false
				d.Reason = "endpoint_not_configured"
			}
		}
		c.Checks = append(c.Checks, d)
	}
	write := selfdiag.Definition{ID: "storage_probe", Version: 1, Name: "Пробная запись хранилища", Instructions: "Creates and deletes only its own temporary file in the fixed application data directory.", Platform: runtime.GOOS, Placement: c.Placement, Kind: "probe", Dependencies: []string{}, Metrics: metricDefinitions([]string{"writable", "cleanup_failed"}), TimeoutSeconds: 10, Cost: "local_temporary_file", TemporaryChanges: "own_temporary_file_created_and_deleted", Supported: true, Available: true, Reason: "available", MaxCalls: 2}
	c.Checks = append(c.Checks, write)
	err := h.read(ctx, func(q *request) error {
		bindings, revision, truncated := q.supportDiagnosticCatalog()
		c.Truncated = truncated
		signature = append(signature, revision)
		for _, binding := range bindings {
			b := binding
			f := binding.Public
			d := selfdiag.Definition{ID: "plugin_check", Version: 1, Name: f.Name, Instructions: f.LLMInstructions, Platform: runtime.GOOS, Placement: c.Placement, Kind: "passive", Dependencies: []string{"database"}, Metrics: metricDefinitions(f.Metrics), Target: f.Slot, SourceSlot: f.SourceSlot, PackageID: f.PackageID, PackageVersion: f.PackageVersion, FunctionID: f.ID, TimeoutSeconds: 60, Cost: "local_read", Supported: true, Available: true, Reason: "available", MaxCalls: 2, Data: systemDiagnosticTarget{binding: &b, pluginRevision: revision}}
			if binding.Operation == "source_connection" {
				d.Kind = "probe"
				d.MaxCalls = 2
				d.Cost = "external_authorization_request"
			}
			c.Checks = append(c.Checks, d)
		}
		connections := q.rows("SELECT id FROM llm_connections WHERE enabled ORDER BY id LIMIT 64")
		if len(connections) > 62 {
			connections = connections[:62]
			c.Truncated = true
		}
		ids := []string{q.llmDefaultConnectionID()}
		for _, row := range connections {
			if str(row, "id") != ids[0] {
				ids = append(ids, str(row, "id"))
			}
		}
		signature = append(signature, ids)
		for i, id := range ids {
			tool := base["llm_probe"]
			c.Checks = append(c.Checks, selfdiag.Definition{ID: "llm_probe", Version: 1, Name: "Синтетическая проверка LLM", Instructions: "Fixed synthetic streaming and strict JSON test of this configured model slot. Never switches providers or reads user context. A busy provider is unavailable, not failed.", Platform: runtime.GOOS, Placement: c.Placement, Kind: "probe", Dependencies: []string{"database"}, Metrics: metricDefinitions(tool.Metrics), Target: i + 1, TimeoutSeconds: 60, Cost: "configured_provider_may_charge", SyntheticInput: "Return exactly {support_ok:true}; no user context", Supported: true, Available: true, Reason: "available", MaxCalls: 2, Data: systemDiagnosticTarget{connection: id}})
		}
		return nil
	})
	if err != nil {
		c.Truncated = true
		signature = append(signature, "plugin_catalog_unavailable")
	}
	sum := sha256.Sum256(must(json.Marshal(signature)))
	c.Revision = binary.BigEndian.Uint64(sum[:8]) & ((1 << 53) - 1)
	if c.Revision == 0 {
		c.Revision = 1
	}
	return c, nil
}
func (h *systemDiagnosticHost) Check(ctx context.Context, d selfdiag.Definition) (o selfdiag.Observation) {
	o = selfdiag.Observation{Status: "unavailable", Reason: "check_unavailable", CounterAccuracy: "exact"}
	defer func() {
		if recover() != nil {
			o = selfdiag.Observation{Status: "unavailable", Reason: "check_unavailable", CounterAccuracy: "exact"}
		}
	}()
	if queries := support.Queries(d.ID); len(queries) > 0 {
		err := h.read(ctx, func(q *request) error {
			var raw string
			if err := q.db.QueryRow(ctx, "SELECT CASE WHEN count(*)=1 THEN min(version_num) END FROM alembic_version").Scan(&raw); err != nil {
				return errSystemDiagnostic
			}
			revision, err := strconv.ParseInt(raw, 10, 32)
			if err != nil || revision < 0 || revision > 9999 {
				return errSystemDiagnostic
			}
			if d.ID == "database" {
				o.Metrics = map[string]int64{"connected": 1, "schema_revision": revision}
			}
			low, high := support.SchemaRange()
			if revision < low || revision > high {
				o.Status = "unsupported"
				o.Reason = "schema_unsupported"
				return nil
			}
			if o.Metrics == nil {
				o.Metrics = map[string]int64{}
			}
			for metric, sql := range queries {
				// Metrics on relations younger than the installed revision
				// are skipped: their SQL cannot even be planned there.
				if min := support.QueryMinRevision(d.ID, metric); min > 0 && revision < min {
					continue
				}
				var count int64
				resolvedSQL, resolvedArgs := q.sourceQuery(sql, nil)
				if err := q.db.QueryRow(ctx, resolvedSQL, resolvedArgs...).Scan(&count); err != nil {
					return errSystemDiagnostic
				}
				o.Metrics[metric] = count
			}
			if _, ok := queries["paused"]; ok {
				o.Metrics["paused"] = intFlag(q.processingPaused())
			}
			o.Status = "ok"
			o.Reason = "observed"
			return nil
		})
		if err != nil {
			o.Metrics = nil
			o.Status = "unavailable"
			o.Reason = "database_unavailable"
		}
		return
	}
	var result support.Result
	switch d.ID {
	case "plugin_check":
		target, ok := d.Data.(systemDiagnosticTarget)
		if !ok || target.binding == nil {
			return o
		}
		if target.binding.Operation == "source_connection" {
			var plugin M
			err := h.read(ctx, func(q *request) error {
				bindings, revision, _ := q.supportDiagnosticCatalog()
				if revision != target.pluginRevision {
					o.Status = "invalid_request"
					o.Reason = "catalog_revision_changed"
					return nil
				}
				if d.Target > len(bindings) {
					return errSystemDiagnostic
				}
				plugin = q.one("SELECT * FROM plugin_installations WHERE id=$1", target.binding.Plugin["id"])
				return nil
			})
			if err != nil || plugin == nil {
				return o
			}
			// Loading the immutable package and running its bounded check handler holds
			// no database transaction and never calls the mutating status/update route.
			q := &request{Context: ctx, db: h.server.Pool, server: h.server}
			state := q.pluginAuthorization(plugin)
			result = support.Result{Status: "unavailable", Metrics: map[string]int64{"authorized": 0, "auth_required": 0, "elapsed_ms": 0}}
			switch state {
			case "authorized":
				result.Status = "ok"
				result.Metrics["authorized"] = 1
			case "auth_required":
				result.Status = "warning"
				result.Metrics["auth_required"] = 1
			case "unsupported":
				result.Status = "unsupported"
			}
		} else {
			err := h.read(ctx, func(q *request) error {
				bindings, revision, _ := q.supportDiagnosticCatalog()
				if revision != target.pluginRevision {
					o.Status = "invalid_request"
					o.Reason = "catalog_revision_changed"
					return nil
				}
				if d.Target > len(bindings) {
					return errSystemDiagnostic
				}
				value := q.runSupportDiagnostic(bindings[d.Target-1])
				result = support.Result{Status: value.Status, Metrics: value.Metrics}
				return nil
			})
			if err != nil || o.Reason == "catalog_revision_changed" {
				return o
			}
		}
	case "llm_probe":
		return h.llmProbe(ctx, d)
	case "api":
		base := os.Getenv("SYSTEM_DIAGNOSTICS_API_URL")
		if base == "" {
			base = fmt.Sprintf("http://127.0.0.1:%d", h.local.Options.APIPort)
		}
		parsed, err := url.Parse(base)
		if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Path != "" && parsed.Path != "/" {
			o.Reason = "endpoint_not_configured"
			return o
		}
		result = h.local.APIProbeAt(ctx, strings.TrimRight(base, "/"))
		if result.Metrics["schema_revision"] == 0 {
			delete(result.Metrics, "schema_revision")
			if result.Status == "ok" {
				result.Status = "warning"
			}
		}
	case "storage":
		result = support.Result{Status: "ok", Metrics: map[string]int64{"data_present": intFlag(fileExists(h.server.Config.DataDir)), "logs_present": intFlag(fileExists(filepath.Join(h.local.Data, "logs"))), "models_present": intFlag(fileExists(filepath.Join(h.local.Data, "embedding")))}}
	case "storage_probe":
		result = h.local.StorageWriteProbe(ctx)
	case "parser":
		result = h.local.ParserProbeAt(ctx, strings.TrimRight(h.server.Config.ParserURL, "/"))
	case "embedding":
		var spec embeddingSpec
		err := h.read(ctx, func(q *request) error { spec = embeddingFromContext(q.ragContext()); return spec.err })
		if err != nil || spec.endpoint == "" {
			o.Reason = "endpoint_not_configured"
			return o
		}
		result = h.local.SyntheticEmbedding(ctx, strings.TrimSuffix(strings.TrimRight(spec.endpoint, "/"), "/v1/embeddings"), spec.model, spec.key)
	default:
		result = h.local.Probe(ctx, d.ID, 0)
	}
	o.Status = result.Status
	o.Metrics = result.Metrics
	o.Reason = "observed"
	if result.Status != "ok" {
		o.Reason = "condition_not_met"
	}
	if result.Status == "unsupported" {
		o.Reason = "platform_adapter_unavailable"
		if d.ID == "plugin_check" {
			o.Reason = "plugin_handler_unavailable"
		}
	}
	if result.Status == "unavailable" {
		o.Reason = "check_unavailable"
	}
	if result.Metrics["cleanup_failed"] > 0 {
		o.Reason = "cleanup_failed"
	}
	o.ScanLimited = result.Metrics["scan_limited"] > 0
	if value, ok := result.Metrics["withheld"]; ok {
		o.Withheld = &value
	}
	if d.ID == "llm" {
		end := time.Now().UTC()
		start := end.Add(-24 * time.Hour)
		o.WindowStart = &start
		o.WindowEnd = &end
	}
	return
}
func intFlag(ok bool) int64 {
	if ok {
		return 1
	}
	return 0
}
func (h *systemDiagnosticHost) llmProbe(ctx context.Context, d selfdiag.Definition) (o selfdiag.Observation) {
	o = selfdiag.Observation{Status: "unavailable", Reason: "check_unavailable", CounterAccuracy: "exact"}
	target, ok := d.Data.(systemDiagnosticTarget)
	if !ok {
		return
	}
	var cfg M
	if err := h.read(ctx, func(q *request) error { var err error; cfg, err = q.llmConnection(target.connection); return err }); err != nil {
		o.Reason = "endpoint_not_configured"
		return
	}
	// Use the same advisory slots as normal model calls, but never wait for one.
	// Session locks avoid holding an idle database transaction during the probe.
	conn, err := h.server.Pool.Acquire(ctx)
	if err != nil {
		return
	}
	defer conn.Release()
	capacity := max(1, min(16, int(num(cfg, "max_parallel_requests"))))
	base := llmConnectionLockBase(llmConnectionID(cfg))
	locked := int64(-1)
	for i := 0; i < capacity; i++ {
		var granted bool
		if conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", base+int64(i)).Scan(&granted) != nil {
			return
		}
		if granted {
			locked = base + int64(i)
			break
		}
	}
	if locked < 0 {
		o.Reason = "provider_busy"
		return
	}
	defer func() {
		release, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if _, err := conn.Exec(release, "SELECT pg_advisory_unlock($1)", locked); err != nil {
			raw := conn.Hijack()
			_ = raw.Close(release)
		}
	}()
	result := h.local.SyntheticLLM(ctx, str(cfg, "provider"), strings.TrimRight(str(cfg, "base_url"), "/"), str(cfg, "model"), str(cfg, "api_key"), int(num(cfg, "context_length")), capacity)
	o.Status = result.Status
	o.Metrics = result.Metrics
	o.Reason = "observed"
	if result.Status != "ok" {
		o.Reason = "condition_not_met"
	}
	if status := result.Metrics["http_status"]; status == 429 || status == 503 {
		o.Status = "unavailable"
		o.Reason = "provider_busy"
	}
	return
}
func (h *systemDiagnosticHost) Logs(ctx context.Context, role string, page int) (selfdiag.LogPage, error) {
	roles := []string{"application", "api", "worker", "database", "parser", "embedding", "setup", "proxy"}
	target := -1
	for i, r := range roles {
		if r == role {
			target = i
		}
	}
	if target < 0 {
		return selfdiag.LogPage{}, errSystemDiagnostic
	}
	reader := h.local
	if role == "application" {
		reader = h.applicationLogs
	}
	entries, result := reader.ReadLogs(ctx, target, page)
	if result.Status != "ok" {
		return selfdiag.LogPage{}, errSystemDiagnostic
	}
	p := selfdiag.LogPage{Role: role, Entries: entries, Metrics: result.Metrics}
	for _, entry := range entries {
		if t, err := time.Parse(time.RFC3339Nano, entry.Time); err == nil {
			t = t.UTC()
			if p.WindowStart == nil || t.Before(*p.WindowStart) {
				copy := t
				p.WindowStart = &copy
			}
			if p.WindowEnd == nil || t.After(*p.WindowEnd) {
				copy := t
				p.WindowEnd = &copy
			}
		}
	}
	return p, nil
}
