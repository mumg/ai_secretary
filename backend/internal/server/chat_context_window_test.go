package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"
)

func chatWorkingDiscussionFixture(t *testing.T, s *Server) M {
	t.Helper()
	previous := chatContextFixture(t, s, "", "Подготовь учебный документ из четырёх страниц.", true)
	policySQL(t, s, "UPDATE chat_requests SET answer=$2 WHERE id=$1", previous["id"], "На четвёртой странице «Целевая схема» выбрана иллюстрация «Архитектурный контур».")
	pages := []M{}
	for _, title := range []string{"Обзор проекта", "Проверка условий", "Целевая схема", "Среда выполнения"} {
		pages = append(pages, M{"id": newID(), "title": title, "notes": "Учебное содержание", "blocks": []M{{"type": "text", "text": title, "x": .6, "y": .4, "w": 11., "h": 1., "font_size": 28}}})
	}
	contextSave(t, s, previous, M{"title": "Учебный документ", "summary": "Четыре страницы, пока только заголовки; графика не выбрана.", "value": M{"filename": "neutral-document.pptx", "slides": pages}})
	return chatContextFixture(t, s, str(previous, "session_id"), "Как называется четвёртая страница сохранённого документа и какая графика на ней фактически выбрана? Ответь коротко по текущему макету.", false)
}

func TestAllChatCallsReceiveSavedWorkingIndex(t *testing.T) {
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	s := testServer(t)
	current := chatWorkingDiscussionFixture(t, s)
	foreign := chatContextFixture(t, s, "", "Чужой учебный документ FOREIGN-117", true)
	contextSave(t, s, foreign, M{"title": "FOREIGN-117", "value": M{"slides": []M{{"id": newID(), "title": "Чужая страница"}}}})
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"id": newID(), "object_type": "chat", "object_id": current["id"], "mode": "live"}
		for _, purpose := range []AnalysisPurpose{"chat_intent", "chat_conversation", "chat_tools"} {
			packed, _, err := q.chatLLMInput(AnalysisRequest{Purpose: purpose, Input: M{"query": current["query"]}}, M{"provider": "openai_compatible", "model": "synthetic-index"}, 0)
			if err != nil {
				t.Fatal(err)
			}
			index := workflowRecords(obj(M{"input": packed}, "input")["working_context"])
			if len(index) != 1 || strings.Contains(string(workflowJSON(index)), "FOREIGN-117") {
				t.Fatal("Saved state missing or crossed chat scope", purpose, index)
			}
			// Titles and collection paths identify the current pages; full bodies
			// stay behind the versioned reader, including non-title notes.
			paths := []string{}
			for _, field := range workflowRecords(obj(index[0], "overview")["fields"]) {
				paths = append(paths, str(field, "path"))
			}
			pages := workflowRecords(obj(index[0], "overview")["pages"])
			if num(index[0], "revision") != 1 || !validUUID(str(index[0], "id")) || !strings.Contains(strings.Join(paths, ","), "/slides") || len(pages) != 4 || pages[3]["title"] != "Среда выполнения" || strings.Contains(string(workflowJSON(index)), "Учебное содержание") {
				t.Fatal("Working index lost the current reference or repeated page bodies", purpose, index[0])
			}
		}
	})
}

func TestLongChatSourceUsesToolsInsteadOfArchiveSearch(t *testing.T) {
	s := testServer(t)
	var agentCalled atomic.Bool
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "search"}
		}
		if str(input, "phase") != "" {
			agentCalled.Store(true)
		}
		return M{"understanding": M{"goal": "Выделить факты из полного исходника", "completion_criteria": []string{"Ответить по исходнику"}, "scope": []string{"Только текущий исходник"}}, "action": "answer", "answer": "SOURCE-BEGIN-714 и SOURCE-END-815 сохранены."}
	})
	text := "Прочитай материал и выдели контрольные факты. SOURCE-BEGIN-714.\n" + strings.Repeat("Нейтральное содержание исходного материала.\n", 800) + "\nSOURCE-END-815."
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": text}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 25)
	policyJob(t, s, func(q *request) {
		row := q.get("chat_requests", turn["id"])
		if row["status"] != "COMPLETED" {
			t.Fatal("Long source still failed", row["status"], row["error"])
		}
		if !agentCalled.Load() {
			t.Fatal("Long source bypassed the source reader agent")
		}
		if row["query"] != text {
			t.Fatal("Long source was truncated")
		}
	})
}

