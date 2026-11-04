package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// These fixtures contain only synthetic data; keep SQL failures actionable.
func chatContextTestJob(t *testing.T, s *Server, fn func(*request)) {
	t.Helper()
	policyJob(t, s, func(q *request) {
		defer func() {
			if v := recover(); v != nil {
				t.Errorf("Synthetic context operation: %v", v)
				panic(v)
			}
		}()
		fn(q)
	})
}

func chatContextFixture(t *testing.T, s *Server, session, query string, completed bool) M {
	t.Helper()
	var row M
	chatContextTestJob(t, s, func(q *request) {
		if session == "" {
			session = str(q.insert("chat_sessions", M{"title": "Нейтральный разговор"}), "id")
		}
		status := "PENDING"
		if completed {
			status = "COMPLETED"
		}
		row = q.insert("chat_requests", M{"session_id": session, "query": query, "answer": "", "status": status, "context_valid": true})
	})
	return row
}

func drainChatContextIndex(t *testing.T, s *Server) {
	t.Helper()
	for i := 0; i < 150; i++ {
		if !s.processChatContextIndex(t.Context()) {
			return
		}
	}
	t.Fatal("Context index did not become idle")
}

func TestChatContextSemanticIsolationAndVersions(t *testing.T) {
	var calls atomic.Int64
	encoder := syntheticConceptEmbeddings(t, &calls)
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	t.Setenv("RAG_EMBEDDING_URL", encoder.URL+"/v1/embeddings")
	s := testServer(t)
	a := chatContextFixture(t, s, "", "Смета пилота KITE-731 утверждена на 45 ячеек.", true)
	b := chatContextFixture(t, s, "", "Смета другого разговора SECRET-842 на 99 ячеек.", true)
	current := chatContextFixture(t, s, str(a, "session_id"), "Что решили о финансировании?", false)
	drainChatContextIndex(t, s)
	var sourceID string
	chatContextTestJob(t, s, func(q *request) {
		result := q.chatSearchContext(current, M{"query": "финансирование"})
		if result["mode"] != "hybrid" || len(workflowRecords(result["items"])) != 1 || !strings.Contains(string(workflowJSON(result)), "KITE-731") || strings.Contains(string(workflowJSON(result)), "SECRET-842") {
			t.Fatal("Meaning or isolation lost", result)
		}
		sourceID = str(workflowRecords(result["items"])[0], "source_id")
		// Reuses a request-scoped vector; the second lookup still applies SQL scope.
		before := calls.Load()
		q.chatSearchContext(current, M{"query": "финансирование"})
		if calls.Load() != before {
			t.Fatal("Query vector was not reused")
		}
	})
	_, err := s.job(t.Context(), func(q *request) bool { q.chatReadContextSource(b, M{"source_id": sourceID}); return true })
	if api, ok := err.(apiError); !ok || api.Status != 404 {
		t.Fatal("Cross-chat source read succeeded", err)
	}
	chatContextTestJob(t, s, func(q *request) {
		q.exec("UPDATE chat_requests SET query='График отпусков изменён.' WHERE id=$1", a["id"])
	})
	chatContextTestJob(t, s, func(q *request) {
		if items := workflowRecords(q.chatSearchContext(current, M{"query": "финансирование"})["items"]); len(items) != 0 {
			t.Fatal("Stale vector returned cancelled source", items)
		}
	})
	drainChatContextIndex(t, s)
	chatContextTestJob(t, s, func(q *request) {
		if len(workflowRecords(q.chatSearchContext(current, M{"query": "отпуск"})["items"])) != 1 {
			t.Fatal("Updated source missing")
		}
		if num(q.one("SELECT count(*) n FROM rag_documents WHERE kind='memory'"), "n") != 0 || num(q.one("SELECT count(*) n FROM memory_entries"), "n") != 0 {
			t.Fatal("Chat data leaked into global memory")
		}
	})
}

