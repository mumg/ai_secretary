package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func previewFixture(t *testing.T, maxSlides ...int) (*Server, M, string, M) {
	t.Helper()
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	props := M{"filename": M{"type": "string"}, "theme": M{"type": "object"}, "slides": M{"type": "array", "items": M{"type": "object"}}, "page": M{"type": "integer"}, "context_id": M{"type": "string", "format": "uuid"}, "context_revision": M{"type": "integer"}}
	if len(maxSlides) > 0 {
		obj(props, "slides")["maxItems"] = maxSlides[0]
	}
	schema := toolObject(props)
	schema["anyOf"] = []M{{"required": []string{"filename", "slides"}}, {"required": []string{"context_id", "context_revision"}}}
	raw := rewritePluginManifest(t, syntheticToolsPackage(t, "1.0.0", false), func(m M) {
		m["file_transport"] = "binary"
		m["permissions"] = []string{pluginWorkflowExecute}
		m["tools"] = []pluginTool{
			{ID: "preview", Name: "Synthetic page renderer", Instructions: "Render requested pages", Version: 1, InputSchema: schema, OutputSchema: M{"type": "object"}, SideEffects: true, Idempotent: true, PreviewFormat: "slides", PreviewExportTool: "create"},
			{ID: "create", Name: "Synthetic final assembly", Instructions: "Assemble when requested", Version: 1, InputSchema: schema, OutputSchema: M{"type": "object"}, SideEffects: true, Idempotent: true, BinaryOutput: true},
		}
	})
	p := uploadSourcePluginPackage(t, s, raw, 201)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Покажи второй слайд тестовой презентации", "session_id": session["id"]}, 202).(map[string]any))
	return s, p, str(session, "id"), turn
}
func TestPluginContextSchemaErrorsExplainActualLimit(t *testing.T) {
	s, plugin, session, turn := previewFixture(t, 100)
	value := previewSpec()
	pages := []M{}
	for index := 0; index < 120; index++ {
		pages = append(pages, M{"id": fmt.Sprintf("neutral-%d", index), "blocks": []M{}})
	}
	value["slides"] = pages
	saved := contextSave(t, s, turn, M{"title": "Нейтральный большой макет", "value": value})
	run := previewRun(t, s, turn, str(plugin, "id")+":create", M{"context_id": saved["id"], "context_revision": 1})
	policyJob(t, s, func(q *request) {
		state := q.wfOne("SELECT state FROM wf_runs WHERE id=$1", run)
		errors := string(workflowJSON(q.wfRows("SELECT error FROM wf_steps WHERE run_id=$1", run)))
		if state["state"] != "FAILED" || !strings.Contains(errors, "/slides") || !strings.Contains(errors, "100") || !strings.Contains(errors, "120") {
			t.Fatal("The planner did not receive the real resolved-input limit", state, errors)
		}
		if num(q.wfOne("SELECT count(*) n FROM wf_steps WHERE run_id=$1 AND operation->>'component'=$2", run, str(plugin, "id")+":create"), "n") != 0 {
			t.Fatal("Invalid resolved data reached the plugin")
		}
		actual := q.chatContextRecord(str(saved, "id"), session, false)
		if hash(actual["value"]) != hash(value) || num(actual, "revision") != 1 {
			t.Fatal("Validation altered the saved source")
		}
	})
}
func previewRun(t *testing.T, s *Server, turn M, tool string, args M) string {
	t.Helper()
	var id string
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		g := workflowLinear([]string{"core.trigger", tool, "core.finish"})
		for _, component := range q.workflowCatalog() {
			if str(component, "id") == tool {
				g.Nodes[1].TypeVersion = int(num(component, "version"))
				break
			}
		}
		g.Nodes[0].Parameters = M{"object_type": "chat"}
		g.Nodes[1].Parameters = args
		env := M{"date": time.Now().Format(time.RFC3339), "source": M{"kind": "synthetic"}, "sender": nil, "participants": []any{}, "title": "Synthetic preview", "original": M{"id": turn["id"]}, "context": M{}}
		q.validateWorkflow(g)
		run := q.workflowStart(q.workflowDefinition("builtin.chat"), g, g.Nodes[0].ID, env, newID(), "live", "chat", str(turn, "id"), "", nil)
		id = str(run, "id")
	})
	s.drainWorkflow(context.Background(), id)
	return id
}
func previewSpec() M {
	return M{"filename": "overview.pptx", "theme": M{"font": "Arial"}, "slides": []M{{"id": "first", "title": "Первый слайд", "blocks": []M{}}, {"id": "second", "title": "Второй слайд", "blocks": []M{}}}}
}
func previewPNG(text string) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 16, 9))
	img.Set(0, 0, color.RGBA{uint8(crc32.ChecksumIEEE([]byte(text))), 50, 100, 255})
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
func previewBody(step M) M {
	parameters := obj(step, "parameters")
	slides := workflowRecords(parameters["slides"])
	if parameters["page"] != nil {
		i := int(num(parameters, "page")) - 1
		slides = slides[i : i+1]
	}
	pages := []M{}
	for _, slide := range slides {
		pages = append(pages, M{"key": slide["id"], "title": slide["title"], "notes": "Тестовые заметки", "media_type": "image/png", "data_base64": base64.StdEncoding.EncodeToString(previewPNG(str(slide, "title")))})
	}
	return M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{}, "preview_output": M{"format": "slides", "pages": pages}}
}
func previewGet(t *testing.T, s *Server, session string) M {
	t.Helper()
	result := M(call(t, s, "GET", "/api/v1/chat/sessions/"+session+"/previews", nil, 200).(map[string]any))
	rows := workflowRecords(result["items"])
	if len(rows) != 1 {
		t.Fatal("Expected one preview", rows)
	}
	return rows[0]
}
func contextSave(t *testing.T, s *Server, turn M, args M) M {
	t.Helper()
	run := previewRun(t, s, turn, "core.chat_context.save", args)
	var result M
	policyJob(t, s, func(q *request) {
		if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", run)["state"] != "COMPLETED" {
			t.Fatal("Context save did not complete", q.wfOne("SELECT * FROM wf_runs WHERE id=$1", run), q.wfRows("SELECT state,error FROM wf_steps WHERE run_id=$1", run))
		}
		result = q.one("SELECT * FROM chat_context_items ORDER BY updated_at DESC LIMIT 1")
	})
	return result
}
func TestChatPreviewRendersRequestedPageAndDoesNotAssembleAutomatically(t *testing.T) {
	s, p, session, turn := previewFixture(t)
	saved := contextSave(t, s, turn, M{"title": "Synthetic draft", "summary": "Два тестовых слайда", "value": previewSpec()})
	run := previewRun(t, s, turn, str(p, "id")+":preview", M{"context_id": saved["id"], "context_revision": 1, "page": 2})
	step := obj(ragReaderInvoke(t, s, p, "workflow:component-claim", M{}, 200), "step")
	if obj(step, "parameters")["context_id"] != nil || num(obj(step, "parameters"), "page") != 2 {
		t.Fatal("Context not resolved by host", step)
	}
	body := previewBody(step)
	ragReaderInvoke(t, s, p, "workflow:component-complete", body, 200)
	ragReaderInvoke(t, s, p, "workflow:component-complete", body, 200)
	view := previewGet(t, s, session)
	pages := workflowRecords(view["pages"])
	if len(pages) != 1 || pages[0]["page_key"] != "second" || num(pages[0], "position") != 1 {
		t.Fatal("Wrong page rendered", view)
	}
	if obj(view, "context_ref")["id"] != saved["id"] {
		t.Fatal("Context reference lost", view)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM plugin_files WHERE filename='overview.pptx'"), "n") != 0 {
			t.Fatal("Preview triggered a final build")
		}
		for _, row := range q.wfRows("SELECT output FROM wf_steps WHERE run_id=$1", run) {
			if strings.Contains(string(workflowJSON(row["output"])), "data_base64") {
				t.Fatal("Raster bytes leaked into workflow output")
			}
		}
	})
	url := str(pages[0], "image_url")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !validPreviewPNG(w.Body.Bytes()) {
		t.Fatal("Bad inline PNG", w.Code)
	}
	other := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	call(t, s, "GET", strings.Replace(url, session, str(other, "id"), 1), nil, 404)
	// Final assembly is a separate, explicit tool call. No host approval state.
	previewRun(t, s, turn, str(p, "id")+":create", M{"context_id": saved["id"], "context_revision": 1})
	final := obj(ragReaderInvoke(t, s, p, "workflow:component-claim", M{}, 200), "step")
	if final["component"] != str(p, "id")+":create" || len(workflowRecords(obj(final, "parameters")["slides"])) != 2 {
		t.Fatal("Final tool did not receive saved context", final)
	}
	complete := binaryCompletion(final, "Synthetic final presentation")
	ragReaderInvoke(t, s, p, "workflow:component-complete", complete, 200)
	ragReaderInvoke(t, s, p, "workflow:component-complete", complete, 200)
	policyJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM plugin_files WHERE filename='overview.pptx'"), "n") != 1 {
			t.Fatal("Final result missing or duplicated")
		}
	})
}
func TestChatPreviewRejectsSVGAndCorruptedPNGAtomically(t *testing.T) {
	s, p, session, turn := previewFixture(t)
	previewRun(t, s, turn, str(p, "id")+":preview", previewSpec())
	step := obj(ragReaderInvoke(t, s, p, "workflow:component-claim", M{}, 200), "step")
	bad := previewBody(step)
	badPages := workflowRecords(obj(bad, "preview_output")["pages"])
	page := badPages[1]
	page["data_base64"] = base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script/></svg>`))
	obj(bad, "preview_output")["pages"] = badPages
	ragReaderInvoke(t, s, p, "workflow:component-complete", bad, 422)
	policyJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM chat_previews"), "n") != 0 || num(q.one("SELECT count(*) AS n FROM plugin_files"), "n") != 0 {
			t.Fatal("Bad raster partially persisted")
		}
	})
	ragReaderInvoke(t, s, p, "workflow:component-complete", previewBody(step), 200)
	previewGet(t, s, session)
}
func TestPreviewPNGValidation(t *testing.T) {
	good := previewPNG("valid")
	if !validPreviewPNG(good) {
		t.Fatal("Valid raster rejected")
	}
	for _, bad := range [][]byte{[]byte("<svg/>"), good[:len(good)/2], bytes.Repeat([]byte{0}, (4<<20)+1)} {
		if validPreviewPNG(bad) {
			t.Fatal("Invalid raster accepted")
		}
	}
	// A claimed decompression size must be rejected before allocating pixels.
	large := append([]byte{}, good...)
	large[16], large[17], large[18], large[19] = 0, 1, 0, 0
	if validPreviewPNG(large) {
		t.Fatal("Oversized image accepted")
	}
}
func TestChatContextPartialUpdatesScopeAndStaleVersion(t *testing.T) {
	s, p, session, turn := previewFixture(t)
	saved := contextSave(t, s, turn, M{"title": "Synthetic plan", "summary": "Рабочий макет", "value": previewSpec()})
	updated := contextSave(t, s, turn, M{"id": saved["id"], "revision": 1, "path": "/slides/1", "value": M{"id": "second", "title": "Изменённый слайд", "blocks": []M{}}})
	if num(updated, "revision") != 2 || workflowRecords(obj(updated, "value")["slides"])[0]["title"] != "Первый слайд" {
		t.Fatal("Partial update lost other pages", updated)
	}
	appended := contextSave(t, s, turn, M{"id": saved["id"], "revision": 2, "path": "/slides/-", "value": M{"id": "third", "title": "Третий слайд", "blocks": []M{}}})
	if num(appended, "revision") != 3 || len(workflowRecords(obj(appended, "value")["slides"])) != 3 {
		t.Fatal("Appending a page lost context", appended)
	}
	readRun := previewRun(t, s, turn, "core.chat_context.read", M{"id": saved["id"], "revision": 3, "path": "/slides/1"})
	policyJob(t, s, func(q *request) {
		found := false
		for _, step := range q.wfRows("SELECT output FROM wf_steps WHERE run_id=$1", readRun) {
			result := obj(obj(step, "output"), "context")
			if obj(obj(result, "tool_result"), "value")["title"] == "Изменённый слайд" {
				found = true
			}
		}
		if !found {
			t.Fatal("Partial context read did not return the requested page")
		}
	})
	run := previewRun(t, s, turn, str(p, "id")+":create", M{"context_id": saved["id"], "context_revision": 1})
	policyJob(t, s, func(q *request) {
		if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", run)["state"] != "FAILED" {
			t.Fatal("Stale context accepted")
		}
	})
	other := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	otherTurn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Synthetic request", "session_id": other["id"]}, 202).(map[string]any))
	foreign := previewRun(t, s, otherTurn, str(p, "id")+":create", M{"context_id": saved["id"], "context_revision": 3})
	policyJob(t, s, func(q *request) {
		if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", foreign)["state"] != "FAILED" {
			t.Fatal("Another session could read the context", q.wfOne("SELECT state,error FROM wf_runs WHERE id=$1", foreign), q.wfRows("SELECT state,error FROM wf_steps WHERE run_id=$1", foreign))
		}
		index := q.chatContextIndex(M{"id": turn["id"]})
		if len(index) != 1 || strings.Contains(string(workflowJSON(index)), "blocks") {
			t.Fatal("Full context leaked into prompt index", index)
		}
	})
	call(t, s, "DELETE", "/api/v1/chat/sessions/"+session, nil, 204)
	policyJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM chat_context_items WHERE id=$1", saved["id"]), "n") != 0 {
			t.Fatal("Session deletion left working memory")
		}
	})
}
func TestChatContextObservationsKeepReferencesNotRepeatedBodies(t *testing.T) {
	rows := []M{{"tool_id": "core.chat_context.save", "arguments": M{"value": M{"text": "large private working data"}}, "result": M{"id": "synthetic", "revision": 2}}, {"tool_id": "core.chat_context.read", "result": M{"id": "synthetic", "value": M{"text": "old selected page"}}}, {"tool_id": "unrelated", "result": M{}}, {"tool_id": "unrelated", "result": M{}}}
	// Recent parallel reads remain available for the next decision; sufficiently
	// old bodies retain their references after a long tool conversation.
	for i := 0; i < 50; i++ {
		rows = append(rows, M{"tool_id": "unrelated", "result": M{}})
	}
	out := chatModelObservations(rows)
	text := string(workflowJSON(out))
	if strings.Contains(text, "large private") || strings.Contains(text, "old selected") {
		t.Fatal("Repeated context content retained", text)
	}
	if obj(rows[0], "arguments")["value"] == nil {
		t.Fatal("Audit copy was mutated")
	}
}

func TestChatLLMChoosesPreviewThenFinalToolFromConversation(t *testing.T) {
	s, p, session, turn := previewFixture(t)
	saved := contextSave(t, s, turn, M{"title": "Synthetic presentation", "summary": "Два слайда для обсуждения", "value": previewSpec()})
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		obs := workflowRecords(input["observations"])
		if len(obs) == 0 {
			index := workflowRecords(input["working_context"])
			found := false
			contextID := ""
			for _, item := range index {
				if item["title"] == saved["title"] && strings.HasPrefix(str(item, "id"), "ref_") && item["value"] == nil {
					found, contextID = true, str(item, "id")
				}
			}
			if !found {
				t.Error("Expected compact working context index", index)
			}
			args := M{"context_id": contextID, "context_revision": 1}
			if strings.Contains(str(input, "user_request"), "собери") {
				return M{"action": "call", "tool_id": str(p, "id") + ":create", "arguments": args}
			}
			args["page"] = 2
			return M{"action": "call", "tool_id": str(p, "id") + ":preview", "arguments": args}
		}
		if strings.Contains(str(input, "user_request"), "собери") {
			return M{"action": "answer", "answer": "Файл overview.pptx создан.", "completion": M{"status": "achieved", "basis": "Инструмент сборки сохранил итоговый файл."}}
		}
		return M{"action": "answer", "answer": "Показываю второй слайд. Какие правки нужны?", "completion": M{"status": "achieved", "basis": "Запрошенная страница показана; финальная сборка не запрашивалась."}}
	})
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 10)
	first := obj(ragReaderInvoke(t, s, p, "workflow:component-claim", M{}, 200), "step")
	if first["component"] != str(p, "id")+":preview" {
		t.Fatal("LLM did not choose renderer", first)
	}
	ragReaderInvoke(t, s, p, "workflow:component-complete", previewBody(first), 200)
	pumpToolWorkflow(t, s, 20)
	response := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if response["status"] != "COMPLETED" {
		t.Fatal("Preview conversation kept running", response["status"])
	}
	policyJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM plugin_files WHERE filename='overview.pptx'"), "n") != 0 {
			t.Fatal("Host assembled without a conversation decision")
		}
	})
	follow := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session, "query": "Всё подходит, собери файл"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 10)
	final := obj(ragReaderInvoke(t, s, p, "workflow:component-claim", M{}, 200), "step")
	if final["component"] != str(p, "id")+":create" || len(workflowRecords(obj(final, "parameters")["slides"])) != 2 {
		t.Fatal("LLM did not call final assembly from the stored context", final)
	}
	ragReaderInvoke(t, s, p, "workflow:component-complete", binaryCompletion(final, "Synthetic final presentation"), 200)
	pumpToolWorkflow(t, s, 20)
	response = M(call(t, s, "GET", "/api/v1/chat/requests/"+str(follow, "id"), nil, 200).(map[string]any))
	if response["status"] != "COMPLETED" {
		t.Fatal("Final assembly did not finish", response["status"], response["answer"])
	}
}

func TestOfficePreviewDoesNotRequireFinalFilename(t *testing.T) {
	var tools []pluginTool
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &tools))
	for _, tool := range tools {
		if tool.ID != "preview_pptx" && tool.ID != "create_pptx" {
			continue
		}
		spec := M{"title": "Synthetic draft", "slides": []M{{"id": "intro", "title": "Макет", "blocks": []M{}}}}
		if got := workflowValidateSchema(tool.InputSchema, spec); got != (tool.ID == "preview_pptx") {
			t.Fatal("Output filename contract mismatch", tool.ID, got)
		}
		spec["filename"] = "overview.pptx"
		if !workflowValidateSchema(tool.InputSchema, spec) {
			t.Fatal("Named presentation rejected", tool.ID)
		}
	}
}

func TestChatContextIdenticalSaveDoesNotAdvanceRevision(t *testing.T) {
	s, _, _, turn := previewFixture(t)
	saved := contextSave(t, s, turn, M{"title": "Synthetic stable draft", "value": previewSpec()})
	again := contextSave(t, s, turn, M{"id": saved["id"], "revision": 1, "value": obj(saved, "value")})
	if num(again, "revision") != 1 || again["updated_at"] != saved["updated_at"] {
		t.Fatal("An unchanged save looked like progress", again)
	}
	changed := contextSave(t, s, turn, M{"id": saved["id"], "revision": 1, "path": "/slides/1", "value": M{"id": "second", "title": "Новая версия", "blocks": []M{}}})
	if num(changed, "revision") != 2 {
		t.Fatal("A real change did not advance the revision")
	}
}

func TestChatContextIndexRemainsBoundedAndKeepsLargeDraftReference(t *testing.T) {
	s, _, _, turn := previewFixture(t)
	slides := []M{}
	for i := 0; i < 10; i++ {
		slides = append(slides, M{"title": strings.Repeat("Тест", 25), "blocks": []M{{"type": "text", "text": strings.Repeat("Содержимое страницы ", 40)}}})
	}
	saved := contextSave(t, s, turn, M{"title": "Synthetic large draft", "value": M{"slides": slides}})
	policyJob(t, s, func(q *request) {
		index := q.chatContextIndex(M{"id": turn["id"]})
		if len(index) != 1 || index[0]["id"] != saved["id"] || len(workflowJSON(index)) > 6100 {
			t.Fatal("Index lost its reference or exceeded the budget", len(workflowJSON(index)))
		}
		if index[0]["value"] != nil {
			t.Fatal("Entire draft leaked into prompt")
		}
		// The index carries paths and sizes; page text is read on demand.
		fields := workflowRecords(obj(index[0], "overview")["fields"])
		if len(fields) == 0 || str(fields[0], "path") != "/slides" || strings.Contains(string(workflowJSON(index)), "Содержимое страницы") {
			t.Fatal("Index lost the draft path or repeated page text", index[0])
		}
	})
}

func TestChatContextIndexIncludesGraphicsAndKeepsParallelReads(t *testing.T) {
	id := newID()
	index := chatContextOverview(M{"slides": []M{{"id": "first", "title": "Нейтральный этап", "blocks": []M{{"type": "image", "file_id": id, "alt": "Контурная иконка проверки"}}}}})
	images := workflowRecords(workflowRecords(index["pages"])[0]["images"])
	if len(images) != 1 || images[0]["file_id"] != id || images[0]["alt"] != "Контурная иконка проверки" {
		t.Fatal("Graphics missing from the index", index)
	}
	rows := []M{}
	for n := 0; n < 8; n++ {
		rows = append(rows, M{"tool_id": "core.chat_context.read", "status": "COMPLETED", "arguments": M{"id": id, "path": fmt.Sprintf("/slides/%d", n)}, "result": M{"id": id, "revision": 1, "path": fmt.Sprintf("/slides/%d", n), "value": M{"title": fmt.Sprintf("Page %d", n)}}})
	}
	// Parallel page reads of one batch reach the step model with their bodies.
	for n, row := range chatModelObservations(rows, 65536) {
		if result := obj(row, "result"); obj(result, "value")["title"] != fmt.Sprintf("Page %d", n) || result["id"] != id || obj(row, "arguments")["path"] != fmt.Sprintf("/slides/%d", n) {
			t.Fatalf("Parallel page %d lost its reference or its body", n)
		}
	}
}

func TestRepeatedContextOverviewDirectsTheAgentToPageInsteadOfPausing(t *testing.T) {
	s, _, session, turn := previewFixture(t)
	spec := previewSpec()
	pages := workflowRecords(spec["slides"])
	for _, slide := range pages {
		slide["blocks"] = []M{{"type": "text", "text": strings.Repeat("Нейтральное содержание. ", 220)}}
	}
	spec["slides"] = pages
	saved := contextSave(t, s, turn, M{"title": "Synthetic indexed draft", "value": spec})
	policySQL(t, s, "UPDATE chat_requests SET status='COMPLETED' WHERE id=$1", turn["id"])
	n := 0
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		n++
		call := M{"action": "call", "tool_id": "core.chat_context.read", "arguments": M{"id": saved["id"], "revision": 1}}
		switch n {
		case 1:
			call["understanding"] = M{"goal": "Объяснить сохранённый макет", "completion_criteria": []string{"Прочитан второй слайд"}, "scope": []string{"Чтение без изменений"}}
			call["plan"] = []string{"Прочитать индекс и второй слайд"}
			call["current_step"] = "Читаю макет"
		case 2:
		case 3:
			obs := workflowRecords(input["observations"])
			last := obs[len(obs)-1]
			// The repeated root read is rejected before start with guidance to
			// select a page path from the index already received.
			guided := last["status"] == "COMPLETED" && strings.Contains(str(obj(last, "result"), "instruction"), "path") || last["status"] == "invalid_call" && strings.Contains(str(last, "error"), "path")
			if !guided {
				t.Fatal("Repeated overview lacked actionable guidance", last)
			}
			obj(call, "arguments")["path"] = "/slides/1"
		default:
			obs := workflowRecords(input["observations"])
			if obj(obs[len(obs)-1], "result")["value"] == nil {
				t.Fatal("Target page was not actually delivered")
			}
			return M{"action": "answer", "answer": "Второй слайд прочитан, макет не менялся.", "completion": M{"status": "achieved", "basis": "Получена запрошенная часть рабочего контекста."}}
		}
		return call
	})
	next := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session, "query": "Объясни второй слайд сохранённого макета без изменений."}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 40)
	response := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(next, "id"), nil, 200).(map[string]any))
	if response["status"] != "COMPLETED" || response["control_state"] == "PAUSED" || n != 4 {
		t.Fatal("Agent did not advance from index to page", response["status"], response["control_state"], n)
	}
}

func TestChatPreviewSourceRemainsReadableOnNextTurn(t *testing.T) {
	s, plugin, session, turn := previewFixture(t)
	original := previewSpec()
	previewRun(t, s, turn, str(plugin, "id")+":preview", original)
	step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", previewBody(step), 200)
	view := previewGet(t, s, session)
	next := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Покажи исходный код схемы", "session_id": session}, 202).(map[string]any))
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": next["id"], "mode": "live"}
		packed, _, err := q.chatLLMInput(AnalysisRequest{Purpose: "chat_intent", Schema: "ChatIntent", Input: M{"classification_only": true, "user_request": next["query"]}}, M{"provider": "ollama", "context_tokens": 32768}, 1024)
		if err != nil {
			t.Fatal(err)
			return
		}
		previews := workflowRecords(obj(M{"input": packed}, "input")["current_previews"])
		if len(previews) != 1 || str(obj(previews[0], "source"), "reader") != "core.chat_context.read_preview" {
			t.Fatal("Rendered source has no reader on the next turn", previews)
			return
		}
	})
	run := previewRun(t, s, next, "core.chat_context.read_preview", M{"preview_id": view["id"], "limit": 16000})
	policyJob(t, s, func(q *request) {
		rows := q.wfRows("SELECT output FROM wf_steps WHERE run_id=$1", run)
		var result M
		for _, row := range rows {
			candidate := obj(obj(obj(row, "output"), "context"), "tool_result")
			if candidate["reader"] == "core.chat_context.read_preview" {
				result = candidate
			}
		}
		if result == nil {
			t.Fatal("Source read did not execute")
			return
		}
		if str(result, "text") != string(workflowJSON(original)) || result["next_offset"] != nil {
			t.Fatal("Original renderer input changed", result)
		}
		text, offset := "", 0
		for {
			page := q.chatReadPreviewSource(next, M{"preview_id": view["id"], "offset": offset, "limit": 100})
			text += str(page, "text")
			if page["next_offset"] == nil {
				break
			}
			offset = int(num(page, "next_offset"))
		}
		if text != string(workflowJSON(original)) {
			t.Fatal("Source pagination changed the original")
		}
	})
	other := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	foreign := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай схему", "session_id": other["id"]}, 202).(map[string]any))
	foreignRun := previewRun(t, s, foreign, "core.chat_context.read_preview", M{"preview_id": view["id"]})
	policyJob(t, s, func(q *request) {
		if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", foreignRun)["state"] != "FAILED" {
			t.Fatal("Another session could read the source")
		}
	})
}
