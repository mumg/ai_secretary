package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func syntheticMCP(t *testing.T, unknown *atomic.Bool, calls *atomic.Int64) *httptest.Server {
	t.Helper()
	sdk := mcp.NewServer(&mcp.Implementation{Name: "synthetic-records", Version: "1"}, nil)
	sdk.AddTool(&mcp.Tool{Name: "lookup", Title: "Synthetic MCP lookup", Description: "Lookup synthetic MCP records", InputSchema: map[string]any(toolObject(M{"key": M{"type": "string"}}, "key"))}, func(ctx context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		calls.Add(1)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "synthetic MCP result"}}, StructuredContent: map[string]any{"value": "synthetic-mcp-result"}}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return sdk }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-mcp-secret" {
			http.Error(w, "synthetic-mcp-secret", 401)
			return
		}
		if unknown != nil && unknown.Load() && r.Method == "POST" {
			raw, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(strings.NewReader(string(raw)))
			var message M
			_ = json.Unmarshal(raw, &message)
			if message["method"] == "tools/call" {
				calls.Add(1)
				c, _, _ := w.(http.Hijacker).Hijack()
				_ = c.Close()
				return
			}
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(remote.Close)
	return remote
}

func mcpSourcePayload(id, endpoint string) M {
	return M{"id": id, "label": "Synthetic MCP source", "source_type": "mcp", "enabled": true, "settings": M{"endpoint": endpoint, "transport": "streamable_http", "auth_mode": "bearer", "timeout_seconds": 5}, "credential": "synthetic-mcp-secret", "tag_ids": []string{}}
}
func mcpCatalogTools(t *testing.T, s *Server) []M {
	t.Helper()
	items := workflowRecords(M(call(t, s, "GET", "/api/v1/tools", nil, 200).(map[string]any))["items"])
	result := []M{}
	for _, item := range items {
		if strings.HasPrefix(str(item, "id"), "mcp:") {
			result = append(result, item)
		}
	}
	return result
}
func mcpCheckedSource(t *testing.T, s *Server, endpoint string) M {
	t.Helper()
	payload := mcpSourcePayload("synthetic_mcp", endpoint)
	call(t, s, "POST", "/api/v1/admin/sources", payload, 201)
	call(t, s, "POST", "/api/v1/admin/sources/synthetic_mcp/test", M{}, 200)
	return payload
}

func TestMCPSourceCatalogLifecycleAndCredentialIsolation(t *testing.T) {
	var calls atomic.Int64
	remote := syntheticMCP(t, nil, &calls)
	s := testServer(t)
	payload := mcpCheckedSource(t, s, remote.URL)
	sources := call(t, s, "GET", "/api/v1/admin/sources", nil, 200)
	raw := string(workflowJSON(sources))
	if strings.Contains(raw, "synthetic-mcp-secret") || strings.Contains(raw, "credential_encrypted") {
		t.Fatal("source response exposes credentials")
	}
	if !strings.Contains(raw, `"tool_count":1`) || !strings.Contains(raw, "synthetic-records") {
		t.Fatal("missing discovery metadata", raw)
	}
	tools := mcpCatalogTools(t, s)
	if len(tools) != 1 || str(tools[0], "source_id") != "synthetic_mcp" || !boolean(tools[0], "side_effects") || boolean(tools[0], "idempotent") || !workflowValidateSchema(obj(tools[0], "input_schema"), M{"key": "test"}) {
		t.Fatal("bad MCP contract", tools)
	}
	if !strings.Contains(str(tools[0], "name"), "(lookup)") {
		t.Fatal("technical MCP name missing from searchable contract")
	}
	if calls.Load() != 0 {
		t.Fatal("configuration or catalog called tools")
	}
	// Names are scoped by source, not by the remote tool name.
	second := mcpSourcePayload("synthetic_mcp_other", remote.URL)
	call(t, s, "POST", "/api/v1/admin/sources", second, 201)
	s.syncMCPCatalog(context.Background())
	tools = mcpCatalogTools(t, s)
	if len(tools) != 2 || tools[0]["id"] == tools[1]["id"] {
		t.Fatal("source namespaces collide", tools)
	}
	delete(payload, "credential")
	obj(payload, "settings")["endpoint"] = remote.URL + "/replacement"
	call(t, s, "PUT", "/api/v1/admin/sources/synthetic_mcp", payload, 422)
	obj(payload, "settings")["endpoint"] = remote.URL
	payload["enabled"] = false
	call(t, s, "PUT", "/api/v1/admin/sources/synthetic_mcp", payload, 200)
	if len(mcpCatalogTools(t, s)) != 1 {
		t.Fatal("disabled tools remained visible")
	}
	payload["enabled"] = true
	payload["credential"] = "synthetic-rotated-secret"
	call(t, s, "PUT", "/api/v1/admin/sources/synthetic_mcp", payload, 200)
	if len(mcpCatalogTools(t, s)) != 1 {
		t.Fatal("rotated credential retained old catalog")
	}
	failed := M(call(t, s, "POST", "/api/v1/admin/sources/synthetic_mcp/test", M{}, 502).(map[string]any))
	if strings.Contains(str(failed, "detail"), "synthetic-mcp-secret") {
		t.Fatal("auth error exposes upstream body")
	}
	call(t, s, "DELETE", "/api/v1/admin/sources/synthetic_mcp_other", nil, 204)
	if len(mcpCatalogTools(t, s)) != 0 {
		t.Fatal("deleted source remained visible")
	}
	policyJob(t, s, func(q *request) {
		if len(q.wfRows(`SELECT id FROM wf_sessions WHERE id='mcp-tools:synthetic_mcp_other'`)) != 0 {
			t.Error("deleted catalog remains")
		}
	})
}