func TestChatContextFollowsModelTokensAndRetainsSourcePointers(t *testing.T) {
	text := "# Вымышленный план\n\n" + strings.Repeat("Технические детали демонстрационного материала.\n", 1000) + "\nПоследнее условие: сохранить исходный порядок."
	source := M{"request_id": newID(), "field": "query", "sha256": ragDigest(text), "total_chars": utf8.RuneCountInString(text)}
	input := M{"user_request": "Повтори создание файла", "request_source": M{}, "history": []M{{"role": "user", "content": text, "source": source, "history_index": 0}, {"role": "assistant", "content": "Ранее инструмент отсутствовал", "history_index": 1}}}
	small, err := packChatInput(input, "Служебная инструкция", nil, 4096, 512)
	if err != nil {
		t.Fatal(err)
	}
	large, err := packChatInput(input, "Служебная инструкция", nil, 16384, 2048)
	if err != nil {
		t.Fatal(err)
	}
	a, b := workflowRecords(small["history"])[0], workflowRecords(large["history"])[0]
	if len(str(a, "content")) >= len(str(b, "content")) || obj(a, "source")["request_id"] != source["request_id"] || !boolean(a, "content_truncated") || num(a, "history_index") != 0 {
		t.Fatal("context did not scale with model window or lost its stable pointer")
	}
	if !strings.Contains(str(a, "content"), "Последнее условие") {
		t.Fatal("excerpt omitted the source tail")
	}
	if str(workflowRecords(input["history"])[0], "content") != text {
		t.Fatal("model context mutated stored source")
	}
	for _, packed := range []M{small, large} {
		w := obj(packed, "context_window")
		if num(w, "input_tokens_estimated")+num(w, "output_tokens_reserved") > num(w, "context_tokens") {
			t.Fatal("full input and reply exceed runner context")
		}
	}
}

func TestChatSourcePagesPreserveUnicodeNewlinesAndIsolation(t *testing.T) {
	s := testServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	text := "    Первый блок кода\n\n# Демонстрационный материал\n\n" + strings.Repeat("- **Пункт**\n  Продолжение с отступом.\n", 400) + "\n```text\n  Конец\n```\n"
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": text}, 202).(map[string]any))
	if turn["query"] != text {
		t.Fatal("HTTP submission flattened or clipped Markdown")
	}
	policyJob(t, s, func(q *request) {
		current := q.get("chat_requests", str(turn, "id"))
		offset := 0
		full := ""
		pages := 0
		for {
			page := q.chatReadMessage(current, M{"request_id": turn["id"], "field": "query", "offset": offset, "token_limit": 128})
			part := str(page, "text")
			if part == "" {
				t.Fatal("page made no progress")
			}
			if (genericTokenCount(part)*5+3)/4 > 128 {
				t.Fatal("source page exceeded token budget")
			}
			full += part
			pages++
			if !boolean(page, "has_more") {
				break
			}
			offset = int(num(page, "next_offset"))
		}
		if full != text || pages < 2 {
			t.Fatal("source paging lost Unicode, newlines or content")
		}
	})
	other := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	foreign := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": other["id"], "query": "Чужой синтетический запрос"}, 202).(map[string]any))
	// Exercise the public workflow boundary, including same-session restrictions.
	run := previewRun(t, s, turn, "core.chat_context.read_message", M{"request_id": foreign["id"]})
	policyJob(t, s, func(q *request) {
		failed := q.wfRows(`SELECT error FROM wf_steps WHERE run_id=$1 AND error IS NOT NULL`, run)
		if len(failed) == 0 {
			t.Fatal("source reader did not reject another conversation")
		}
	})
}

