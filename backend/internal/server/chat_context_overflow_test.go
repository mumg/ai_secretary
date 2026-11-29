package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLLMServerWindowFields(t *testing.T) {
	for _, tc := range []struct {
		item M
		want int
	}{
		{M{"max_model_len": 32768}, 32768},          // vLLM
		{M{"meta": M{"n_ctx_train": 8192.0}}, 8192}, // llama.cpp server
		{M{"max_context_length": 65536}, 65536},     // LM Studio
		{M{"context_length": 4095}, 0},              // too small to be a window
		{M{"max_model_len": 1 << 30}, 0},            // not a window
		{M{"id": "synthetic-model"}, 0},
	} {
		if got := llmServerWindow(tc.item); got != tc.want {
			t.Fatalf("%v: got %d, want %d", tc.item, got, tc.want)
		}
	}
}

// The window belongs to the server: the chat processor reads it from the
// model list ahead of the decisions, a number set for the connection replaces
// it, and a window a server actually refused is the tighter fact. A server
// that reports nothing keeps the bounded follow-the-input mode.
func TestChatContextWindowComesFromServerThenConnectionSetting(t *testing.T) {
	s := testServer(t)
	turn, _ := compactionConversation(t, s, 1)
	var reported any = M{"data": []M{{"id": "synthetic-window-model", "max_model_len": 32768}}}
	var authorization []string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			authorization = append(authorization, r.Header.Get("Authorization"))
			writeJSON(w, 200, reported)
			return
		}
		t.Errorf("unexpected model call %s %s", r.Method, r.URL.Path)
	}))
	t.Cleanup(model.Close)
	// The worker reads the windows with its maintenance loop; a decision
	// itself sends no model list request.
	maintenance := func() { s.processChatServerWindows(t.Context()) }
	base := M{"label": "Synthetic window", "provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-window-model", "api_key": "synthetic-secret", "settings": M{}, "enabled": true}
	save := func(method, path string, body M, status int) M {
		t.Helper()
		return M(call(t, s, method, path, body, status).(map[string]any))
	}
	use := func(id string) {
		t.Helper()
		policyJob(t, s, func(q *request) { q.selectDefaultLLMConnection(id, false) })
	}
	decide := func(check func(M)) {
		t.Helper()
		policyJob(t, s, func(q *request) {
			q.workflowRun = M{"object_type": "chat", "object_id": turn["id"], "mode": "live"}
			packed, _, err := q.chatLLMInput(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatStepPlan", Input: M{"user_request": "Подготовь синтетический отчёт."}}, q.llmConfig(), 2048)
			if err != nil {
				t.Fatal(err)
			}
			check(obj(packed.(M), "context_window"))
		})
	}
	window := save("POST", "/api/v1/admin/llm/connections", base, 201)
	path := "/api/v1/admin/llm/connections/" + str(window, "id")
	use(str(window, "id"))
	decide(func(M) {})
	if len(authorization) != 0 {
		t.Fatal("a decision sent a model list request", authorization)
	}
	maintenance()
	if len(authorization) != 1 || authorization[0] != "Bearer synthetic-secret" {
		t.Fatal("the model list was not requested with the connection key", authorization)
	}
	decide(func(w M) {
		if num(w, "context_tokens") != 32768 || str(w, "budget_source") != "server_metadata" || !boolean(w, "server_limit_known") {
			t.Fatal("the window reported by the server was not used", string(workflowJSON(w)))
		}
	})

	configured := copyMap(base)
	configured["settings"] = M{"server_context_length": 65536}
	save("PUT", path, configured, 200)
	decide(func(w M) {
		if num(w, "context_tokens") != 65536 || str(w, "budget_source") != "connection_setting" || !boolean(w, "server_limit_known") {
			t.Fatal("the window set for the connection was not used", string(workflowJSON(w)))
		}
	})

	policyJob(t, s, func(q *request) {
		s.llmChatBudgets.Store(llmBudgetKey(q.llmConfig()), M{"budget": 24576, "source": "provider_refusal", "known": false})
	})
	decide(func(w M) {
		if num(w, "context_tokens") != 24576 || str(w, "budget_source") != "provider_refusal" || boolean(w, "server_limit_known") {
			t.Fatal("a window the server refused was replaced by a configured number", string(workflowJSON(w)))
		}
	})

	unknown := copyMap(base)
	unknown["label"], unknown["model"] = "Synthetic unknown window", "synthetic-unknown-model"
	reported = M{"data": []M{{"id": "synthetic-unknown-model"}}}
	second := save("POST", "/api/v1/admin/llm/connections", unknown, 201)
	use(str(second, "id"))
	maintenance()
	decide(func(w M) {
		if str(w, "budget_source") != "server_window_unknown" || boolean(w, "server_limit_known") || num(w, "context_tokens") > llmUnknownWindowCeiling {
			t.Fatal("a server without a reported window was treated as a known one", string(workflowJSON(w)))
		}
	})
	if len(authorization) != 2 {
		t.Fatal("a window was read for a connection that needs no lookup", authorization)
	}

	tooSmall := copyMap(base)
	tooSmall["settings"] = M{"server_context_length": 1024}
	save("POST", "/api/v1/admin/llm/connections", tooSmall, 422)
}

