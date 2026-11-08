package support

import (
	"context"
	"os"
)

// DiagnosticQueries returns a copy of the same closed registry used by Support.
// Callers must use a read-only connection and validate the installed revision.
func DiagnosticQueries(name string) map[string]string {
	queries := map[string]string{}
	for key, sql := range aggregateSQL[name] {
		queries[key] = sql
	}
	return queries
}

func DiagnosticSchemaRange() (int64, int64)                  { return diagnosticMinRevision, diagnosticMaxRevision }
func ValidateDiagnosticResult(tool Tool, result Result) bool { return validResult(tool, result) }

// DiagnosticQueryMinRevision reports the schema revision a metric requires;
// zero means the whole supported range. Hosts must skip younger metrics
// instead of executing their SQL against an older installation.
func DiagnosticQueryMinRevision(tool, metric string) int64 { return aggregateSQLMinRevision[tool][metric] }
func ValidateDiagnosticLogPage(entries []LogEntry) bool      { return validLogPage(entries) }
func (h *LocalHost) SyntheticLLM(ctx context.Context, provider, base, model, key string, contextLength, parallel int) Result {
	return h.syntheticLLM(ctx, provider, base, model, key, contextLength, parallel)
}

// StorageWriteProbe touches only its own temporary file, never an LLM path.
func (h *LocalHost) StorageWriteProbe(ctx context.Context) Result {
	if ctx.Err() != nil {
		return Result{Status: "unavailable"}
	}
	root, err := safePath(h.Data, ".")
	if err != nil {
		return Result{Status: "unavailable"}
	}
	f, err := os.CreateTemp(root, "support-write-probe-")
	if err != nil {
		return Result{Status: "failed", Metrics: map[string]int64{"writable": 0}}
	}
	name := f.Name()
	closeErr := f.Close()
	removeErr := os.Remove(name)
	m := map[string]int64{"writable": boolean(closeErr == nil && removeErr == nil), "cleanup_failed": boolean(removeErr != nil)}
	status := "ok"
	if closeErr != nil || removeErr != nil {
		status = "failed"
	}
	return Result{Status: status, Metrics: m}
}

func DiagnosticSafePath(root, relative string) (string, error) { return safePath(root, relative) }
func DiagnosticSecureDirectory(path string) error              { return secureDirectory(path) }