func TestChatContextDeletionWinsAgainstInFlightEmbedding(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var blocking atomic.Bool
	encoder := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		if blocking.Load() {
			close(entered)
			<-release
		}
		rows := []M{}
		for i := range body["input"].([]any) {
			v := make([]float32, 768)
			v[0] = 1
			rows = append(rows, M{"index": i, "embedding": v})
		}
		writeJSON(w, 200, M{"data": rows})
	}))
	t.Cleanup(encoder.Close)
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	t.Setenv("RAG_EMBEDDING_URL", encoder.URL+"/v1/embeddings")
	s := testServer(t)
	row := chatContextFixture(t, s, "", "Синтетическое решение DELETE-RACE-731", true)
	if !s.processChatContextIndex(t.Context()) {
		t.Fatal("Lexical preparation missing")
	}
	blocking.Store(true)
	done := make(chan bool, 1)
	go func() { done <- s.processChatContextIndex(t.Context()) }()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("Embedding was not started")
	}
	deleted := make(chan struct{})
	go func() {
		call(t, s, "DELETE", "/api/v1/chat/sessions/"+str(row, "session_id"), nil, 204)
		close(deleted)
	}()
	select {
	case <-deleted:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("Deleting chat blocked on embedding HTTP call")
	}
	close(release)
	<-done
	chatContextTestJob(t, s, func(q *request) {
		for _, table := range []string{"chat_context_sources", "chat_context_chunks", "chat_context_query_vectors", "chat_context_selections", "chat_context_items", "chat_session_compactions"} {
			if num(q.one("SELECT count(*) n FROM "+table), "n") != 0 {
				t.Fatal("Deleted chat resurrected", table)
			}
		}
	})
}

func decisionEntry(row M, text string) M {
	return M{"key": "delivery-mode", "kind": "constraint", "status": "confirmed", "text": text, "sources": []M{{"request_id": row["id"], "field": "query", "quote": row["query"]}}}
}

func TestChatDecisionsSurviveRestartAndCompactionWithProvenance(t *testing.T) {
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Отчёт пока не отправлять, сначала согласовать.", true)
	var saved M
	chatContextTestJob(t, s, func(q *request) {
		saved = q.chatRememberDecisions(original, M{"revision": 0, "entries": []M{decisionEntry(original, "Перед отправкой необходимо согласование.")}})
	})
	// Restart uses the same durable database, without an in-process memory cache.
	restarted := New(s.Pool, s.Config, s.Version)
	for i := 0; i < 30; i++ {
		chatContextFixture(t, restarted, str(original, "session_id"), fmt.Sprintf("Нейтральная реплика %d о другой детали.", i), true)
	}
	current := chatContextFixture(t, restarted, str(original, "session_id"), "Как продолжить работу?", false)
	chatContextTestJob(t, restarted, func(q *request) {
		q.exec("INSERT INTO chat_session_compactions(session_id,cursor,source_digest,notes,model) VALUES($1,'{}','synthetic','[]','synthetic')", original["session_id"])
		memory := q.chatDecisionContext(current)
		if memory["id"] != saved["id"] {
			t.Fatal("Durable memory identity changed", memory)
		}
		entries := workflowRecords(memory["entries"])
		if len(entries) != 1 || workflowRecords(entries[0]["sources"])[0]["role"] != "user" || !strings.Contains(str(entries[0], "text"), "согласование") {
			t.Fatal("Decision lost or author changed", memory)
		}
	})
	changed := chatContextFixture(t, restarted, str(original, "session_id"), "Новое решение: отправить отчёт после завершения проверки.", true)
	chatContextTestJob(t, restarted, func(q *request) {
		q.chatRememberDecisions(changed, M{"revision": 1, "entries": []M{decisionEntry(changed, "Отправить после завершения проверки.")}})
	})
	chatContextTestJob(t, restarted, func(q *request) {
		memory := q.chatDecisionContext(changed)
		if len(workflowRecords(memory["entries"])) != 1 || strings.Contains(string(workflowJSON(memory)), "сначала согласовать") {
			t.Fatal("Old decision remained active", memory)
		}
	})
	other := chatContextFixture(t, restarted, "", "Независимый разговор", false)
	chatContextTestJob(t, restarted, func(q *request) {
		if len(q.chatDecisionContext(other)) != 0 {
			t.Fatal("Decision leaked between chats")
		}
	})
	for _, tc := range []struct {
		name  string
		entry M
	}{
		{"invented", decisionEntry(changed, "Invented")},
		{"other-chat", decisionEntry(other, "Wrong scope")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "invented" {
				refs := workflowRecords(tc.entry["sources"])
				refs[0]["quote"] = "Invented statement not in the source"
				tc.entry["sources"] = refs
			}
			_, err := restarted.job(t.Context(), func(q *request) bool {
				q.chatRememberDecisions(changed, M{"revision": 2, "entries": []M{tc.entry}})
				return true
			})
			if api, ok := err.(apiError); !ok || api.Status != 422 {
				t.Fatal("Ungrounded decision accepted", err)
			}
		})
	}
}

