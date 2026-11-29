package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mumg/ai_secretary/backend/internal/chatharness"
)

func TestHarnessAdvertisesRequiredPresentationArguments(t *testing.T) {
	var declarations []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &declarations))
	for name, expected := range map[string][]string{
		"create_presentation": {"slides"}, "inspect_presentation_slide": {"resource_id", "slide_number"},
		"get_presentation_slide": {"resource_id", "slide_number"}, "put_presentation_slide": {"resource_id", "slide_number", "slide_revision", "slide"},
		"save_presentation": {"resource_id", "filename", "draft_revision"}, "preview_presentation": {"resource_id", "draft_revision"},
	} {
		declaration := chatCatalogTool(declarations, name)
		item := M{"id": "office:" + name, "input_schema": obj(declaration, "input_schema")}
		host := secretaryHarnessTurn{tools: map[string]M{}}
		registered := host.register([]M{item}, false)
		if len(registered) != 1 || !strings.HasPrefix(registered[0].Name, "office_") || !nativeToolName.MatchString(registered[0].Name) ||
			!slices.Equal(stringsArray(registered[0].InputSchema["required"]), expected) {
			t.Fatalf("%s lost its required arguments: %v", name, registered)
		}
	}
}

func TestHarnessFinalizesAfterRepeatedInvalidCalls(t *testing.T) {
	s := testServer(t)
	const answer = "Инструмент не получил идентификатор записи."
	var attempts atomic.Int32
	var finalRequests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		var item M
		tools := workflowRecords(payload["tools"])
		memoryDeclared := slices.ContainsFunc(tools, func(tool M) bool { return tool["name"] == "memory_read" })
		if memoryDeclared {
			item = M{"type": "function_call", "name": "memory_read",
				"call_id": fmt.Sprintf("call_%d", attempts.Add(1)), "arguments": "{}"}
		} else if len(tools) > 0 {
			item = M{"type": "function_call", "name": "tools_search",
				"call_id": "discover_memory", "arguments": `{"query":"memory.read"}`}
		} else {
			finalRequests.Add(1)
			item = M{"type": "message", "role": "assistant", "content": []M{{"type": "output_text", "text": answer}}}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\ndata: %s\n\n",
			workflowJSON(M{"type": "response.output_item.done", "item": item}),
			workflowJSON(M{"type": "response.completed", "response": M{}}))
	}))
	t.Cleanup(upstream.Close)
	s.chatHarness = chatharness.New(chatharness.Config{BaseURL: upstream.URL, Model: "test"})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	request := M(call(t, s, "POST", "/api/v1/chat/requests", M{
		"session_id": session["id"], "query": "Проверь учебную запись",
	}, 202).(map[string]any))
	admitPersistedNativeChat(t, s, request)
	pumpToolWorkflow(t, s, 16)
	result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(request, "id"), nil, 200).(map[string]any))
	if attempts.Load() != 3 || finalRequests.Load() != 1 || result["status"] != "COMPLETED" || result["answer"] != answer {
		t.Fatalf("attempts=%d finalRequests=%d status=%v answer=%v",
			attempts.Load(), finalRequests.Load(), result["status"], result["answer"])
	}
}

func TestHarnessContinuationPrioritizesSavedResults(t *testing.T) {
	var catalog []M
	for i := 0; i < 40; i++ {
		catalog = append(catalog, M{"id": fmt.Sprintf("test:%d", i), "input_schema": strings.Repeat("large contract", 200)})
	}
	rows := []M{
		{"tool_id": "core.tools.search", "status": "COMPLETED", "result": M{"items": catalog, "total": len(catalog)}},
		{"tool_id": "core.chat_context.save", "status": "COMPLETED", "result": M{"id": "test-context", "revision": 2},
			"saved_state": M{"value": strings.Repeat("saved source", 1500)}},
	}
	observations := harnessContinuationObservations(rows)
	if len(workflowJSON(observations)) > 2000 || obj(observations[0], "result")["id"] != "test-context" ||
		num(obj(observations[0], "result"), "revision") != 2 || len(workflowRecords(obj(rows[0], "result")["items"])) != 40 {
		t.Fatal("continuation lost the saved revision or mutated the host observations")
	}
}

