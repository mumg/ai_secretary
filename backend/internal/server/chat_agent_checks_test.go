package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLLMUserContentPlacesVolatileFieldsLast(t *testing.T) {
	first, err := llmUserContent(M{"now": "2025-01-01T00:00:00Z", "tools": []M{{"id": "synthetic.tool"}}, "observations": []M{}, "history": []M{{"content": "A & B"}}, "execution_progress": M{"turn": 1}})
	if err != nil {
		t.Fatal(err)
	}
	second, _ := llmUserContent(M{"now": "2025-01-01T00:05:00Z", "tools": []M{{"id": "synthetic.tool"}}, "observations": []M{{"status": "COMPLETED"}}, "history": []M{{"content": "A & B"}}, "execution_progress": M{"turn": 2}})
	prefix := 0
	for prefix < min(len(first), len(second)) && first[prefix] == second[prefix] {
		prefix++
	}
	if !strings.Contains(first[:prefix], `"tools"`) || !strings.Contains(first[:prefix], `"history"`) || !strings.Contains(first[:prefix], "A & B") {
		t.Fatal("stable fields are not a shared prompt prefix", first[:prefix])
	}
	if strings.Index(first, `"now"`) < strings.Index(first, `"observations"`) || strings.Index(first, `"observations"`) < strings.Index(first, `"tools"`) {
		t.Fatal("volatile fields precede stable material", first)
	}
	var decoded M
	if json.Unmarshal([]byte(first), &decoded) != nil || len(decoded) != 5 {
		t.Fatal("ordered encoding is not valid JSON", first)
	}
}

func TestWorkflowSchemaProblemNamesArgumentPath(t *testing.T) {
	schema := toolObject(M{"subject": M{"type": "string", "minLength": 1}, "attendees": M{"type": "array", "items": M{"type": "string"}}}, "subject")
	if problem := workflowSchemaProblem(schema, M{"subject": "Synthetic"}); problem != "" {
		t.Fatal("valid arguments rejected", problem)
	}
	problem := workflowSchemaProblem(schema, M{"attendees": []any{1}})
	if !strings.Contains(problem, "subject") || !strings.Contains(problem, "/attendees/0") {
		t.Fatal("validation problem does not identify the failing arguments", problem)
	}
}

func TestChatToolSchemaSeparatesSelectionFromArgumentValidation(t *testing.T) {
	tools := []M{{"id": "synthetic.read", "input_schema": toolObject(M{"query": M{"type": "string"}}, "query")}, {"id": "synthetic.write", "input_schema": toolObject(M{"title": M{"type": "string"}}, "title")}}
	for _, name := range []string{"ChatToolStart", "ChatToolDecision"} {
		var wire M
		check(json.Unmarshal(generationSchema(name, M{"tools": tools}), &wire))
		base := M{"action": "call", "tool_id": "synthetic.read", "arguments": M{"query": "Нейтральный запрос"}, "understanding": M{"goal": "Найти запись", "scope": []string{"Учебные данные"}, "completion_criteria": []string{"Запись прочитана"}}, "plan": []string{"Прочитать запись"}, "current_step": "Читаю"}
		if p := workflowSchemaProblem(wire, base); p != "" {
			t.Fatal("Valid call failed wire schema", p)
		}
		base["tool_id"] = "unknown.tool"
		if workflowSchemaProblem(wire, base) == "" {
			t.Fatal("Unlisted tool accepted")
		}
		base["tool_id"] = "synthetic.read"
		base["arguments"] = M{"title": "Параметр другого инструмента"}
		// Wire formatting must not select an unrelated argument shape. Execution
		// separately rejects a call that violates the selected tool's own schema.
		if workflowSchemaProblem(wire, base) != "" || workflowSchemaProblem(obj(tools[0], "input_schema"), obj(base, "arguments")) == "" {
			t.Fatal("Tool validation layers were mixed")
		}
		data := string(generationSchema(name, M{"tools": tools}))
		if strings.Contains(data, `"arguments":{"anyOf"`) {
			t.Fatal("Independent argument union returned")
		}
	}
}