func TestChatAgentFailureBreaker(t *testing.T) {
	agent := M{}
	failed := func(summary string) (bool, bool) {
		if identical, stop := chatAgentFailedAssignment(agent, summary); stop {
			return identical, true
		}
		return false, false
	}
	// The same defect of another slide: identifiers and numbers do not count.
	for i := 0; i < chatAgentFailureLimit-1; i++ {
		if identical, stop := failed(fmt.Sprintf("Слайд %d не заменён: аргумент %s отклонён", i+1, newID())); stop || identical {
			t.Fatal("stopped before the limit")
		}
	}
	if identical, stop := failed("Слайд 9 не заменён: аргумент 11111111-1111-1111-1111-111111111111 отклонён"); !stop || !identical {
		t.Fatal("identical failures in a row did not stop the request")
	}
	// A continuation gets another bounded attempt.
	if _, stop := failed("Слайд 10 не заменён: аргумент 22222222-2222-2222-2222-222222222222 отклонён"); stop {
		t.Fatal("the count did not start over after the pause")
	}
	// A completed assignment clears the count.
	delete(agent, "agent_failure")
	if _, stop := failed("Слайд 11 не заменён: аргумент 33333333-3333-3333-3333-333333333333 отклонён"); stop {
		t.Fatal("a first failure stopped the request")
	}
	// Different failures still end a request that cannot make progress.
	agent = M{}
	for i := 1; i < chatAgentFailureRunLimit; i++ {
		if identical, stop := failed(fmt.Sprintf("Разное препятствие номер %d: %s", i, strings.Repeat("деталь ", i))); stop || identical {
			t.Fatal("different failures were counted as identical")
		}
	}
	if identical, stop := failed("Совсем другое препятствие"); !stop || identical {
		t.Fatal("a long run of different failures did not stop the request")
	}
	if signature := chatFailureSignature("Слайд 12: ref_abc123 отклонён"); chatFailureSignature("слайд 3: ref_zzz999 отклонён") != signature {
		t.Fatal("the same defect of another object did not read the same")
	}
}