func TestMCPToolDurableExecutionSimulationAndUnknownOutcome(t *testing.T) {
	var calls atomic.Int64
	var unknown atomic.Bool
	remote := syntheticMCP(t, &unknown, &calls)
	s := testServer(t)
	payload := mcpCheckedSource(t, s, remote.URL)
	tool := mcpCatalogTools(t, s)[0]
	g := workflowLinear([]string{"core.trigger", str(tool, "id"), "core.finish"})
	g.Nodes[1].Parameters = M{"key": "synthetic-key"}
	runID := startStandaloneToolRun(t, s, g)
	s.drainWorkflow(context.Background(), runID)
	if calls.Load() != 0 {
		t.Fatal("tool executed before durable dispatch")
	}
	if !s.dispatchMCPTools(context.Background()) {
		t.Fatal("no MCP dispatch")
	}
	s.drainWorkflow(context.Background(), runID)
	run := M(call(t, s, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any))
	if run["state"] != "COMPLETED" || obj(obj(obj(obj(run, "output"), "context"), "tool_result"), "structuredContent")["value"] != "synthetic-mcp-result" || calls.Load() != 1 {
		t.Fatal("MCP receipt not persisted", run["state"], run["error"], run["steps"])
	}
	if s.dispatchMCPTools(context.Background()) || calls.Load() != 1 {
		t.Fatal("completed action repeated")
	}
	// Simulation never connects or calls; schemas and workflow pins still apply.
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic MCP simulation"}, 201).(map[string]any))
	id := workflowTestDefinition(t, s, g)
	simulation := M(call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"]}, 202).(map[string]any))
	s.drainWorkflow(context.Background(), str(simulation, "id"))
	sim := M(call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(simulation, "id"), nil, 200).(map[string]any))
	if sim["state"] != "COMPLETED" || calls.Load() != 1 {
		t.Fatal("simulation executed MCP", sim["state"])
	}
	unknown.Store(true)
	uncertain := startStandaloneToolRun(t, s, g)
	s.drainWorkflow(context.Background(), uncertain)
	s.dispatchMCPTools(context.Background())
	var step M
	policyJob(t, s, func(q *request) {
		step = q.wfOne(`SELECT * FROM wf_steps WHERE run_id=$1 AND node_id='step-1'`, uncertain)
	})
	if step["state"] != "WAITING_EFFECT" || calls.Load() != 2 {
		t.Fatal("unknown MCP call was retried or lost", step["state"], calls.Load())
	}
	restarted := New(s.Pool, s.Config, s.Version)
	restarted.dispatchMCPTools(context.Background())
	if calls.Load() != 2 {
		t.Fatal("restart repeated uncertain tool call")
	}
	unknown.Store(false)
	call(t, s, "POST", "/api/v1/admin/workflow-steps/"+str(step, "id")+"/resolve", M{"resolution": "not_performed"}, 200)
	s.dispatchMCPTools(context.Background())
	s.drainWorkflow(context.Background(), uncertain)
	if calls.Load() != 3 {
		t.Fatal("explicit reconciliation did not release action", calls.Load())
	}
	queued := startStandaloneToolRun(t, s, g)
	s.drainWorkflow(context.Background(), queued)
	payload["enabled"] = false
	call(t, s, "PUT", "/api/v1/admin/sources/synthetic_mcp", payload, 200)
	s.dispatchMCPTools(context.Background())
	policyJob(t, s, func(q *request) {
		step = q.wfOne(`SELECT * FROM wf_steps WHERE run_id=$1 AND node_id='step-1'`, queued)
	})
	if step["state"] != "FAILED" || calls.Load() != 3 {
		t.Fatal("disabled MCP source executed queued action", step["state"])
	}
}