func TestChatCompactionAcceptsTypographicVariantsAndDropsOnlyInventedQuotes(t *testing.T) {
	text := "Срок — 12 дней.  Файл «итоговый» не отправляй."
	start, end, ok := chatLocateQuote(text, `файл "итоговый" не отправляй`)
	if !ok || string([]rune(text)[start:end]) != "Файл «итоговый» не отправляй" {
		t.Fatal("typographic variant not matched to the exact source span", ok, start, end)
	}
	if _, _, ok := chatLocateQuote(text, "Файл можно отправить"); ok {
		t.Fatal("invented quote matched")
	}
	source := chatCompactionSource(M{"request_id": newID(), "field": "query", "role": "user", "order": 0}, text, 10)
	notes, err := chatCompactionNotes(M{"notes": []M{
		{"source_key": source["source_key"], "kind": "constraint", "quote": "Срок - 12 дней..."},
		{"source_key": source["source_key"], "kind": "fact", "quote": "Пользователь разрешил отправку"},
	}}, []M{source}, 2048)
	if err != nil || len(notes) != 1 || str(notes[0], "text") != "Срок — 12 дней" {
		t.Fatal("grounded note lost or invented note kept", notes, err)
	}
	if ref := obj(notes[0], "source"); num(ref, "offset") != 10 || num(ref, "end") != 24 {
		t.Fatal("note offsets do not address the original source", ref)
	}
	if budget, notesMax := chatCompactionLimits(131072); budget != 8192 || notesMax != 96 {
		t.Fatal("large windows keep the minimal checkpoint", budget, notesMax)
	}
	if budget, notesMax := chatCompactionLimits(8192); budget < 256 || notesMax != 24 {
		t.Fatal("small windows exceed the checkpoint budget", budget, notesMax)
	}
}

func TestChatUngroundedLinkRequiresActualResults(t *testing.T) {
	original := M{"query": "Подготовь файл"}
	observations := []M{{"tool_id": "synthetic.create", "result": M{"download_url": "/api/v1/files/abc/download?token=1&x=2"}}}
	if link := chatUngroundedLink("Готово: [report.pdf](https://secretary.example.test/api/v1/files/abc/download?token=1&x=2).", original, observations); link != "" {
		t.Fatal("result link shown with host was rejected", link)
	}
	if link := chatUngroundedLink("Смотрите https://invented.example.test/report", original, observations); link == "" {
		t.Fatal("invented link accepted")
	}
}

func TestChatObservationDigestKeepsIdentifiersWithinBudget(t *testing.T) {
	items := []any{}
	for i := 0; i < 400; i++ {
		items = append(items, M{"id": fmt.Sprint("item-", i), "body": strings.Repeat("Синтетический текст ", 50)})
	}
	digest := chatObservationDigest(M{"id": "result-1", "status": "created", "items": items, "body": strings.Repeat("x", 9000)})
	encoded := string(workflowJSON(digest))
	if len(encoded) > 2000 || !strings.Contains(encoded, "result-1") || !strings.Contains(encoded, "created") || !strings.Contains(encoded, "400") {
		t.Fatal("digest lost identifiers or exceeded its budget", encoded)
	}
}

func TestToolSearchIgnoresShortAndCommonWords(t *testing.T) {
	for _, word := range []string{"в", "на", "для", "the"} {
		if !toolStopWord(word) {
			t.Fatal("common word scored", word)
		}
	}
	if toolStopWord("календарь") || toolStopWord("pdf") {
		t.Fatal("meaningful word ignored")
	}
}

func TestChatAvailableToolsUsesWindowShare(t *testing.T) {
	catalog := []M{}
	for i := 0; i < 40; i++ {
		catalog = append(catalog, M{"id": fmt.Sprint("synthetic.tool", i), "description": strings.Repeat("Синтетическое описание инструмента. ", 20)})
	}
	size := llmTokenSize(catalog)
	if size <= 6000 {
		t.Fatal("fixture catalog is too small", size)
	}
	if len(chatAvailableTools(catalog, nil, 16384)) == len(catalog) {
		t.Fatal("small window received the whole large catalog")
	}
	if len(chatAvailableTools(catalog, nil, size*8)) != len(catalog) {
		t.Fatal("large window did not receive the whole catalog")
	}
}