// The optional sections are exhausted and the input still exceeds the window:
// the decision is taken with what is known to fit. The request and the plan
// stay, bodies keep their identifiers and readers, and the decision is told
// what it does not have.
func TestChatMinimalContextKeepsRequestAndPlan(t *testing.T) {
	request := "Подготовь синтетическую презентацию из трёх слайдов. " + strings.Repeat("Обязательное условие вымышленного поручения. ", 20) + "Финальный маркер GOAL-731."
	body := strings.Repeat("{\"text\":\"Нейтральный фрагмент исходного слайда.\",", 60) + "\"end\":true}"
	observations := []M{}
	for i := 0; i < 40; i++ {
		row := M{"tool_id": "office.presentation.slide.get", "status": "COMPLETED", "run_id": newID(), "arguments": M{"slide_number": i + 1, "blocks": strings.Repeat("блок ", 300)},
			"result": M{"id": newID(), "revision": 3, "slides_count": 3, "body": body}}
		if i%5 == 0 {
			row["status"], row["result"] = "REJECTED", nil
			row["error"] = "Аргумент отклонён контрактом"
		}
		observations = append(observations, row)
	}
	plan := M{"revision": 2, "cursor": 1, "steps": []M{
		{"id": "step-1", "title": "Черновик презентации", "tool_id": "office.presentation.create", "status": "COMPLETED"},
		{"id": "step-2", "title": "Слайд 1", "agent": M{"tool_ids": []string{"office.presentation.slide.put"}, "briefing": strings.Repeat("Требование к слайду. ", 400)}},
		{"id": "step-3", "title": "Показ", "tool_id": "office.presentation.preview", "status": "PENDING"},
	}}
	tools := []M{
		{"id": "core.tools.search", "description": "Search tools"},
		{"id": "office.presentation.slide.put", "description": "Put slide", "input_schema": M{"type": "object", "required": []string{"blocks"}, "properties": M{"blocks": M{"type": "array", "description": strings.Repeat("Схема блока. ", 500)}}}},
	}
	for i := 0; i < 12; i++ {
		tools = append(tools, M{"id": fmt.Sprintf("synthetic.preferred_%d", i), "description": "Preferred contract", "input_schema": M{"type": "object", "properties": M{"query": M{"type": "string", "description": strings.Repeat("Описание аргумента. ", 300)}}}})
	}
	history := []M{}
	for i := 0; i < 12; i++ {
		history = append(history, M{"role": "user", "content": fmt.Sprintf("Нейтральное сообщение %d. ", i) + strings.Repeat("Подробность прежней переписки. ", 200), "history_index": i})
	}
	input := M{
		"user_request": request, "plan": plan, "tools": tools, "history": history, "observations": observations,
		"preferred_tool_ids":     []string{"synthetic.preferred_0", "synthetic.preferred_1", "office.presentation.slide.put"},
		"available_skills":       []M{{"id": "synthetic.skill", "description": "Навык"}},
		"application_info":       M{"notes": strings.Repeat("Сведения о приложении. ", 200)},
		"execution_plan_history": []M{{"revision": 1, "steps": []M{{"title": strings.Repeat("Прежний шаг. ", 300)}}}},
		"active_skills":          []M{{"id": "synthetic.skill", "status": "active", "instructions": strings.Repeat("Инструкция навыка. ", 1500)}},
		"skill_resources":        []M{{"file_id": newID(), "skill_id": "synthetic.skill", "status": "loaded", "result": M{"path": "reference.md", "size_bytes": 90000, "text": strings.Repeat("Текст ресурса навыка. ", 2000)}}},
		"context_preparation": []M{
			{"tool_id": "core.files.read_text", "arguments": M{"file_id": newID()}, "result": M{"id": newID(), "revision": 1, "text": strings.Repeat("Новейшее чтение источника. ", 1500)}},
			{"tool_id": "core.files.read_text", "arguments": M{"file_id": newID()}, "result": M{"id": newID(), "revision": 1, "text": strings.Repeat("Прежнее чтение источника. ", 1500)}},
		},
		"current_previews": M{"slides": strings.Repeat("превью ", 2000)},
	}
	const contextTokens, outputTokens = 16384, 2048
	packed, err := packChatInput(input, "Instruction", nil, contextTokens, outputTokens)
	if err != nil {
		t.Fatal(err)
	}
	window := obj(packed, "context_window")
	if num(window, "input_tokens_estimated")+num(window, "output_tokens_reserved") > contextTokens {
		t.Fatal("the minimal context still exceeds the window", string(workflowJSON(window)))
	}
	if str(packed, "user_request") != request || boolean(packed, "user_request_truncated") {
		t.Fatal("the request was shortened although sections could be left out")
	}
	steps := workflowRecords(obj(packed, "plan")["steps"])
	if len(steps) != 3 || str(steps[0], "tool_id") != "office.presentation.create" || str(steps[2], "id") != "step-3" {
		t.Fatal("the plan did not survive", string(workflowJSON(steps)))
	}
	left := strings.Join(stringsArray(window["minimal_context"]), " ")
	for _, name := range []string{"observations", "skill_resources", "active_skills", "tools", "history"} {
		if !strings.Contains(left, name) {
			t.Fatalf("the decision is not told that %s was left out: %s", name, left)
		}
	}
	if len(workflowRecords(packed["available_skills"])) != 0 || len(obj(packed, "available_skills_reader")) == 0 {
		t.Fatal("the skill catalog was not left out")
	}
	// Bodies keep their identity and the reader; the newest results stay.
	rows := workflowRecords(packed["observations"])
	compacted := 0
	for i, row := range rows {
		// The latest calls keep their arguments: the model corrects them.
		if i < len(rows)-chatMinimalKeptResults && len(obj(row, "arguments")) != 0 {
			t.Fatal("arguments of an old call were kept", string(workflowJSON(row["arguments"])))
		}
		if boolean(row, "context_compacted") {
			compacted++
			if str(obj(row, "result"), "reader") != "core.execution.result" || str(row, "run_id") == "" || num(obj(row, "result"), "revision") != 3 {
				t.Fatal("a left-out body lost its reader, identifier or revision", string(workflowJSON(row)))
			}
		}
	}
	if compacted == 0 || len(rows) != len(observations) {
		t.Fatal("no result body was left out", compacted, len(rows))
	}
	if newest := rows[len(rows)-1]; boolean(newest, "context_compacted") || !strings.Contains(str(obj(newest, "result"), "body"), "Нейтральный фрагмент") {
		t.Fatal("the newest result was cut before the older bodies")
	}
	skill := workflowRecords(packed["active_skills"])[0]
	if utf8.RuneCountInString(str(skill, "instructions")) > 3*chatMinimalSkillTokens || skill["instructions_omitted"] == nil {
		t.Fatal("the skill instructions were not reduced to a brief")
	}
	if text := str(obj(workflowRecords(packed["skill_resources"])[0], "result"), "text_omitted"); text == "" {
		t.Fatal("the skill resource text was not left out")
	}
	kept := workflowRecords(packed["tools"])
	if len(kept) != 2 || str(kept[1], "id") != "office.presentation.slide.put" {
		ids := []string{}
		for _, tool := range kept {
			ids = append(ids, str(tool, "id"))
		}
		t.Fatal("contracts the plan does not name were kept", ids)
	}
	if !boolean(packed, "catalog_partial") {
		t.Fatal("the decision is not told that the catalog is partial")
	}
	preparation := workflowRecords(packed["context_preparation"])
	if !boolean(preparation[1], "context_compacted") {
		t.Fatal("earlier preparation reads were not indexed")
	}
}