func TestLargeWorkingContextFiftyPagesAndPartialRead(t *testing.T) {
	s, _, _, turn := previewFixture(t)
	pages := []M{}
	for i := 1; i <= 50; i++ {
		pages = append(pages, M{"id": fmt.Sprintf("page-%d", i), "title": fmt.Sprintf("Нейтральная тема %d", i), "notes": strings.Repeat("Исходный подробный материал. ", 80) + fmt.Sprintf("Контрольный факт CODE-%d", i), "blocks": []M{}})
	}
	saved := contextSave(t, s, turn, M{"title": "Большой рабочий документ", "value": M{"slides": pages}})
	if len(workflowJSON(saved["value"])) <= 65536 {
		t.Fatal("Fixture does not exceed former quota")
	}
	chatContextTestJob(t, s, func(q *request) {
		env := M{"original": turn, "context": M{}}
		run := M{"object_type": "chat", "mode": "live"}
		q.workflowChatContextTool(workflowNode{Type: "core.chat_context.read", Parameters: M{"id": saved["id"], "page_offset": 40, "page_limit": 10}}, env, M{}, run)
		index := obj(obj(obj(env, "context"), "tool_result"), "overview")
		if len(workflowRecords(index["pages"])) != 10 || num(workflowRecords(index["pages"])[0], "page") != 41 {
			t.Fatal("Later pages inaccessible", index)
		}
		q.workflowChatContextTool(workflowNode{Type: "core.chat_context.read", Parameters: M{"id": saved["id"], "path": "/slides/49/notes", "offset": 0, "limit": 500}}, env, M{}, run)
		page := obj(obj(obj(env, "context"), "tool_result"), "page")
		if num(page, "next_offset") == 0 || len([]rune(str(page, "text"))) > 500 {
			t.Fatal("Long source was not paged", page)
		}
	})
	contextSave(t, s, turn, M{"id": saved["id"], "revision": 1, "path": "/slides/24", "value": M{"id": "page-25", "title": "Изменена только эта тема", "notes": "CODE-25", "blocks": []M{}}})
	chatContextTestJob(t, s, func(q *request) {
		row := q.chatContextRecord(str(saved, "id"), str(turn, "session_id"), false)
		actual := workflowRecords(obj(row, "value")["slides"])
		if len(actual) != 50 || hash(actual[23]) != hash(pages[23]) || hash(actual[25]) != hash(pages[25]) || actual[24]["notes"] != "CODE-25" {
			t.Fatal("Targeted change damaged neighbours")
		}
	})
}

