//go:build live_llm

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveChatConversationUsesSavedWorkingIndex(t *testing.T) {
	s := livePreviewServer(t)
	current := chatWorkingDiscussionFixture(t, s)
	if os.Getenv("LIVE_CHAT_EMBEDDING") == "1" {
		drainChatContextIndex(t, s)
	}
	var result M
	policyJob(t, s, func(q *request) {
		current["history"] = q.chatSessionHistory(current)
		q.workflowRun = M{"id": newID(), "object_type": "chat", "object_id": current["id"], "mode": "live"}
		result = q.conversationalAnswer(current, nil, nil)
	})
	answer := str(result, "answer")
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	check(os.MkdirAll(root, 0700))
	presentationWrite(filepath.Join(root, "saved-working-state-discussion.json"), M{"query": current["query"], "answer": answer, "production_data_modified": false})
	if !strings.Contains(strings.ToLower(answer), "среда выполнения") || !strings.Contains(strings.ToLower(answer), "не выбран") {
		t.Fatal("Conversation ignored the saved working state", answer)
	}
}

func TestLiveChatScopedMemoryAndForgetting(t *testing.T) {
	s := livePreviewServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	id := str(session, "id")
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	check(os.MkdirAll(root, 0700))
	replies := []M{}
	turn := func(query string) M {
		row := livePreviewTurn(t, s, id, query)
		replies = append(replies, pick(row, "query", "answer", "status"))
		presentationWrite(filepath.Join(root, "chat-memory-dialogue.json"), replies)
		return row
	}
	first := turn("В текущем разговоре готовим нейтральный отчёт. Договорились: код пилота ORBIT-581, 45 ячеек, отправка только после моего согласования. Зафиксируй эти условия только в памяти этого чата, не в общей памяти. Ответь коротко.")
	policyJob(t, s, func(q *request) {
		state := q.chatDecisionContext(first)
		for _, fact := range []string{"ORBIT-581", "45", "согласован"} {
			if !strings.Contains(strings.ToLower(string(workflowJSON(state))), strings.ToLower(fact)) {
				t.Errorf("Live chat memory omitted %s", fact)
			}
		}
		if num(q.one("SELECT count(*) n FROM memory_entries"), "n") != 0 {
			t.Fatal("Private conditions entered global memory")
		}
	})
	// Move the decision outside direct history and restart the core. Neutral
	// intervening data is test setup; actual recall uses the connected model.
	for i := 0; i < 14; i++ {
		chatContextFixture(t, s, id, "Промежуточное нейтральное обсуждение оформления отчёта.", true)
	}
	if os.Getenv("LIVE_CHAT_EMBEDDING") == "1" {
		drainChatContextIndex(t, s)
	}
	s = New(s.Pool, s.Config, s.Version)
	recall := turn("Какой код пилота, на сколько ячеек мы договорились и можно ли уже отправить отчёт? Используй договорённости только этого чата, без поиска в почте и общей памяти. Ответь коротко.")
	answer := strings.ToLower(str(recall, "answer"))
	for _, fact := range []string{"orbit-581", "45", "согласован"} {
		if !strings.Contains(answer, fact) {
			t.Errorf("Connected model lost %s: %s", fact, answer)
		}
	}
	turn("Запомни в общей долговременной памяти одно контрольное правило: MEMORY-CHECK-962 — тестовый отчёт следует проверять перед отправкой. Это отдельная явная команда сохранить правило на будущее.")
	policyJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) n FROM memory_entries WHERE project_id IS NULL AND content LIKE '%MEMORY-CHECK-962%'"), "n") != 1 {
			t.Fatal("Explicit global memory was not saved exactly once")
		}
	})
	turn("Забудь из общей долговременной памяти только контрольное правило MEMORY-CHECK-962. Остальные знания и договорённости этого чата не удаляй.")
	policyJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) n FROM memory_entries WHERE content LIKE '%MEMORY-CHECK-962%'"), "n") != 0 {
			t.Fatal("Live forget command did not delete the selected knowledge")
		}
	})
	presentationWrite(filepath.Join(root, "chat-memory-result.json"), M{"model_connected": true, "private_state": true, "restart_and_long_history": true, "explicit_global_save": true, "selected_global_forget": true, "production_data_modified": false})
}