func TestHarnessRequiresConfirmedDownload(t *testing.T) {
	const path = "/api/v1/files/11111111-1111-4111-8111-111111111111/download"
	answer := "[Учебная презентация](https://example.test" + path + ")"
	output := M{"download_url": path}
	if _, verified := harnessVerifyDownloads(answer, nil, []M{{"status": "FAILED", "result": output}}); verified {
		t.Fatal("a failed operation cannot confirm a download")
	}
	if got, verified := harnessVerifyDownloads(answer, nil, []M{{"status": "COMPLETED", "result": output}}); !verified ||
		got != "[Учебная презентация]("+path+")" {
		t.Fatalf("expected the confirmed server route, got %q", got)
	}
}

func TestHarnessTracksPreviewSeparatelyFromExport(t *testing.T) {
	catalog := []M{{"id": "example:render", "preview_export_tool": "export"}}
	file := M{"status": "saved", "download_url": "/api/v1/files/test/download"}
	observations := []M{{"tool_id": "example:export", "status": "COMPLETED", "result": file}}
	if len(harnessExportWithoutPreview(catalog, observations)) == 0 {
		t.Fatal("a saved file does not establish that pages were rendered")
	}
	observations = append(observations, M{"tool_id": "example:render", "status": "COMPLETED",
		"result": M{"preview_id": "test-preview", "pages": []M{{"page": 1}}}})
	if len(harnessExportWithoutPreview(catalog, observations)) != 0 {
		t.Fatal("a completed renderer with pages satisfies the preview checkpoint")
	}
	file["resource_id"], file["draft_revision"] = "draft", 2
	preview := obj(observations[1], "result")
	preview["resource_id"], preview["draft_revision"] = "draft", 1
	if len(harnessExportWithoutPreview(catalog, observations)) == 0 {
		t.Fatal("an earlier preview does not show the saved revision")
	}
	preview["draft_revision"] = 2
	if len(harnessExportWithoutPreview(catalog, observations)) != 0 {
		t.Fatal("the preview of the saved revision satisfies the checkpoint")
	}
}

func TestChatPriorToolResourcesPreserveDraftScope(t *testing.T) {
	s := testServer(t)
	previous := chatContextFixture(t, s, "", "Собери учебную презентацию", true)
	foreign := chatContextFixture(t, s, "", "Другой учебный черновик", true)
	draft, otherDraft, attempt := newID(), newID(), newID()
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		seedReceipt := func(turn M, resource, status string) {
			requestID := str(turn, "id")
			parent := newID()
			q.wfExec(`INSERT INTO wf_runs(id,definition_id,version,graph,input,output,mode,root_schema,event_key,object_type,object_id,start_node,state)
			 VALUES($1,'builtin.chat',1,'{}','{}','{}','live','public',($1::uuid)::text,'chat',$2,'step-0','COMPLETED')`, parent, requestID)
			run := newID()
			graph := workflowLinear([]string{"core.trigger", "office:create_presentation", "core.finish"})
			q.wfExec(`INSERT INTO wf_runs(id,definition_id,version,graph,input,output,mode,root_schema,event_key,object_type,object_id,parent_id,start_node,state)
			 VALUES($1,'builtin.chat',1,$2,'{}','{}','live','public',($1::uuid)::text,'chat',$3,$4,'step-0',$5)`, run, workflowJSON(graph), requestID, parent, status)
			output := M{"context": M{"tool_result": M{"resource_id": resource, "status": "draft", "slides_count": 10}}}
			q.wfExec(`INSERT INTO wf_steps(id,run_id,node_id,state,input,output)
			 VALUES($1,$2,'step-1',$3,'{}',$4)`, newID(), run, status, workflowJSON(output))
		}
		seedReceipt(previous, draft, "COMPLETED")
		seedReceipt(previous, attempt, "FAILED")
		seedReceipt(foreign, otherDraft, "COMPLETED")
	})
	followup := chatContextFixture(t, s, str(previous, "session_id"), "Покажи учебный черновик", false)
	policyJob(t, s, func(q *request) {
		resources := q.chatPriorToolResources(followup)
		if len(resources) != 1 || resources[0]["resource_id"] != draft || resources[0]["tool_id"] != "office:create_presentation" ||
			resources[0]["status"] != "draft" || num(resources[0], "slides_count") != 10 {
			t.Fatal("missing scoped draft receipt", resources)
		}
		q.workflowRun = M{"object_type": "chat", "object_id": followup["id"]}
		context := map[string]string{}
		refs, _ := q.harnessContext(context, followup, M{}, nil, resources, nil)
		var shown M
		if err := json.Unmarshal([]byte(context["tool_resources_001"]), &shown); err != nil {
			t.Fatal("draft missing from the next model turn", err)
		}
		resolved, err := refs.resolve(shown)
		if err != nil || resolved["resource_id"] != draft || !strings.HasPrefix(str(shown, "resource_id"), "ref_") {
			t.Fatal("draft reference did not survive the model boundary", resolved, err)
		}
	})
}