// Nothing can be left out of a prompt whose instruction alone is larger than
// the window: the request still fails instead of sending what cannot fit.
func TestChatContextStillFailsWithoutRoomForInstruction(t *testing.T) {
	_, err := packChatInput(M{"user_request": "Синтетический запрос."}, strings.Repeat("Инструкция. ", 4000), nil, 4096, 512)
	if err == nil {
		t.Fatal("an instruction larger than the window was accepted")
	}
}

// A tool search lists each tool once across the searches of a request. The
// summaries used to repeat in every search what tools already carries: four
// searches of one request of the installed application stacked four lists.
func TestChatObservationsIndexToolSearchesWithoutRepeats(t *testing.T) {
	items := func(ids ...string) []M {
		list := []M{}
		for _, id := range ids {
			list = append(list, M{"id": id, "name": "Синтетический инструмент", "description": "Описание найденного инструмента", "input_schema": M{"type": "object"}})
		}
		return list
	}
	search := func(query string, result M) M {
		result["mode"], result["total"], result["truncated"] = "lexical", 94, false
		return M{"tool_id": "core.tools.search", "status": "COMPLETED", "run_id": newID(), "arguments": M{"query": query}, "result": result}
	}
	rows := []M{
		search("office:put_presentation_slide", M{"items": items("office:put_presentation_slide", "office:get_presentation_slide", "core.review")}),
		search("office:save_presentation", M{"items": items("office:put_presentation_slide", "office:save_presentation")}),
		search("office:preview_presentation", M{"items": items("office:put_presentation_slide", "office:save_presentation")}),
		search("zzzqqqxxx", M{"items": []M{}, "instruction": "Подходящих функций не найдено: назовите действие иначе."}),
	}
	view := chatModelObservations(rows)
	if len(view) != len(rows) {
		t.Fatal("search records were dropped instead of indexed")
	}
	found := func(i int) []string { return stringsArray(obj(view[i], "result")["found"]) }
	if strings.Join(found(0), ",") != "office:put_presentation_slide,office:get_presentation_slide,core.review" || int(num(obj(view[0], "result"), "already_listed")) != 0 {
		t.Fatal("the first search must list every tool it found", string(workflowJSON(view[0])))
	}
	if strings.Join(found(1), ",") != "office:save_presentation" || int(num(obj(view[1], "result"), "already_listed")) != 1 {
		t.Fatal("a tool of an earlier search was listed again", string(workflowJSON(view[1])))
	}
	if len(found(2)) != 0 || int(num(obj(view[2], "result"), "already_listed")) != 2 {
		t.Fatal("a search that found nothing new repeated its tools", string(workflowJSON(view[2])))
	}
	if !strings.Contains(str(obj(view[3], "result"), "instruction"), "не найдено") {
		t.Fatal("the empty-search instruction was lost")
	}
	if text := string(workflowJSON(view)); strings.Contains(text, "Описание найденного инструмента") || strings.Contains(text, "input_schema") {
		t.Fatal("search summaries repeat the contracts that tools carries")
	}
	if len(workflowRecords(obj(rows[0], "result")["items"])) != 3 {
		t.Fatal("the stored search result was changed")
	}
	// The receipt of a native call stays that call's own result.
	receipt := chatModelObservations([]M{
		{"tool_id": "core.tools.search", "status": "COMPLETED", "run_id": newID(), "native_call": M{"id": "call_synthetic", "name": "tools_search"},
			"arguments": M{"query": "office:put_presentation_slide"}, "result": M{"items": items("office:put_presentation_slide"), "mode": "lexical", "total": 94, "truncated": false}},
	})[0]
	if items := workflowRecords(obj(receipt, "result")["items"]); len(items) != 1 || str(items[0], "id") != "office:put_presentation_slide" || str(items[0], "description") == "" {
		t.Fatal("a native call lost the list of what it found", string(workflowJSON(receipt)))
	}
}