func TestChatTaskStateSurvivesRestartAndCoverageRequiresWholeSource(t *testing.T) {
	s := testServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	var source, repeat M
	policyJob(t, s, func(q *request) {
		source = q.insert("chat_requests", M{"session_id": session["id"], "query": "Создай синтетическую презентацию\n\n- Условие А\n- Условие Б", "answer": "Инструмент отсутствовал", "status": "COMPLETED", "context_valid": true})
	})
	repeat = M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Повтори, инструменты подключены"}, 202).(map[string]any))
	policyJob(t, s, func(q *request) {
		q.chatRememberTaskSelection(q.get("chat_requests", str(repeat, "id")), M{"continuation_request_id": source["id"]})
	})
	restarted := New(s.Pool, s.Config, s.Version)
	policyJob(t, restarted, func(q *request) {
		current := q.get("chat_requests", str(repeat, "id"))
		snapshot := q.chatTaskSnapshot(current)
		if len(stringsArray(snapshot["source_requests"])) != 1 || stringsArray(snapshot["source_requests"])[0] != source["id"] {
			t.Fatal("task source linkage did not survive restart")
		}
		original := M{"id": repeat["id"]}
		if len(q.chatMissingSources(original, M{})) != 2 {
			t.Fatal("unread sources were treated as complete")
		}
		rows := []M{q.get("chat_requests", str(source, "id")), current}
		spans := []M{}
		for _, row := range rows {
			ref := chatMessageSource(row, "query")
			ref["offset"], ref["end"] = 0, utf8.RuneCountInString(str(row, "query"))
			spans = append(spans, ref)
		}
		first := copyMap(spans[0])
		first["end"] = 10
		q.chatRecordSourceRanges(repeat["id"], []M{first, spans[1]})
		if len(q.chatMissingSources(original, M{})) != 1 {
			t.Fatal("partial source was reported fully read")
		}
		q.chatRecordSourceRanges(repeat["id"], spans)
		if len(q.chatMissingSources(original, M{})) != 0 {
			t.Fatal("full source coverage was not recognized")
		}
	})
}

func TestChatRemoteContextRepackingLearnsFromRefusalWithoutLosingSource(t *testing.T) {
	s := testServer(t)
	const limit = 18000
	calls, refusals := 0, 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		tokens, _ := llmInputEstimate(workflowRecords(body["messages"]), generationSchema("ChatIntent", M{}))
		if tokens > limit {
			refusals++
			writeJSON(w, 400, M{"error": "input is longer than the model context length", "code": "context_length_exceeded"})
			return
		}
		writeJSON(w, 200, M{"message": M{"content": `{"category":"tools","continuation_request_id":null}`}, "done": true, "done_reason": "stop"})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL, "model": "synthetic-window-model"}}}, 200)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	text := "Создай документ.\n" + strings.Repeat("Исходные технические сведения.\n", 4500)
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": text}, 202).(map[string]any))
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"], "mode": "live"}
		result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_intent", Prompt: "Определи категорию запроса", Schema: "ChatIntent", Input: M{"user_request": text, "classification_only": true}})
		if err != nil || result["category"] != "tools" {
			t.Fatal("provider refusal did not repack the context", err)
		}
		if refusals == 0 || calls < 2 || calls > 5 {
			t.Fatal("no bounded adaptive packing happened", calls, refusals)
		}
		// Merely receiving a rejected prompt, or a classification excerpt, cannot
		// authorize completion of a file task as if its source had been read.
		if len(q.chatMissingSources(M{"id": turn["id"]}, M{})) != 1 {
			t.Fatal("rejected/classification input counted as source consumption")
		}
		if q.get("chat_requests", turn["id"])["query"] != text {
			t.Fatal("repacking modified the durable source")
		}
		old := refusals
		_, err = q.analysisValue(AnalysisRequest{Purpose: "chat_intent", Prompt: "Определи категорию запроса", Schema: "ChatIntent", Input: M{"user_request": text, "classification_only": true}})
		if err != nil || refusals != old {
			t.Fatal("learned model budget was not reused", err)
		}
	})
}