func TestLLMThinkingIsAnAnalysisTypeSetting(t *testing.T) {
	s := testServer(t)
	bodies := make(chan M, 4)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			writeJSON(w, 200, M{"data": []M{{"id": "synthetic-thinking"}}})
			return
		}
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		bodies <- body
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": "Synthetic answer"}}}}))
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-thinking"}}}, 200)
	ask := func() M {
		_, err := s.job(context.Background(), func(q *request) bool {
			must(q.analysisValue(AnalysisRequest{Purpose: "message_analysis", Prompt: "Synthetic", Input: M{"body": "Synthetic"}}))
			return true
		})
		if err != nil {
			t.Fatal(err)
		}
		return <-bodies
	}
	// Compatible servers often reason by default, so "off" is explicit.
	if body := ask(); obj(body, "chat_template_kwargs")["enable_thinking"] != false || body["reasoning_effort"] != "none" {
		t.Fatal("background analysis did not disable reasoning", body["chat_template_kwargs"], body["reasoning_effort"])
	}
	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/message_analysis", M{"connection_id": "default", "settings": M{"thinking": 1}}, 200)
	if body := ask(); obj(body, "chat_template_kwargs")["enable_thinking"] != true || body["reasoning_effort"] != "medium" {
		t.Fatal("analysis type setting did not enable thinking", body["chat_template_kwargs"], body["reasoning_effort"])
	}
	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/message_analysis", M{"connection_id": "default", "settings": M{"thinking": 2}}, 422)
}

func TestArchiveSearchToolReturnsGroundedExcerpts(t *testing.T) {
	s := testServer(t)
	queueToolSource(t, s, "synthetic-archive")
	space := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic archive branch"}, 201).(map[string]any))
	policyJob(t, s, func(q *request) {
		q.exec("INSERT INTO communication_source_tags(source_id,tag_id) VALUES($1,$2)", "synthetic-archive", space["id"])
		q.exec(`INSERT INTO communication_events(id,source_id,source_type,external_id,event_type,direction,subject,body,participants,raw_headers,occurred_at,content_hash,analysis_state)
 VALUES(gen_random_uuid(),'synthetic-archive','imap','synthetic-1','email','INCOMING','Синтетический бюджет','Бюджет проекта KITE-731 утверждён на 30 ячеек.','[]','{}',now(),'synthetic-1','DONE')`)
		env := M{"original": M{"tag_ids": []any{}, "all_projects": false}, "context": M{}}
		state, _ := q.workflowArchiveSearch(workflowNode{Type: "core.archive.search", Parameters: M{"query": "KITE-731", "limit": 5}}, env)
		result := obj(obj(env, "context"), "tool_result")
		if state != "COMPLETED" || !strings.Contains(string(workflowJSON(result)), "30 ячеек") {
			t.Fatal("archive search did not return the stored excerpt", state, result)
		}
		found := false
		for _, tool := range q.toolCatalog() {
			found = found || (tool["id"] == "core.archive.search" && !boolean(tool, "side_effects"))
		}
		if !found {
			t.Fatal("archive search is not a read-only agent tool")
		}
	})
}

func TestChatDecisionCallsRequestReasoningAndFallBackWhenUnsupported(t *testing.T) {
	s := testServer(t)
	var refused atomic.Int32
	thinkingRequests := make(chan bool, 8)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		thinking := body["think"] == true
		thinkingRequests <- thinking
		if thinking {
			refused.Add(1)
			writeJSON(w, http.StatusBadRequest, M{"error": "synthetic-model does not support thinking"})
			return
		}
		json.NewEncoder(w).Encode(M{"message": M{"content": `{"faithful":true,"issues":[],"permissions":[]}`}, "done": true, "done_reason": "stop"})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": model.URL, "model": "synthetic-model"}}}, 200)
	// Verification deliberately disables reasoning; exercise the planning transport here.
	review := AnalysisRequest{Purpose: "chat_tools", Prompt: "Return a synthetic planning answer.", Reasoning: true, Input: M{"user_request": "Synthetic"}}
	policyJob(t, s, func(q *request) {
		if !boolean(q.llmThinkingConfig(review, q.llmRoute("chat_tools")), "thinking_effective") {
			t.Fatal("decision call does not request reasoning by default")
		}
		if boolean(q.llmThinkingConfig(AnalysisRequest{Purpose: "chat_intent"}, q.llmRoute("chat_intent")), "thinking_effective") {
			t.Fatal("classification call requests reasoning")
		}
		if boolean(q.llmThinkingConfig(review, M{"thinking": float64(0)}), "thinking_effective") {
			t.Fatal("explicit request-type setting did not disable reasoning")
		}
	})
	for i := 0; i < 2; i++ {
		_, err := s.job(context.Background(), func(q *request) bool {
			must(q.analysisValue(review))
			return true
		})
		if err != nil {
			t.Fatal("unsupported reasoning was not retried without it", err)
		}
	}
	if refused.Load() != 1 {
		t.Fatal("reasoning was requested again after the model refused it", refused.Load())
	}
}

