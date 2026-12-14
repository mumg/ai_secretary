package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/mcpclient"
)

func TestMCPAgentInitializeReturnsCurrentAIInstructions(t *testing.T) {
	s := testServer(t)
	record := M(call(t, s, "POST", "/api/v1/admin/mcp-clients", M{"label": "Учебный клиент"}, 201).(map[string]any))
	initialize := func(token string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, mcpAgentPath, strings.NewReader(
			`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json, text/event-stream")
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		s.ServeHTTP(response, request)
		return response
	}
	for _, rules := range []string{"Правила первого учебного сеанса.", "Правила второго учебного сеанса.", ""} {
		call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"ai_instructions": rules}}, 200)
		response := initialize(str(record, "token"))
		var body M
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &body) != nil {
			t.Fatalf("initialize failed: %d %s", response.Code, response.Body)
		}
		want := mcpAgentInstructions
		if rules != "" {
			want += "\n\n# Инструкции AI владельца\n\n" + rules
		}
		if str(obj(body, "result"), "instructions") != want {
			t.Fatalf("initialize did not publish the current instructions: %v", body)
		}
	}
	if unauthorized := initialize(""); unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated initialize returned %d", unauthorized.Code)
	}
}

func TestMCPAgentPublishesOfficeDraftContracts(t *testing.T) {
	var tools []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &tools))
	for name, fields := range map[string][]string{
		"create_presentation": {"slides"}, "inspect_presentation_slide": {"resource_id", "slide_number"},
		"get_presentation_slide": {"resource_id", "slide_number"}, "put_presentation_slide": {"resource_id", "slide_number", "slide_revision", "slide"},
		"save_presentation": {"resource_id", "filename", "draft_revision"}, "preview_presentation": {"resource_id", "draft_revision"},
	} {
		published := mcpAgentArgumentSchema(obj(chatCatalogTool(tools, name), "input_schema"))
		if !slices.Equal(stringsArray(published["required"]), fields) || published["anyOf"] != nil {
			t.Fatalf("%s publishes unexpected arguments: %v", name, published["required"])
		}
		for _, field := range fields {
			if obj(published, "properties")[field] == nil {
				t.Fatalf("%s lost the required field %s", name, field)
			}
		}
	}
}

func TestMCPAgentPreservesReferencesInPublishedAlternatives(t *testing.T) {
	contract := toolObject(M{"inline": M{"$ref": "#/$defs/text"}, "saved": M{"type": "integer"}}, "kind")
	obj(contract, "properties")["kind"] = M{"const": "sample"}
	contract["$defs"] = M{"text": M{"type": "string", "minLength": 2}}
	contract["anyOf"] = []M{{"required": []string{"inline"}}, {"required": []string{"saved"}}}
	published := toolObject(M{"arguments": mcpAgentArgumentSchema(contract)}, "arguments")
	for _, args := range []M{{"kind": "sample", "inline": "test"}, {"kind": "sample", "inline": "x"}, {"kind": "sample", "saved": 1}, {"kind": "sample"}, {"saved": 1}} {
		if workflowValidateSchema(contract, args) != workflowValidateSchema(published, M{"arguments": args}) {
			t.Fatal("publishing the schema changed validation", args)
		}
	}
}

func TestMCPAgentSkillResourceHandoff(t *testing.T) {
	s := testServer(t)
	const resource = "references/guide.md"
	const asset = "assets/example.txt"
	payload := strings.Repeat("Учебные данные\n", 1400) + "Конец\n"
	installSkill(t, s, skillArchive(t, map[string][]byte{
		"SKILL.md": []byte("---\nname: synthetic-guide\ndescription: Synthetic method\nmetadata:\n  secretary:\n    required_resources: [references/guide.md]\n---\n# Guide\n"),
		resource:   []byte("Учебная памятка"),
		asset:      []byte(payload),
	}), "", 201)
	remote := httptest.NewServer(s)
	t.Cleanup(remote.Close)
	record := M(call(t, s, "POST", "/api/v1/admin/mcp-clients", M{"label": "Учебный клиент"}, 201).(map[string]any))
	client, err := mcpclient.Connect(t.Context(), mcpclient.Config{
		Endpoint: remote.URL + mcpAgentPath, Transport: "streamable_http", AuthMode: "bearer", Token: str(record, "token"), Timeout: 5 * time.Second,
	}, "test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	invoke := func(name string, args M, wantError bool) M {
		t.Helper()
		result, err := client.Call(t.Context(), name, args)
		if err != nil || boolean(result, "isError") != wantError {
			t.Fatalf("%s returned the wrong outcome: %v, %v", name, result, err)
		}
		return obj(result, "structuredContent")
	}
	space := invoke("workspace.open", M{"title": "Учебная область"}, false)
	workspace := space["workspace_id"]
	bad := invoke("skills.read_file", M{"workspace_id": workspace, "arguments": M{"file_id": resource}}, true)
	if bad["code"] != "invalid_arguments" || !strings.Contains(str(bad, "message"), "files[].id") {
		t.Fatal("path received an unclear response", bad)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM mcp_agent_calls WHERE workspace_id=$1", workspace), "n") != 0 {
			t.Fatal("invalid resource request was queued")
		}
	})
	readRaw := func(name string, args M, wantID, wantText string) M {
		t.Helper()
		result, err := client.Call(t.Context(), name, M{"workspace_id": workspace, "arguments": args})
		if err != nil || boolean(result, "isError") {
			t.Fatalf("MCP skill read %s failed: %v", name, err)
		}
		content := workflowRecords(result["content"])
		metadata := obj(result, "structuredContent")
		if len(content) != 1 || content[0]["type"] != "text" || content[0]["text"] != wantText ||
			metadata["id"] != wantID || metadata["text"] != nil || metadata["instructions"] != nil ||
			metadata["execution_id"] != nil || metadata["state"] != nil {
			t.Fatalf("expected %s to return its source text directly", name)
		}
		return metadata
	}
	skill := readRaw("skills.read", M{"skill_id": "synthetic-guide"}, "synthetic-guide", "# Guide")
	required := workflowRecords(skill["required_resources"])
	if len(required) != 1 || required[0]["path"] != resource {
		t.Fatal("the requested reading step is missing", required)
	}
	next := obj(required[0], "read_call")
	if next["tool_id"] != "skills.read_file" || !validUUID(str(obj(next, "arguments"), "file_id")) {
		t.Fatal("the requested reading step has invalid arguments", next)
	}
	resourceArgs := obj(next, "arguments")
	readRaw(str(next, "tool_id"), resourceArgs, str(resourceArgs, "file_id"), "Учебная памятка")
	var assetID string
	for _, file := range workflowRecords(skill["files"]) {
		if file["path"] == asset {
			assetID = str(file, "id")
		}
	}
	if !validUUID(assetID) {
		t.Fatal("skill file not listed")
	}
	if file := readRaw("skills.read_file", M{"file_id": assetID}, assetID, payload); file["next_offset"] != nil {
		t.Fatal("default read should return the entire text")
	}
	runes := []rune(payload)
	if file := readRaw("skills.read_file", M{"file_id": assetID, "offset": 2, "limit": 10}, assetID, string(runes[2:12])); num(file, "next_offset") != 12 {
		t.Fatal("expected a Unicode continuation offset")
	}
	if file := readRaw("skills.read_file", M{"file_id": assetID, "limit": 20000}, assetID, string(runes[:20000])); num(file, "next_offset") != 20000 {
		t.Fatal("explicit length should not be capped by MCP")
	}
	policyJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM mcp_agent_calls WHERE workspace_id=$1 AND tool_id IN ('core.skills.read','core.skills.read_file')", workspace), "n") != 0 {
			t.Fatal("direct skill reads must not enter the execution queue")
		}
	})
	upload := invoke("secretary.file.put", M{"workspace_id": workspace, "filename": "sample.txt", "base64": base64.StdEncoding.EncodeToString([]byte(payload))}, false)
	for _, fileID := range []any{assetID, upload["id"]} {
		for _, offset := range []int{0, 1, len(payload)} {
			metadata := invoke("secretary.file.read", M{"workspace_id": workspace, "file_id": fileID, "offset": offset}, false)
			if metadata["base64"] != nil || metadata["file_id"] != fileID || int(num(metadata, "size_bytes")) != len(payload) {
				t.Fatalf("unexpected file metadata for %v at %d", fileID, offset)
			}
			request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, remote.URL+str(metadata, "download_url"), nil)
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Authorization", "Bearer "+str(record, "token"))
			response, err := remote.Client().Do(request)
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(response.Body)
			response.Body.Close()
			if err != nil || response.StatusCode != http.StatusOK || string(data) != payload[offset:] {
				t.Fatalf("HTTP download %v at %d: HTTP %d, %d bytes, %v", fileID, offset, response.StatusCode, len(data), err)
			}
		}
	}
}

func TestMCPAgentInvokesCatalogWithoutLocalChatPlanner(t *testing.T) {
	s := testServer(t)
	var pluginCalls atomic.Int64
	source := syntheticMCP(t, nil, &pluginCalls)
	mcpCheckedSource(t, s, source.URL)
	memoryFixture(t, s, "Учебная карточка", "SYNTHETICMCP77", "ACTIVE", nil, nil)
	remote := httptest.NewServer(s)
	t.Cleanup(remote.Close)

	unauthorized := httptest.NewRecorder()
	s.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodPost, mcpAgentPath, strings.NewReader("{}")))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated MCP request got %d", unauthorized.Code)
	}
	makeClient := func(label string) (M, *mcpclient.Session) {
		record := M(call(t, s, "POST", "/api/v1/admin/mcp-clients", M{"label": label}, 201).(map[string]any))
		session, err := mcpclient.Connect(t.Context(), mcpclient.Config{
			Endpoint: remote.URL + mcpAgentPath, Transport: "streamable_http", AuthMode: "bearer",
			Token: str(record, "token"), Timeout: 5 * time.Second,
		}, "test")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(session.Close)
		return record, session
	}
	record, client := makeClient("Учебный клиент")
	_, other := makeClient("Другой учебный клиент")
	tool := func(client *mcpclient.Session, name string, args M, wantError bool) M {
		result, err := client.Call(t.Context(), name, args)
		if err != nil || boolean(result, "isError") != wantError {
			t.Fatalf("%s returned the wrong outcome: %v, %v", name, result, err)
		}
		return obj(result, "structuredContent")
	}

	tools, err := client.Tools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, item := range tools {
		names[item.Name] = true
		if strings.HasPrefix(item.Name, "core.") || strings.HasPrefix(item.Name, "secretary.workspace.") || strings.HasPrefix(item.Name, "secretary.tool.") {
			t.Fatalf("MCP catalog published a legacy name: %s", item.Name)
		}
	}
	plugin := mcpCatalogTools(t, s)[0]
	pluginName := mcpAgentToolName(str(plugin, "id"))
	if !strings.HasPrefix(pluginName, "tool.") {
		t.Fatalf("MCP did not use the tool prefix for %s", pluginName)
	}
	for _, name := range []string{"workspace.open", "memory.search", "skills.read", "skills.read_file", "ai_instructions.append", pluginName} {
		if !names[name] {
			t.Fatalf("MCP catalog omitted %s", name)
		}
	}
	if names["tools.search"] {
		t.Fatal("MCP must publish tool descriptions directly")
	}
	chat := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"title": "Учебный чат"}, 201).(map[string]any))
	space := tool(client, "workspace.open", M{"title": "Учебная область"}, false)
	workspaceID := str(space, "workspace_id")
	sessions := call(t, s, "GET", "/api/v1/chat/sessions?include_objects=true", nil, 200).([]any)
	if len(sessions) != 1 || M(sessions[0].(map[string]any))["id"] != chat["id"] {
		t.Fatal("Chat picker must only list the user conversation")
	}
	call(t, s, "GET", "/api/v1/chat/sessions/"+workspaceID, nil, 404)
	call(t, s, "GET", "/librechat/api/messages/"+workspaceID, nil, 404)
	if requests := call(t, s, "GET", "/api/v1/chat/requests", nil, 200).([]any); len(requests) != 0 {
		t.Fatal("MCP workspace anchor appeared in chat history")
	}
	worker, stopWorker := context.WithCancel(t.Context())
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		idle := time.NewTicker(20 * time.Millisecond)
		defer idle.Stop()
		for worker.Err() == nil {
			if s.processWorkflowStep(worker, "") || s.dispatchMCPTools(worker) {
				continue
			}
			select {
			case <-worker.Done():
			case <-idle.C:
			}
		}
	}()
	defer func() { stopWorker(); <-workerDone }()
	args := M{"workspace_id": space["workspace_id"], "call_key": strings.Repeat("memory-lookup-", 250), "arguments": M{"query": "SYNTHETICMCP77"}}
	run := tool(client, "memory.search", args, false)
	if run["state"] != "COMPLETED" || run["tool_id"] != "memory.search" || !boolean(run, "terminal") || len(workflowRecords(obj(run, "result")["items"])) != 1 {
		t.Fatal("memory tool should return the completed result in the original call", run)
	}
	retry := tool(client, "memory.search", args, false)
	if retry["execution_id"] != run["execution_id"] || !boolean(retry, "reused") || retry["state"] != "COMPLETED" {
		t.Fatal("request replay did not reuse the execution")
	}
	foreign := tool(other, "secretary.execution.read", M{"execution_id": run["execution_id"]}, true)
	if foreign["code"] != "not_found" {
		t.Fatal("foreign execution was not hidden", foreign)
	}

	result := tool(client, "secretary.execution.read", M{"execution_id": run["execution_id"]}, false)
	if result["state"] != "COMPLETED" || len(workflowRecords(obj(result, "result")["items"])) != 1 {
		t.Fatal("memory tool did not deliver its structured result", result)
	}

	result = tool(client, pluginName, M{"workspace_id": space["workspace_id"], "arguments": M{"key": "test"}}, false)
	if result["state"] != "COMPLETED" || pluginCalls.Load() != 1 || obj(obj(result, "result"), "structuredContent")["value"] != "synthetic-mcp-result" {
		t.Fatal("direct plugin invocation did not return its actual result", result)
	}

	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS n FROM llm_recent_requests WHERE request_type LIKE 'chat_%'`), "n") != 0 {
			t.Fatal("MCP invocation triggered the local chat model")
		}
	})
	call(t, s, "DELETE", "/api/v1/admin/mcp-clients/"+str(record, "id"), nil, 204)
	req := httptest.NewRequest(http.MethodPost, mcpAgentPath, strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+str(record, "token"))
	denied := httptest.NewRecorder()
	s.ServeHTTP(denied, req)
	if denied.Code != http.StatusUnauthorized {
		t.Fatalf("revoked MCP token got %d", denied.Code)
	}
}