func TestChatMemoryToolsSaveDecisionsAndClearOnlyCommonKnowledge(t *testing.T) {
	s := testServer(t)
	project := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Нейтральный проект"}, 201).(map[string]any))
	private := memoryFixture(t, s, "Правило проекта", "PRIVATE-KEEP-906", "ACTIVE", project["id"], nil)
	common := memoryFixture(t, s, "Общее правило", "COMMON-CLEAR-907", "ACTIVE", nil, nil)
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		obs := workflowRecords(input["observations"])
		if strings.Contains(str(input, "user_request"), "Очисти всю общую") {
			if len(obs) == 0 {
				return M{"action": "call", "tool_id": "core.memory.clear", "arguments": M{"scope": "common"}}
			}
			if num(obj(obs[len(obs)-1], "result"), "deleted_count") != 1 {
				t.Error("Wrong deletion result", obs)
			}
			return M{"action": "answer", "answer": "Общая память очищена. Память проекта сохранена."}
		}
		if len(obs) == 0 {
			ref := obj(input, "request_source")
			entry := M{"key": "send-mode", "kind": "constraint", "status": "confirmed", "text": "Сначала согласовать, затем отправлять.", "sources": []M{{"request_id": ref["request_id"], "field": "query", "quote": input["user_request"]}}}
			return M{"action": "call", "tool_id": "core.chat_context.remember", "arguments": M{"revision": 0, "entries": []M{entry}}}
		}
		return M{"action": "answer", "answer": "Условие сохранил в контексте этого чата."}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	first := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Сначала согласовать, затем отправлять. Сохрани это условие только в текущем чате."}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 30)
	second := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Очисти всю общую долговременную память. Память проекта не удаляй."}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 30)
	chatContextTestJob(t, s, func(q *request) {
		if q.get("chat_requests", first["id"])["status"] != "COMPLETED" || q.get("chat_requests", second["id"])["status"] != "COMPLETED" {
			t.Fatal("Memory workflow did not finish")
		}
		if len(q.rows("SELECT id FROM memory_entries WHERE id=$1", common["id"])) != 0 || len(q.rows("SELECT id FROM memory_entries WHERE id=$1", private["id"])) != 1 {
			t.Fatal("Clearing common memory crossed project scope")
		}
		if len(q.chatDecisionContext(second)) == 0 {
			t.Fatal("Clearing global memory destroyed private conversation decisions")
		}
		if num(q.one("SELECT count(*) n FROM chat_context_sources WHERE kind='query' AND origin_id=$1", first["id"]), "n") != 1 {
			t.Fatal("Clearing common knowledge removed the user's private source")
		}
		if num(q.one("SELECT count(*) n FROM rag_documents WHERE kind='memory' AND origin_id=$1", common["id"]), "n") != 0 {
			t.Fatal("Forgotten knowledge remained indexed")
		}
	})
}

func TestExplicitGlobalMemorySurvivesConversationDeletion(t *testing.T) {
	s := testServer(t)
	row := chatContextFixture(t, s, "", "Запомни в общей памяти правило GLOBAL-SURVIVE-908", false)
	var id string
	chatContextTestJob(t, s, func(q *request) {
		env := M{"original": row, "context": M{}}
		q.workflowMemoryTool(workflowNode{Type: "core.memory.save", Parameters: M{"title": "Независимое правило", "content": "GLOBAL-SURVIVE-908", "scope": "common"}}, env, M{"id": newID()}, M{})
		id = str(workflowRecords(obj(obj(env, "context"), "tool_result")["items"])[0], "id")
	})
	call(t, s, "DELETE", "/api/v1/chat/sessions/"+str(row, "session_id"), nil, 204)
	chatContextTestJob(t, s, func(q *request) {
		if len(q.rows("SELECT id FROM memory_entries WHERE id=$1", id)) != 1 {
			t.Fatal("Explicit global memory was tied to deleted chat")
		}
	})
}

func TestContextCosineDistanceMatchesPostgresFallback(t *testing.T) {
	s := testServer(t)
	v := make([]float32, 768)
	v[0] = 1
	chatContextTestJob(t, s, func(q *request) {
		for _, accelerated := range []bool{false, true} {
			if accelerated && !ragVectorAvailable(q) {
				continue
			}
			distance, encoded := cosineDistanceSQL("$1", v, accelerated)
			row := q.one("SELECT "+distance+" AS distance FROM (SELECT $2::real[] AS embedding) x", encoded, v)
			if num(row, "distance") != 0 {
				t.Fatal("Identical vectors differ", row, accelerated)
			}
		}
	})
}