func TestHarnessChatReadsScopedMemoryAndResumesQueuedTool(t *testing.T) {
	s := testServer(t)
	const ownerRule = "В учебных ответах пиши кратко."
	call(t, s, "PUT", "/api/v1/admin/ai-instructions", M{"text": ownerRule}, 200)
	project := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Учебный причал"}, 201).(map[string]any))
	other := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Учебный склад"}, 201).(map[string]any))
	allowed := memoryFixture(t, s, "Маршрут причала", "demo-readable-quay", "ACTIVE", project["id"], nil)
	denied := memoryFixture(t, s, "Маршрут склада", "demo-out-of-scope-warehouse", "ACTIVE", other["id"], nil)
	const skillID = "synthetic-quay-style"
	var icon bytes.Buffer
	if err := png.Encode(&icon, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	installSkill(t, s, skillArchive(t, map[string][]byte{
		"SKILL.md": skillMarkdown(skillID), "assets/anchor.png": icon.Bytes(),
		"assets/catalog.json": []byte(`{"icons":[{"id":"icon.anchor","path":"assets/anchor.png"}]}`),
	}), "", 201)
	const answer = "Найден учебный маршрут причала."
	var queued, continued atomic.Bool
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"tag_ids": []any{project["id"]}}, 201).(map[string]any))
	file := uploadChatFixture(t, s, str(session, "id"), "route.txt", "Учебное описание маршрута")
	unknownFile := newID()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if r.URL.Path != "/v1/responses" || err != nil {
			http.Error(w, "invalid fixture request", http.StatusBadRequest)
			return
		}
		var payload M
		if err := json.Unmarshal(body, &payload); err != nil {
			http.Error(w, "invalid Responses input", http.StatusBadRequest)
			return
		}
		if strings.Contains(string(body), "demo-out-of-scope-warehouse") {
			t.Error("memory outside the selected project was sent to the model")
		}
		items := workflowRecords(payload["input"])
		if len(items) < 4 || items[0]["role"] != "developer" || items[1]["role"] != "user" {
			t.Error("missing leading developer instructions and AGENTS.md block")
		} else {
			context := string(workflowJSON(items[2]))
			query := string(workflowJSON(items[3]))
			parts := workflowRecords(items[1]["content"])
			if len(parts) != 1 || !strings.HasPrefix(str(parts[0], "text"), "# AGENTS.md instructions") ||
				!strings.Contains(str(parts[0], "text"), harnessChatInstructions) ||
				!strings.Contains(str(parts[0], "text"), ownerRule) || strings.Contains(context+query, ownerRule) {
				t.Error("the AGENTS.md block must contain both instruction sets separately from context and user input")
			}
		}
		outputs, calls := M{}, M{}
		for _, item := range items {
			if item["type"] == "function_call_output" {
				outputs[str(item, "call_id")] = item["output"]
			} else if item["type"] == "function_call" {
				calls[str(item, "call_id")] = item
			}
		}
		send := func(kind string, data M) {
			data["type"] = kind
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, workflowJSON(data))
		}
		invoke := func(id, tool string, args M) {
			send("response.output_item.done", M{"item": M{
				"type": "function_call", "call_id": id, "name": tool, "arguments": string(workflowJSON(args)),
			}})
		}
		finish := func() {
			message := M{"type": "message", "role": "assistant", "id": "test-answer",
				"content": []M{{"type": "output_text", "text": answer}}}
			send("response.output_item.added", M{"item": message})
			send("response.output_text.delta", M{"delta": answer})
			send("response.output_item.done", M{"item": message})
		}
		w.Header().Set("Content-Type", "text/event-stream")
		send("response.created", M{"response": M{"id": "test-response"}})
		downloadTool := chatToolWireName("core.files.download_link")
		searchTool := chatToolWireName(chatToolSearchID)
		declared := stringSet{}
		for _, tool := range workflowRecords(payload["tools"]) {
			declared[str(tool, "name")] = true
		}
		if len(outputs) == 0 && (len(declared) != 4 || !declared[searchTool] || !declared["skills_search"] || !declared["skills_read"] || !declared["skills_read_file"]) {
			t.Error("unexpected initial Responses declarations", declared)
		}
		download := func(id string, fileID any) {
			invoke(id, downloadTool, M{"title": "Учебный маршрут", "file_id": fileID})
		}
		switch {
		case outputs["call_queued"] != nil:
			var receipt M
			if err := json.Unmarshal([]byte(toString(outputs["call_queued"])), &receipt); err != nil ||
				receipt["status"] != "COMPLETED" || receipt["is_error"] != false {
				t.Error("the native tool receipt must contain the committed outcome", receipt, err)
			}
			result := obj(receipt, "result")
			request := obj(calls, "call_queued")
			if result["status"] != "download" || obj(result, "source_file")["filename"] != "route.txt" || request["name"] != downloadTool {
				t.Error("the resumed request lost the saved reference or original call", receipt, request)
			}
			continued.Store(true)
			finish()
		case outputs["call_bad_file"] != nil:
			if !strings.Contains(toString(outputs["call_bad_file"]), "Файл недоступен в текущем разговоре") {
				t.Error("an invented file ID must be rejected before execution")
			}
			queued.Store(true)
			download("call_queued", file["id"])
		case outputs["call_skill"] != nil:
			if !strings.Contains(toString(outputs["call_skill"]), `"asset_codes":["icon.anchor"]`) {
				t.Error("the skill inventory did not include the installed asset code")
			}
			if declared[downloadTool] {
				download("call_bad_file", unknownFile)
			} else {
				invoke("discover_download", searchTool, M{"query": "files.download_link"})
			}
		case outputs["call_denied"] != nil:
			if !strings.Contains(string(workflowJSON(outputs["call_denied"])), "выбранной области") {
				t.Error("the host did not reject a read outside the chat scope")
			}
			invoke("call_skill", "skills_read", M{"skill_id": skillID})
		case outputs["call_allowed"] != nil:
			if !strings.Contains(string(workflowJSON(outputs["call_allowed"])), "demo-readable-quay") {
				t.Error("the authorized memory result was absent")
			}
			invoke("call_denied", "memory_read", M{"id": denied["id"]})
		case queued.Load():
			t.Error("the resumed request lost the native tool result")
			finish()
		default:
			if declared["memory_read"] {
				if len(declared) != 5 {
					t.Error("discovery added unrelated tools", declared)
				}
				invoke("call_allowed", "memory_read", M{"id": allowed["id"]})
			} else {
				invoke("discover_memory", searchTool, M{"query": "memory.read"})
			}
		}
		send("response.completed", M{"response": M{"id": "test-response"}})
	}))
	t.Cleanup(upstream.Close)
	s.Config.ChatHarness = &chatharness.Config{BaseURL: upstream.URL + "/v1", Model: "secretary-letters-test"}
	s.Config.ChatHarnessActions = true
	s.chatHarness = chatharness.New(*s.Config.ChatHarness)

	chatRequest := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Покажи учебный маршрут", "file_ids": []any{file["id"]}}, 202).(map[string]any))
	ctx := context.WithValue(t.Context(), workflowQueueKey{}, chatWorkflowQueue)
	if !s.processChat(ctx) {
		t.Fatal("chat request was not admitted")
	}
	policyJob(t, s, func(q *request) {
		// Resume a turn saved by the previous runtime. New chats use the planner.
		q.wfExec(`UPDATE wf_steps s SET input=jsonb_set(s.input::jsonb,'{context,session_turn}','{"round":0}')
			FROM wf_runs r WHERE s.run_id=r.id AND r.definition_id='builtin.chat' AND r.object_type='chat'
			AND r.object_id=$1 AND s.node_id=r.start_node`, chatRequest["id"])
	})
	pumpToolWorkflow(t, s, 16)
	result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(chatRequest, "id"), nil, 200).(map[string]any))
	if result["status"] != "COMPLETED" || result["answer"] != answer || !continued.Load() {
		t.Fatalf("expected a saved answer after resuming the queued tool, got status=%v answer=%q continued=%t",
			result["status"], result["answer"], continued.Load())
	}
	policyJob(t, s, func(q *request) {
		row := q.wfOne(`SELECT count(*) AS n FROM wf_runs WHERE object_type='chat' AND object_id=$1 AND parent_id IS NOT NULL`, chatRequest["id"])
		if num(row, "n") != 1 {
			t.Fatal("the queued tool must have exactly one durable execution")
		}
		preview := q.one(`SELECT context_ref FROM chat_previews WHERE session_id=$1 AND request_id=$2`, session["id"], chatRequest["id"])
		if obj(preview, "context_ref")["file_id"] != file["id"] {
			t.Fatal("the tool must receive the attached file ID")
		}
	})
}