func TestMCPToolDiscoveredByLLMChat(t *testing.T) {
	var calls atomic.Int64
	remote := syntheticMCP(t, nil, &calls)
	s := testServer(t)
	mcpCheckedSource(t, s, remote.URL)
	toolID := str(mcpCatalogTools(t, s)[0], "id")
	var seen atomic.Bool
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		observations := workflowRecords(input["observations"])
		if len(observations) == 0 {
			return M{"action": "search", "query": toolID}
		}
		if len(observations) == 1 {
			for _, tool := range workflowRecords(input["native_tool_declarations"]) {
				function := obj(tool, "function")
				if function["name"] == chatToolWireName(toolID) && str(function, "description") != "" && workflowValidateSchema(obj(function, "parameters"), M{"key": "synthetic-key"}) {
					seen.Store(true)
				}
			}
			return M{"action": "call", "tool_id": toolID, "arguments": M{"key": "synthetic-key"}}
		}
		result := obj(observations[len(observations)-1], "result")
		if obj(result, "structuredContent")["value"] != "synthetic-mcp-result" {
			t.Error("LLM did not receive MCP result", result)
		}
		return M{"action": "answer", "answer": "Получен результат тестового MCP-сервера."}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Вызови поиск тестовой записи через подключённый MCP-сервер"}, 202).(map[string]any))
	s.processChat(context.Background())
	for i := 0; i < 8; i++ {
		pumpToolWorkflow(t, s, 12)
		// MCP actions require the concrete host-owned approval even when the
		// remote catalog describes a lookup as read-only.
		execution := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id")+"/execution", nil, 200).(map[string]any))
		for _, review := range workflowRecords(execution["reviews"]) {
			call(t, s, "POST", "/api/v1/review/"+str(review, "id")+"/decision", M{"status": "APPROVED", "revision": review["revision"]}, 200)
		}
		s.dispatchMCPTools(context.Background())
	}
	result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if result["status"] != "COMPLETED" || !seen.Load() || calls.Load() != 1 {
		t.Fatal("MCP missing from chat tool cycle", result["status"], result["error"], seen.Load(), calls.Load())
	}
}

func TestMCPReviewCancellationAndAbandonedClaim(t *testing.T) {
	var calls atomic.Int64
	remote := syntheticMCP(t, nil, &calls)
	s := testServer(t)
	mcpCheckedSource(t, s, remote.URL)
	g := workflowLinear([]string{"core.trigger", str(mcpCatalogTools(t, s)[0], "id"), "core.finish"})
	g.Nodes[1].Parameters = M{"key": "synthetic-key"}
	g.Nodes[1].Settings = M{"require_review": true}
	runID := startStandaloneToolRun(t, s, g)
	s.drainWorkflow(context.Background(), runID)
	s.dispatchMCPTools(context.Background())
	var review M
	policyJob(t, s, func(q *request) {
		review = q.wfOne(`SELECT * FROM wf_reviews WHERE run_id=$1 AND state='PENDING'`, runID)
	})
	if calls.Load() != 0 {
		t.Fatal("MCP ran before approval")
	}
	call(t, s, "POST", "/api/v1/review/"+str(review, "id")+"/decision", M{"status": "APPROVED", "revision": review["revision"]}, 200)
	s.drainWorkflow(context.Background(), runID)
	s.dispatchMCPTools(context.Background())
	s.drainWorkflow(context.Background(), runID)
	if calls.Load() != 1 {
		t.Fatal("approved MCP call did not run exactly once")
	}
	g.Nodes[1].Settings = M{}
	cancelled := startStandaloneToolRun(t, s, g)
	s.drainWorkflow(context.Background(), cancelled)
	call(t, s, "POST", "/api/v1/admin/workflow-runs/"+cancelled+"/cancel", M{}, 200)
	s.dispatchMCPTools(context.Background())
	if calls.Load() != 1 {
		t.Fatal("cancelled MCP call executed")
	}
	abandoned := startStandaloneToolRun(t, s, g)
	s.drainWorkflow(context.Background(), abandoned)
	policySQL(t, s, `UPDATE wf_steps SET operation=jsonb_set(operation,'{status}','"SENDING"'),lease_token=$2,lease_until=now()-interval '1 second' WHERE run_id=$1 AND node_id='step-1'`, abandoned, newID())
	restarted := New(s.Pool, s.Config, s.Version)
	restarted.processWorkflowStep(context.Background(), abandoned)
	restarted.dispatchMCPTools(context.Background())
	policyJob(t, s, func(q *request) {
		if q.wfOne(`SELECT state FROM wf_steps WHERE run_id=$1 AND node_id='step-1'`, abandoned)["state"] != "WAITING_EFFECT" {
			t.Error("abandoned claim not reconciled")
		}
	})
	if calls.Load() != 1 {
		t.Fatal("abandoned MCP call repeated after restart")
	}
}