func TestChatContextFileFragmentsFallbackAndRelease(t *testing.T) {
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	row := chatContextFixture(t, s, "", "Прочитай приложенный материал.", false)
	file := uploadChatFixture(t, s, str(row, "session_id"), "neutral.txt", strings.Repeat("Нейтральный исходный материал без ключа.\n", 180)+"\nFILE-CONTEXT-593")
	chatContextTestJob(t, s, func(q *request) {
		page := q.hostFileReadText(M{"file_id": file["id"], "offset": 0, "limit": 16000})
		q.chatIndexToolText(row, newID(), page)
		found := q.chatSearchContext(row, M{"query": "FILE-CONTEXT-593"})
		if found["mode"] != "lexical" || len(workflowRecords(found["items"])) == 0 || !strings.Contains(string(workflowJSON(found)), "FILE-CONTEXT-593") {
			t.Fatal("Unindexed file tail unavailable without encoder", found)
		}
		q.exec("DELETE FROM chat_session_files WHERE session_id=$1 AND file_id=$2", row["session_id"], file["id"])
		if len(workflowRecords(q.chatSearchContext(row, M{"query": "FILE-CONTEXT-593"})["items"])) != 0 {
			t.Fatal("Released file retained searchable private fragments")
		}
	})
}

func TestChatDecisionConstraintsOutrankLongApprovalLedger(t *testing.T) {
	s := testServer(t)
	text := "Не отправлять материалы без согласования.\n"
	for i := 1; i <= 50; i++ {
		text += fmt.Sprintf("Согласован пункт %d.\n", i)
	}
	row := chatContextFixture(t, s, "", text, true)
	chatContextTestJob(t, s, func(q *request) {
		updates := []M{{"key": "send-constraint", "kind": "constraint", "status": "confirmed", "text": "Не отправлять без согласования.", "sources": []M{{"request_id": row["id"], "field": "query", "quote": "Не отправлять материалы без согласования."}}}}
		for i := 1; i <= 50; i++ {
			updates = append(updates, M{"key": fmt.Sprintf("approval-%d", i), "kind": "agreement", "status": "confirmed", "text": fmt.Sprintf("Согласован пункт %d.", i), "sources": []M{{"request_id": row["id"], "field": "query", "quote": fmt.Sprintf("Согласован пункт %d.", i)}}})
		}
		q.chatRememberDecisions(row, M{"revision": 0, "entries": updates[:30]})
		q.chatRememberDecisions(row, M{"revision": 1, "entries": updates[30:]})
		memory := q.chatDecisionContext(row)
		if num(memory, "omitted_entries") == 0 || workflowRecords(memory["entries"])[0]["key"] != "send-constraint" {
			t.Fatal("Important old constraint displaced by recent approvals", memory)
		}
	})
}

func TestChatDecisionAssistantProposalCannotConfirmItself(t *testing.T) {
	s := testServer(t)
	row := chatContextFixture(t, s, "", "Обсудим варианты без исполнения.", true)
	chatContextTestJob(t, s, func(q *request) {
		q.exec("UPDATE chat_requests SET answer='Предлагаю отправить отчёт сейчас.' WHERE id=$1", row["id"])
	})
	entry := M{"key": "send", "kind": "agreement", "status": "confirmed", "text": "Пользователь согласовал отправку.", "sources": []M{{"request_id": row["id"], "field": "answer", "quote": "Предлагаю отправить отчёт сейчас."}}}
	_, err := s.job(t.Context(), func(q *request) bool {
		q.chatRememberDecisions(row, M{"revision": 0, "entries": []M{entry}})
		return true
	})
	if api, ok := err.(apiError); !ok || api.Status != 422 {
		t.Fatal("Assistant proposal became a confirmation", err)
	}
}

