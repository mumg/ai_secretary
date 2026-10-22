package support

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestPluginCatalogAndChecksArePagedBoundAndSchemaClosed(t *testing.T) {
	ctx := context.Background()
	functions := []DiagnosticFunction{}
	for i := 0; i < 6; i++ {
		functions = append(functions, DiagnosticFunction{Slot: i + 1, SourceSlot: 1, PackageID: "synthetic_package", PackageVersion: "1.0.0", ID: "check_" + strconv.Itoa(i), Name: "Synthetic check", LLMInstructions: "Read the numeric counter. Never request message contents.", Metrics: []string{"pending"}})
	}
	revision := uint64(1)
	poison := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/admin/support/functions" {
			json.NewEncoder(w).Encode(pluginDiagnosticCatalog{Version: 1, Revision: revision, Functions: functions})
			return
		}
		if r.URL.Path != "/api/v1/admin/support/check" || r.Method != "POST" {
			t.Error("unexpected diagnostic request")
			w.WriteHeader(404)
			return
		}
		var input struct {
			Revision uint64 `json:"revision"`
			Slot     int    `json:"slot"`
		}
		json.NewDecoder(r.Body).Decode(&input)
		if input.Revision != revision {
			w.WriteHeader(409)
			return
		}
		if input.Slot < 1 || input.Slot > 6 {
			t.Error("invalid slot sent")
		}
		metrics := map[string]any{"pending": 3}
		if poison {
			metrics["private_message"] = 1
		}
		json.NewEncoder(w).Encode(map[string]any{"status": "ok", "metrics": metrics})
	}))
	defer server.Close()
	h := NewLocalHost(fixtureDir(t), fixtureDir(t))
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	h.Options.APIPort, _ = strconv.Atoi(port)
	e := &Engine{Host: h, Audit: &memoryAudit{}}
	call := func(id uint64, tool string, args Arguments) Response {
		t.Helper()
		r, err := e.Execute(ctx, command(id, tool, args))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	page := call(1, "plugin_catalog", Arguments{})
	if len(page.Functions) != 4 || page.Result.Metrics["has_more"] != 1 {
		t.Fatal("unbounded or missing catalog page")
	}
	page = call(2, "plugin_catalog", Arguments{Target: 1})
	if len(page.Functions) != 2 || page.Result.Metrics["has_more"] != 0 {
		t.Fatal("wrong final page")
	}
	if r := call(3, "plugin_check", Arguments{Target: 1, Revision: 1}); r.Result.Metrics["pending"] != 3 {
		t.Fatal("valid diagnostic failed", r)
	}
	poison = true
	if r := call(4, "plugin_check", Arguments{Target: 1, Revision: 1}); r.Result.Status != "failed" || len(r.Result.Metrics) != 0 {
		t.Fatal("private metric escaped core projection")
	}
	poison = false
	revision = 2
	if r := call(5, "plugin_check", Arguments{Target: 1, Revision: 1}); r.Result.Status != "unavailable" {
		t.Fatal("stale catalog used")
	}
	call(6, "plugin_catalog", Arguments{})
	if r := call(7, "plugin_check", Arguments{Target: 1, Revision: 1}); r.Result.Status != "unavailable" {
		t.Fatal("old model selection rebound to new catalog")
	}
	if r := call(8, "plugin_check", Arguments{Target: 1, Revision: 2}); r.Result.Status != "ok" {
		t.Fatal("refreshed catalog failed")
	}
	if r := call(9, "plugin_check", Arguments{Target: 1, Revision: 2, Apply: true}); r.Result.Status != "invalid_request" {
		t.Fatal("read-only check allowed mutation")
	}
	functions[0].LLMInstructions = strings.Repeat("x", 1025)
	if r := call(10, "plugin_catalog", Arguments{}); r.Result.Status != "failed" || len(r.Functions) > 0 {
		t.Fatal("oversized instructions exported")
	}
	for _, r := range []Response{page, call(11, "plugin_check", Arguments{Target: 1})} {
		raw, _ := json.Marshal(r)
		if len(raw) > MaxPacket/2 {
			t.Fatal("catalog response exceeds encrypted packet")
		}
	}
}