func TestMCPUncredentialedSourceAndContractChange(t *testing.T) {
	var calls atomic.Int64
	sdk := mcp.NewServer(&mcp.Implementation{Name: "synthetic-public", Version: "1"}, nil)
	install := func(description string) {
		sdk.AddTool(&mcp.Tool{Name: "raw_blob_v2", Title: "Stored data", Description: description, InputSchema: map[string]any(toolObject(M{}))}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			calls.Add(1)
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "synthetic result"}}}, nil
		})
	}
	install("First synthetic contract")
	remote := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return sdk }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	defer remote.Close()
	s := testServer(t)
	payload := mcpSourcePayload("synthetic_public", remote.URL)
	obj(payload, "settings")["auth_mode"] = "none"
	delete(payload, "credential")
	saved := M(call(t, s, "POST", "/api/v1/admin/sources", payload, 201).(map[string]any))
	if boolean(saved, "credential_configured") || !sourceWizardConfigured(saved, "") {
		t.Fatal("public MCP requires a token")
	}
	call(t, s, "POST", "/api/v1/admin/sources/synthetic_public/test", M{}, 200)
	tool := mcpCatalogTools(t, s)[0]
	search := M(call(t, s, "GET", "/api/v1/tools/search?q=raw_blob_v2", nil, 200).(map[string]any))
	if found := workflowRecords(search["items"]); len(found) == 0 || found[0]["id"] != tool["id"] {
		t.Fatal("exact remote name not discoverable", search)
	}
	g := workflowLinear([]string{"core.trigger", str(tool, "id"), "core.finish"})
	g.Nodes[1].Parameters = M{}
	runID := startStandaloneToolRun(t, s, g)
	s.drainWorkflow(context.Background(), runID)
	install("Changed synthetic contract")
	s.dispatchMCPTools(context.Background())
	policyJob(t, s, func(q *request) {
		if q.wfOne(`SELECT state FROM wf_steps WHERE run_id=$1 AND node_id='step-1'`, runID)["state"] != "FAILED" {
			t.Error("changed remote contract executed")
		}
	})
	if calls.Load() != 0 {
		t.Fatal("contract changed before preflight but call still ran")
	}
	call(t, s, "POST", "/api/v1/admin/sources/synthetic_public/test", M{}, 200)
	newRun := startStandaloneToolRun(t, s, g)
	s.drainWorkflow(context.Background(), newRun)
	s.dispatchMCPTools(context.Background())
	if calls.Load() != 1 {
		t.Fatal("refreshed contract did not execute")
	}
}

func TestMCPSchemasRejectRemoteReferences(t *testing.T) {
	if mcpLocalSchema(map[string]any{"type": "object", "properties": map[string]any{"key": map[string]any{"$ref": "https://schema.example.test/private"}}}) {
		t.Fatal("remote schema reference allowed")
	}
	if !mcpLocalSchema(map[string]any{"type": "object", "$defs": map[string]any{"key": map[string]any{"type": "string"}}, "properties": map[string]any{"key": map[string]any{"$ref": "#/$defs/key"}}}) {
		t.Fatal("local schema rejected")
	}
}