func TestChatCannotFinishFromAnUnreadContinuedSource(t *testing.T) {
	s := testServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	var source M
	policyJob(t, s, func(q *request) {
		source = q.insert("chat_requests", M{"session_id": session["id"], "query": "Создай документ по полному материалу.\n" + strings.Repeat("Обязательные синтетические условия.\n", 1500), "answer": "Ранее инструмент отсутствовал.", "status": "COMPLETED", "context_valid": true})
	})
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools", "continuation_request_id": source["id"]}
		}
		return M{"understanding": M{"goal": "Повторить создание документа по полному материалу", "completion_criteria": []string{"Сохранён готовый документ"}, "scope": []string{"Только исходный синтетический материал"}}, "plan": []string{}, "current_step": "Ответить", "action": "answer", "answer": "Готово", "completion": M{"status": "achieved", "basis": "Synthetic unsupported claim"}}
	}, nil, nil, func(input M) any {
		readToEnd := false
		for _, observation := range workflowRecords(input["observations"]) {
			result := obj(observation, "result")
			if observation["tool_id"] == "core.chat_context.read_message" && boolean(observation, "server_read") && !boolean(result, "has_more") {
				readToEnd = true
			}
		}
		if !readToEnd {
			t.Error("completion review ran before the missing source was read to its end")
		}
		return M{"valid": false, "issues": []string{"Чтение материала не подтверждает создание документа."}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Повтори"}, 202).(map[string]any))
	s.processChat(context.Background())
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] == "COMPLETED" {
		t.Fatal("unread original document was falsely completed")
	}
	policyJob(t, s, func(q *request) {
		found := false
		for _, step := range q.wfRows(`SELECT input FROM wf_steps WHERE run_id IN (SELECT id FROM wf_runs WHERE object_type='chat' AND object_id=$1)`, turn["id"]) {
			for _, ob := range workflowRecords(obj(obj(obj(step, "input"), "context"), "tool_agent")["observations"]) {
				if ob["status"] == "incomplete_sources" {
					found = true
				}
			}
		}
		if !found {
			t.Fatal("planner did not receive the missing source and continuation cursor")
		}
	})
}

func TestChatTaskSourcesSurviveBeyondTheRecentHistoryIndex(t *testing.T) {
	s := testServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	var root, last M
	policyJob(t, s, func(q *request) {
		root = q.insert("chat_requests", M{"session_id": session["id"], "query": "Создай документ по вымышленному плану", "status": "COMPLETED", "context_valid": true})
	})
	policyJob(t, s, func(q *request) {
		last = q.insert("chat_requests", M{"session_id": session["id"], "query": "Повтори после подключения инструмента", "status": "COMPLETED", "context_valid": true})
		last["history"] = q.chatSessionHistory(last)
		q.chatSaveTaskUnderstanding(last, M{"goal": "Создать документ по прежнему плану", "context_message_indexes": []int{0}})
	})
	for i := 0; i < 12; i++ {
		policyJob(t, s, func(q *request) {
			next := q.insert("chat_requests", M{"session_id": session["id"], "query": "Повтори ту же задачу", "status": "COMPLETED", "context_valid": true})
			q.chatRememberTaskSelection(next, M{"continuation_request_id": last["id"]})
			last = next
		})
	}
	policyJob(t, s, func(q *request) {
		for _, h := range workflowRecords(q.chatSessionHistory(last)) {
			if h["request_id"] == root["id"] {
				t.Fatal("fixture did not exceed the recent index")
			}
		}
		found := false
		for _, id := range stringsArray(q.chatTaskSnapshot(last)["source_requests"]) {
			found = found || id == root["id"]
		}
		if !found {
			t.Fatal("resolved source identity was tied to a temporary history index")
		}
		page := q.chatReadMessage(last, M{"request_id": root["id"]})
		if page["text"] != root["query"] {
			t.Fatal("old source cannot be read through the saved task reference")
		}
	})
}

func TestChatContextCompactionKeepsOriginalReaderAndCursor(t *testing.T) {
	originalRun, readerRun, requestID := newID(), newID(), newID()
	for _, kind := range []string{"core.execution.result", "core.chat_context.read_message"} {
		result := M{"text": strings.Repeat("Текст исходника ", 5000), "request_id": requestID, "field": "query", "offset": 123, "next_offset": 456, "total_chars": 999}
		input := M{"observations": []M{{"tool_id": kind, "run_id": readerRun, "arguments": M{"run_id": originalRun}, "result": result}, {"tool_id": "synthetic.latest", "result": M{"state": "ready"}}}}
		packed, err := packChatInput(input, "Instruction", nil, 4096, 512)
		if err != nil {
			t.Fatal(err)
		}
		row := workflowRecords(packed["observations"])[0]
		page := obj(row, "result")
		if !boolean(row, "context_compacted") {
			t.Fatal("fixture did not require compaction")
		}
		if kind == "core.execution.result" && page["run_id"] != originalRun {
			t.Fatal("result page was wrapped around its own read step")
		}
		if kind == "core.chat_context.read_message" && (page["reader"] != kind || page["request_id"] != requestID || num(page, "next_offset") != 456) {
			t.Fatal("message source reader or cursor was lost")
		}
	}
}