func TestChatContextDeletionWinsAgainstQueryVectorCache(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var block atomic.Bool
	encoder := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		if block.Load() {
			close(entered)
			<-release
		}
		rows := []M{}
		for i := range body["input"].([]any) {
			v := make([]float32, 768)
			v[0] = 1
			rows = append(rows, M{"index": i, "embedding": v})
		}
		writeJSON(w, 200, M{"data": rows})
	}))
	t.Cleanup(encoder.Close)
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	t.Setenv("RAG_EMBEDDING_URL", encoder.URL+"/v1/embeddings")
	s := testServer(t)
	source := chatContextFixture(t, s, "", "Смета QUERY-RACE-816 согласована.", true)
	current := chatContextFixture(t, s, str(source, "session_id"), "Найди смету.", false)
	drainChatContextIndex(t, s)
	block.Store(true)
	done := make(chan error, 1)
	go func() {
		_, err := s.job(t.Context(), func(q *request) bool {
			q.workflowRun = M{"id": newID(), "object_type": "chat", "mode": "live"}
			result := q.chatSearchContext(current, M{"query": "смета"})
			if len(workflowRecords(result["items"])) != 0 {
				t.Error("Deleted lexical snapshot escaped after encoder wait", result)
			}
			return true
		})
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("Query encoder did not start")
	}
	call(t, s, "DELETE", "/api/v1/chat/sessions/"+str(source, "session_id"), nil, 204)
	close(release)
	if err := <-done; err != nil {
		t.Fatal("Cancelled query cache was not handled", err)
	}
	chatContextTestJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) n FROM chat_context_query_vectors"), "n") != 0 {
			t.Fatal("Late query vector recreated deleted cache")
		}
	})
}

func TestChatDecisionSourceEditInvalidatesStoredSummaryAndSearch(t *testing.T) {
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	s := testServer(t)
	row := chatContextFixture(t, s, "", "Принят режим MODE-OLD-891.", true)
	chatContextTestJob(t, s, func(q *request) {
		q.chatRememberDecisions(row, M{"revision": 0, "entries": []M{decisionEntry(row, "Действует MODE-OLD-891.")}})
	})
	drainChatContextIndex(t, s)
	chatContextTestJob(t, s, func(q *request) {
		q.exec("UPDATE chat_requests SET query='Принят режим MODE-NEW-892.' WHERE id=$1", row["id"])
		if len(workflowRecords(q.chatDecisionContext(row)["entries"])) != 0 {
			t.Fatal("Edited source left a confirmed stale summary")
		}
		if len(workflowRecords(q.chatSearchContext(row, M{"query": "MODE-OLD-891"})["items"])) != 0 {
			t.Fatal("Invalidated decision remained in private search")
		}
	})
	call(t, s, "DELETE", "/api/v1/chat/sessions/"+str(row, "session_id"), nil, 204)
}

func TestChatContextRelevanceSelectionCachesAndRejectsForeignIDs(t *testing.T) {
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	s := testServer(t)
	var calls atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		calls.Add(1)
		if input["scope"] != "current_chat" {
			t.Error("Selector scope missing")
		}
		for _, candidate := range workflowRecords(input["candidates"]) {
			if strings.Contains(str(candidate, "body"), "FOREIGN-726") {
				t.Error("Foreign candidate reached the model")
			}
		}
		for _, candidate := range workflowRecords(input["candidates"]) {
			if strings.Contains(str(candidate, "body"), "TARGET-725") {
				return M{"reference_ids": []string{"UNKNOWN", str(candidate, "reference_id"), str(candidate, "reference_id")}, "search_queries": []string{}}
			}
		}
		return M{"reference_ids": []string{}, "search_queries": []string{}}
	})
	a := chatContextFixture(t, s, "", "Статус TARGET-725: согласование получено.", true)
	chatContextFixture(t, s, str(a, "session_id"), "Статус OTHER-724: ждём ответа.", true)
	chatContextFixture(t, s, "", "Статус FOREIGN-726 из другого чата.", true)
	current := chatContextFixture(t, s, str(a, "session_id"), "Проверь сведения.", false)
	lookup := func() {
		chatContextTestJob(t, s, func(q *request) {
			q.workflowRun = M{"id": newID(), "object_type": "chat", "mode": "live"}
			result := q.chatRankedContext(current, M{"query": "статус"})
			items := workflowRecords(result["items"])
			if result["relevance_selection"] != "ranked" || len(items) != 1 || !strings.Contains(str(items[0], "text"), "TARGET-725") {
				t.Fatal("Relevance selection did not filter candidates", result)
			}
		})
	}
	lookup()
	lookup()
	if calls.Load() != 1 {
		t.Fatal("Repeated selection was not cached", calls.Load())
	}
	chatContextTestJob(t, s, func(q *request) {
		q.exec("UPDATE chat_requests SET query='Статус TARGET-725: согласование изменено.' WHERE id=$1", a["id"])
	})
	lookup()
	if calls.Load() != 2 {
		t.Fatal("Changed source did not invalidate selection cache", calls.Load())
	}
	call(t, s, "DELETE", "/api/v1/chat/sessions/"+str(a, "session_id"), nil, 204)
	chatContextTestJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) n FROM chat_context_selections"), "n") != 0 {
			t.Fatal("Deleted chat kept its relevance cache")
		}
	})
}