func TestCompatibleServerRejectingReasoningEffortKeepsTemplateSwitch(t *testing.T) {
	s := testServer(t)
	bodies := make(chan M, 8)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			writeJSON(w, 200, M{"data": []M{{"id": "synthetic-compatible"}}})
			return
		}
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		bodies <- body
		if body["reasoning_effort"] != nil {
			writeJSON(w, http.StatusBadRequest, M{"error": M{"message": "reasoning_effort: input should be 'low', 'medium' or 'high'"}})
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": `{"faithful":true,"issues":[],"permissions":[]}`}}}}))
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-compatible"}}}, 200)
	// Verification deliberately disables reasoning; exercise the planning transport here.
	review := AnalysisRequest{Purpose: "chat_tools", Prompt: "Return a synthetic planning answer.", Reasoning: true, Input: M{"user_request": "Synthetic"}}
	for i := 0; i < 2; i++ {
		if _, err := s.job(context.Background(), func(q *request) bool { must(q.analysisValue(review)); return true }); err != nil {
			t.Fatal("rejected reasoning_effort was not retried without it", err)
		}
	}
	close(bodies)
	sent := []M{}
	for body := range bodies {
		sent = append(sent, body)
	}
	if len(sent) != 3 || sent[0]["reasoning_effort"] != "medium" || sent[1]["reasoning_effort"] != nil || sent[2]["reasoning_effort"] != nil || obj(sent[2], "chat_template_kwargs")["enable_thinking"] != true {
		t.Fatal("staged fallback did not keep the template reasoning switch", len(sent))
	}
}

func TestGoalReviewRecoversFromConflictingTemplateDefaults(t *testing.T) {
	s := testServer(t)
	var conflicts, successes atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			writeJSON(w, 200, M{"data": []M{{"id": "synthetic-template"}}})
			return
		}
		var payload M
		check(json.NewDecoder(r.Body).Decode(&payload))
		template := obj(payload, "chat_template_kwargs")
		if template["enable_thinking"] != false || payload["response_format"] == nil {
			t.Error("goal verification lost its format or its reasoning switch")
		}
		if template["reasoning_effort"] != "off" {
			conflicts.Add(1)
			writeJSON(w, 500, M{"error": M{"message": "Jinja Exception: Conflicting thinking settings: enable_thinking=false with reasoning_effort=high."}})
			return
		}
		if payload["reasoning_effort"] != nil {
			t.Error("the API-level effort can override the template")
		}
		successes.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": `{"faithful":true,"issues":[],"permissions":[]}`}}}}))
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": upstream.URL, "model": "synthetic-template"}}}, 200)
	for i := 0; i < 2; i++ {
		policyJob(t, s, func(q *request) {
			review := must(q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatGoalReview", Prompt: "Проверь учебное поручение", Input: M{"user_request": "Подготовь учебный документ"}}))
			if review["faithful"] != true {
				t.Fatal("missing verified decision", review)
			}
		})
	}
	if conflicts.Load() != 1 || successes.Load() != 2 {
		t.Fatal("repeated conflict or lost decision", conflicts.Load(), successes.Load())
	}
}

// Program mode passes tool results to the planner by reference: the stored
// body is read by a script and only selected facts reach model_output.
func TestToolResultReachesStepModelWithinBudget(t *testing.T) {
	rows := []M{{"run_id": newID(), "tool_id": "synthetic.list", "result": M{"id": "result-1", "text": strings.Repeat("Синтетический результат инструмента. ", 600)}}}
	// A large window shows the factual result to the step decision.
	row := chatModelObservations(rows, 131072)[0]
	if str(obj(row, "result"), "text") == "" {
		t.Fatal("tool result did not reach the step model", row)
	}
	// A small window replaces the oversized body with a digest and its reader.
	row = chatModelObservations(rows, 16384)[0]
	result := obj(row, "result")
	if result["text"] != nil || result["stored_result_run_id"] != rows[0]["run_id"] || result["digest"] == nil {
		t.Fatal("oversized result reached the model or lost its reader", row)
	}
	if str(obj(rows[0], "result"), "text") == "" {
		t.Fatal("projection mutated the stored result")
	}
}
