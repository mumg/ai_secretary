package support

import (
	"context"
	"encoding/json"
	"regexp"
	"time"
	"unicode"
)

// Only static package documentation is string-valued. Runtime diagnostic
// results still have the schema-closed numeric Result type.
type DiagnosticFunction struct {
	Slot            int      `json:"slot"`
	SourceSlot      int      `json:"source_slot"`
	PackageID       string   `json:"package_id"`
	PackageVersion  string   `json:"package_version"`
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	LLMInstructions string   `json:"llm_instructions"`
	Metrics         []string `json:"metrics"`
}
type pluginDiagnosticCatalog struct {
	Version   int                  `json:"version"`
	Revision  uint64               `json:"revision"`
	Truncated bool                 `json:"truncated"`
	Functions []DiagnosticFunction `json:"functions"`
}
type PluginDiagnosticHost interface {
	PluginDiagnosticCatalog(context.Context, int) ([]DiagnosticFunction, Result)
	PluginDiagnosticCheck(context.Context, int, uint64) Result
	ValidPluginDiagnosticResult(int, Result) bool
}

var diagnosticTechnicalID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,110}$`)
var diagnosticFunctionID = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
var diagnosticMetricID = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
var diagnosticPackageVersion = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

func validDiagnosticFunction(f DiagnosticFunction) bool {
	if f.Slot < 1 || f.Slot > 1024 || f.SourceSlot < 1 || f.SourceSlot > 64 || !diagnosticTechnicalID.MatchString(f.PackageID) || f.PackageVersion != "" && !diagnosticPackageVersion.MatchString(f.PackageVersion) || !diagnosticFunctionID.MatchString(f.ID) || len(f.Name) == 0 || len(f.Name) > 200 || len(f.LLMInstructions) == 0 || len(f.LLMInstructions) > 1024 || len(f.Metrics) > 32 {
		return false
	}
	for _, text := range []string{f.Name, f.LLMInstructions} {
		for _, r := range text {
			if unicode.IsControl(r) {
				return false
			}
		}
	}
	seen := map[string]bool{}
	for _, key := range f.Metrics {
		if !diagnosticMetricID.MatchString(key) || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}

func (h *LocalHost) PluginDiagnosticCatalog(ctx context.Context, page int) ([]DiagnosticFunction, Result) {
	if page < 0 || page > 255 {
		return nil, Result{Status: "invalid_request"}
	}
	v, status, err := h.http(ctx, "GET", h.api()+"/api/v1/admin/support/functions", nil, "")
	if status == 404 || status == 405 {
		return nil, Result{Status: "unsupported"}
	}
	if err != nil || status != 200 {
		return nil, Result{Status: "unavailable"}
	}
	var catalog pluginDiagnosticCatalog
	b, _ := json.Marshal(v)
	if json.Unmarshal(b, &catalog) != nil || catalog.Version != 1 || catalog.Revision < 1 || catalog.Revision > 1<<53 || len(catalog.Functions) > 1024 {
		return nil, Result{Status: "failed"}
	}
	for i, f := range catalog.Functions {
		if f.Slot != i+1 || !validDiagnosticFunction(f) {
			return nil, Result{Status: "failed"}
		}
	}
	h.pluginDiagnosticMu.Lock()
	h.pluginDiagnosticCache = &catalog
	h.pluginDiagnosticMu.Unlock()
	start := min(page*4, len(catalog.Functions))
	end := min(start+4, len(catalog.Functions))
	return catalog.Functions[start:end], report(map[string]int64{"functions": int64(len(catalog.Functions)), "revision": int64(catalog.Revision), "page": int64(page), "has_more": boolean(end < len(catalog.Functions)), "truncated": boolean(catalog.Truncated)})
}

func (h *LocalHost) PluginDiagnosticCheck(ctx context.Context, target int, requestedRevision uint64) Result {
	h.pluginDiagnosticMu.RLock()
	catalog := h.pluginDiagnosticCache
	if catalog == nil || requestedRevision == 0 || requestedRevision != catalog.Revision || target < 1 || target > len(catalog.Functions) {
		h.pluginDiagnosticMu.RUnlock()
		return Result{Status: "unavailable"}
	}
	revision := catalog.Revision
	h.pluginDiagnosticMu.RUnlock()
	payload, _ := json.Marshal(map[string]any{"revision": revision, "slot": target})
	// Connection checks may use the package's bounded 50-second handler.
	client := *h.Client
	client.Timeout = 60 * time.Second
	local := &LocalHost{Options: h.Options, Client: &client}
	v, status, err := local.http(ctx, "POST", h.api()+"/api/v1/admin/support/check", payload, "application/json")
	if status == 409 {
		return Result{Status: "unavailable"}
	}
	if status == 404 || status == 405 {
		return Result{Status: "unsupported"}
	}
	if err != nil || status != 200 {
		return Result{Status: "unavailable"}
	}
	var result Result
	b, _ := json.Marshal(v)
	if strict(b, &result) != nil || !h.ValidPluginDiagnosticResult(target, result) {
		return Result{Status: "failed"}
	}
	return result
}

func (h *LocalHost) ValidPluginDiagnosticResult(target int, result Result) bool {
	h.pluginDiagnosticMu.RLock()
	defer h.pluginDiagnosticMu.RUnlock()
	catalog := h.pluginDiagnosticCache
	if catalog == nil || target < 1 || target > len(catalog.Functions) {
		return len(result.Metrics) == 0 && validResult(Tool{}, result)
	}
	return validResult(Tool{Metrics: catalog.Functions[target-1].Metrics}, result)
}