func TestChatFreeTextClarificationRevisesGoalAndMemory(t *testing.T) {
	s := testServer(t)
	project := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Учебная область"}, 201).(map[string]any))
	memoryFixture(t, s, "Общее условие", "COMMON-905", "ACTIVE", nil, nil)
	kept := memoryFixture(t, s, "Условие проекта", "PROJECT-906", "ACTIVE", project["id"], nil)
	query := "Очисти всю общую память, сохранив знания проектов."
	revised := false
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "execution_control") {
			review := workflowRecords(input["reviews"])[0]
			return M{"action": "review", "review_id": review["id"], "revision": review["revision"], "status": "APPROVED", "text": query, "reply": "Уточнение получено."}
		}
		updates := workflowRecords(input["user_updates"])
		if len(updates) == 0 {
			return M{"action": "call", "tool_id": "core.review", "arguments": M{"title": "Что именно забыть?", "answer_mode": "text"}}
		}
		if updates[0]["text"] != query || obj(updates[0], "source")["field"] != "user_update" {
			t.Error("Clarification lost its source or exact content", updates)
		}
		if !revised {
			revised = true
			if input["phase"] != "revise" {
				t.Error("Clarification did not revise the old goal", input["phase"])
			}
			return M{"action": "call", "tool_id": "core.memory.clear", "arguments": M{"scope": "common"}}
		}
		return M{"action": "answer", "answer": "Общая память очищена. Память проекта сохранена."}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Забудь."}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 15)
	policyJob(t, s, func(q *request) { q.chatWaitingMessage(turn["id"]) })
	call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": query}, 202)
	s.processChatControls(t.Context())
	pumpToolWorkflow(t, s, 30)
	chatContextTestJob(t, s, func(q *request) {
		current := q.get("chat_requests", turn["id"])
		if current["status"] != "COMPLETED" || len(workflowRecords(current["user_updates"])) != 1 || !revised {
			t.Fatal("Clarified task did not complete exactly once", current["status"], current["user_updates"])
		}
		if num(q.one("SELECT count(*) n FROM memory_entries WHERE project_id IS NULL"), "n") != 0 || len(q.rows("SELECT id FROM memory_entries WHERE id=$1", kept["id"])) != 1 {
			t.Fatal("Clarified deletion crossed memory scope")
		}
		ref := M{"request_id": turn["id"], "field": "user_update", "update_index": 0, "quote": query}
		q.chatRememberDecisions(current, M{"revision": 0, "entries": []M{{"key": "clear-scope", "kind": "constraint", "status": "confirmed", "text": "Очищается общая память, знания проектов сохраняются.", "sources": []M{ref}}}})
		if len(workflowRecords(q.chatDecisionContext(current)["entries"])) != 1 || num(q.one("SELECT count(*) n FROM chat_context_sources WHERE kind='user_update' AND metadata->>'request_id'=$1", turn["id"]), "n") != 1 {
			t.Fatal("Clarification was lost from private context")
		}
		q.exec("UPDATE chat_requests SET user_updates='[]'::jsonb WHERE id=$1", turn["id"])
		if len(workflowRecords(q.chatDecisionContext(current)["entries"])) != 0 || num(q.one("SELECT count(*) n FROM chat_context_sources WHERE kind='user_update'"), "n") != 0 {
			t.Fatal("Removed clarification retained derived memory")
		}
	})
	call(t, s, "DELETE", "/api/v1/chat/sessions/"+str(session, "id"), nil, 204)
}