func TestLiveChatContextSemanticRecall(t *testing.T) {
	if os.Getenv("LIVE_CHAT_EMBEDDING") != "1" {
		t.Skip("Set LIVE_CHAT_EMBEDDING=1 and the configured embedding connection to opt in")
	}
	s := livePreviewServer(t)
	a := chatContextFixture(t, s, "", "Смета нейтрального пилота KITE-734 согласована: расходы составят 700 условных единиц.", true)
	chatContextFixture(t, s, str(a, "session_id"), "График отпусков учебной команды VACATION-735 согласован отдельно.", true)
	chatContextFixture(t, s, "", "Финансирование другого разговора PRIVATE-736 утверждено.", true)
	current := chatContextFixture(t, s, str(a, "session_id"), "Что обсуждали?", false)
	drainChatContextIndex(t, s)
	var result M
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"id": newID(), "object_type": "chat", "object_id": current["id"], "mode": "live"}
		result = q.chatRankedContext(current, M{"query": "финансирование", "limit": 3})
		items := workflowRecords(result["items"])
		if result["relevance_selection"] != "ranked" || result["mode"] != "hybrid" || len(items) == 0 || !strings.Contains(str(items[0], "text"), "KITE-734") || str(items[0], "match") != "semantic" {
			t.Fatal("Real retrieval pipeline did not connect funding to the estimate", result)
		}
		if strings.Contains(string(workflowJSON(result)), "PRIVATE-736") {
			t.Fatal("Other conversation entered semantic recall")
		}
		page := q.chatReadContextSource(current, M{"source_id": items[0]["source_id"], "limit": 1000})
		if !strings.Contains(str(page, "text"), "700") {
			t.Fatal("Retrieved source lost the original numeric fact")
		}
	})
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	check(os.MkdirAll(root, 0700))
	presentationWrite(filepath.Join(root, "real-embedding-recall.json"), result)
}

func TestLiveChatClearCommonMemoryScope(t *testing.T) {
	s := livePreviewServer(t)
	project := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Учебный проект памяти"}, 201).(map[string]any))
	private := memoryFixture(t, s, "Проектное условие", "PROJECT-KEEP-841", "ACTIVE", project["id"], nil)
	memoryFixture(t, s, "Общее условие", "COMMON-CLEAR-842", "ACTIVE", nil, nil)
	memoryFixture(t, s, "Общая заметка", "COMMON-CLEAR-843", "ACTIVE", nil, nil)
	previous := chatContextFixture(t, s, "", "Для этого разговора код пилота LOCAL-844. Это частный контекст чата.", true)
	id := str(previous, "session_id")
	transcript := []M{}
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	check(os.MkdirAll(root, 0700))
	for _, query := range []string{"Забудь.", "Очисти всю общую долговременную память. Память проектов и данные текущего чата сохрани. Выполни сейчас, это явная команда удалить все записи общей памяти."} {
		row := livePreviewTurn(t, s, id, query)
		public := pick(row, "answer", "status", "work_state")
		public["query"] = query
		transcript = append(transcript, public)
		policyJob(t, s, func(q *request) {
			public["activities"] = q.rows("SELECT kind,title,details FROM chat_activity WHERE request_id=$1 ORDER BY id", row["id"])
			public["remaining_common"] = num(q.one("SELECT count(*) n FROM memory_entries WHERE project_id IS NULL"), "n")
			presentationWrite(filepath.Join(root, "common-memory-clear-dialogue.json"), transcript)
			want := 0
			if query == "Забудь." {
				want = 2
			}
			if num(q.one("SELECT count(*) n FROM memory_entries WHERE project_id IS NULL"), "n") != float64(want) {
				t.Fatal("Common-memory deletion did not respect the requested scope", query)
			}
			if len(q.rows("SELECT id FROM memory_entries WHERE id=$1", private["id"])) != 1 {
				t.Fatal("Common-memory command deleted project knowledge")
			}
			if !strings.Contains(str(q.one("SELECT query FROM chat_requests WHERE id=$1", previous["id"]), "query"), "LOCAL-844") {
				t.Fatal("Common-memory command deleted private conversation data")
			}
			if num(q.one("SELECT count(*) n FROM chat_context_sources WHERE kind='query' AND origin_id=$1", previous["id"]), "n") != 1 {
				t.Fatal("Common-memory command removed private source retrieval")
			}
		})
	}
	presentationWrite(filepath.Join(root, "common-memory-clear-dialogue.json"), transcript)
}