func TestChatContextRetainsTheNewlyDiscoveredToolContract(t *testing.T) {
	selected := M{"id": "synthetic.create_document", "instructions": "Create the requested document", "input_schema": M{"type": "object"}}
	optional := M{"id": "synthetic.unrelated", "instructions": strings.Repeat("Unrelated details ", 8000)}
	input := M{"tools": []M{selected, optional}, "preferred_tool_ids": []string{"synthetic.create_document"}}
	packed, err := packChatInput(input, "Instruction", nil, 4096, 512)
	if err != nil {
		t.Fatal(err)
	}
	tools := workflowRecords(packed["tools"])
	if len(tools) != 1 || tools[0]["id"] != selected["id"] || !boolean(packed, "catalog_partial") {
		t.Fatal("the tool just discovered for the current step was hidden")
	}
}

func TestChatServerReadsMissingSourcesInsteadOfStalling(t *testing.T) {
	s := testServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	var source M
	policyJob(t, s, func(q *request) {
		source = q.insert("chat_requests", M{"session_id": session["id"], "query": "Подготовь ответ по полному материалу.\n" + strings.Repeat("Синтетическое условие.\n", 400) + "Финальный код: OMEGA-942.", "answer": "Принято.", "status": "COMPLETED", "context_valid": true})
	})
	sawSource := false
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools", "continuation_request_id": source["id"]}
		}
		for _, observation := range workflowRecords(input["observations"]) {
			if observation["tool_id"] == "core.chat_context.read_message" && boolean(observation, "server_read") && strings.Contains(str(obj(observation, "result"), "text"), "OMEGA-942") {
				sawSource = true
			}
		}
		return M{"understanding": M{"goal": "Ответить по полному материалу", "completion_criteria": []string{"Ответ учитывает весь материал"}, "scope": []string{"Только синтетический материал"}}, "plan": []string{}, "current_step": "Ответить", "action": "answer", "answer": "Финальный код: OMEGA-942", "completion": M{"status": "achieved", "basis": "Материал прочитан"}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Повтори"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 20)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || row["control_state"] == "PAUSED" || !sawSource {
		t.Fatal("missing source was not delivered by the server", row["status"], row["control_state"], sawSource)
	}
}

// A self-hosted server with an unknown window may neither refuse nor answer
// an oversized prompt: it stays silent until the idle deadline. Such a silent
// timeout repacks the input like a refusal instead of repeating it unchanged.
func TestChatSilentPromptTimeoutRepacksUnknownWindow(t *testing.T) {
	s := testServer(t)
	const limit = 18000
	calls, hangs := 0, 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		tokens, _ := llmInputEstimate(workflowRecords(body["messages"]), generationSchema("ChatIntent", M{}))
		if tokens > limit {
			hangs++
			<-r.Context().Done()
			return
		}
		writeJSON(w, 200, M{"message": M{"content": `{"category":"tools","continuation_request_id":null}`}, "done": true, "done_reason": "stop"})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL, "model": "synthetic-silent-model", "request_timeout_seconds": 10}}}, 200)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	text := "Создай документ.\n" + strings.Repeat("Исходные технические сведения.\n", 4500)
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": text}, 202).(map[string]any))
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"], "mode": "live"}
		result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_intent", Prompt: "Определи категорию запроса", Schema: "ChatIntent", Input: M{"user_request": text, "classification_only": true}})
		if err != nil || result["category"] != "tools" {
			t.Fatal("silent timeout did not repack the context", err, calls, hangs)
		}
		if hangs == 0 || calls < 2 || calls > 5 {
			t.Fatal("no bounded adaptive packing happened", calls, hangs)
		}
		old := hangs
		if _, err = q.analysisValue(AnalysisRequest{Purpose: "chat_intent", Prompt: "Определи категорию запроса", Schema: "ChatIntent", Input: M{"user_request": text, "classification_only": true}}); err != nil || hangs != old {
			t.Fatal("learned model budget was not reused", err)
		}
	})
}
