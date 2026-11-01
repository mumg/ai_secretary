package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestChatCompactionCancellationDoesNotWriteCheckpoint(t *testing.T) {
	s := testServer(t)
	turn, _ := compactionConversation(t, s, 14)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	chatWorkflowModel(t, s, func(input M) any { cancel(); return compactionSyntheticNotes(input) })
	_, _ = s.job(ctx, func(q *request) bool {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"], "mode": "live"}
		history := chatHistoryContext(q.chatSessionHistory(q.get("chat_requests", turn["id"])))
		q.chatPrepareCompaction(AnalysisRequest{Purpose: "chat_intent", Schema: "ChatIntent", Input: M{"user_request": turn["query"], "history": history}}, q.llmConfig())
		return true
	})
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("fixture did not cancel inference")
	}
	policyJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM chat_session_compactions"), "n") != 0 {
			t.Fatal("cancelled compaction wrote a checkpoint")
		}
	})
}

func compactionConversation(t *testing.T, s *Server, count int) (M, []M) {
	t.Helper()
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	rows := []M{}
	policyJob(t, s, func(q *request) {
		for i := 0; i < count; i++ {
			text := fmt.Sprintf("Нейтральная заметка %d: проверяем техническую документацию.", i)
			if i == 0 {
				text = "Проект KITE-731: пилот на 30 ячеек, срок 12 дней. Итоговый файл не отправляй."
			}
			if i == count-2 {
				text = "Уточнение: теперь 45 ячеек вместо 30. Ограничение отправки остаётся."
			}
			rows = append(rows, q.insert("chat_requests", M{"session_id": session["id"], "query": text, "answer": "Синтетическая заметка принята.", "status": "COMPLETED", "context_valid": true, "created_at": fmt.Sprintf("2025-01-01T00:%02d:00Z", i)}))
		}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Продолжи проект и учти последнее уточнение."}, 202).(map[string]any))
	return turn, rows
}

func compactionSyntheticNotes(input M) M {
	notes := []M{}
	sources := workflowRecords(input["sources"])
	for _, source := range sources {
		text := str(source, "text")
		if strings.Contains(text, "KITE-731") || strings.Contains(text, "OMEGA-942") {
			quote := text
			if at := strings.Index(text, "OMEGA-942"); at >= 0 {
				quote = "OMEGA-942"
			}
			notes = append(notes, M{"source_key": source["source_key"], "kind": "constraint", "quote": quote})
		}
	}
	if len(notes) == 0 && len(sources) > 0 {
		notes = append(notes, M{"source_key": sources[0]["source_key"], "kind": "fact", "quote": string([]rune(str(sources[0], "text"))[:min(25, len([]rune(str(sources[0], "text"))))])})
	}
	return M{"notes": notes}
}

func TestChatAutoCompactionRetainsOldFactsRecentCorrectionsAndRestart(t *testing.T) {
	s := testServer(t)
	turn, rows := compactionConversation(t, s, 18)
	compactions := 0
	seen := M{}
	chatWorkflowModel(t, s, func(input M) any {
		if input["notes_token_budget"] != nil {
			compactions++
			return compactionSyntheticNotes(input)
		}
		seen = workflowClone(input)
		return M{"category": "tools", "continuation_request_id": nil}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 15*1e9)
	defer cancel()
	_, err := s.job(ctx, func(q *request) bool {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"], "mode": "live"}
		history := chatHistoryContext(q.chatSessionHistory(q.get("chat_requests", turn["id"])))
		if len(history) != 20 || str(history[0], "request_id") == rows[0]["id"] {
			t.Fatal("fixture does not exceed recent history")
		}
		_, e := q.analysisValue(AnalysisRequest{Purpose: "chat_intent", Schema: "ChatIntent", Prompt: chatIntentPrompt, Input: M{"classification_only": true, "user_request": turn["query"], "history": history}})
		if e != nil {
			t.Fatal(e)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if compactions != 1 || len(workflowRecords(obj(seen, "conversation_checkpoint")["notes"])) == 0 {
		t.Fatal("automatic compaction did not execute before main inference", compactions)
	}
	serialized := string(workflowJSON(seen))
	for _, fact := range []string{"KITE-731", "12 дней", "45 ячеек", "не отправляй"} {
		if !strings.Contains(serialized, fact) {
			t.Errorf("context lost %q", fact)
		}
	}
	if seen["user_request"] != turn["query"] {
		t.Fatal("current request changed")
	}
	restarted := New(s.Pool, s.Config, s.Version)
	policyJob(t, restarted, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"], "mode": "live"}
		history := chatHistoryContext(q.chatSessionHistory(q.get("chat_requests", turn["id"])))
		prepared := q.chatPrepareCompaction(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolDecision", Input: M{"history": history, "user_request": turn["query"]}}, q.llmConfig())
		if strings.Count(q.chatPrepareCompaction(prepared, q.llmConfig()).Prompt, chatCheckpointInstruction) != 1 {
			t.Fatal("checkpoint instruction was duplicated across preparation and queueing")
		}
		if len(obj(obj(M{"input": prepared.Input}, "input"), "conversation_checkpoint")) == 0 || compactions != 1 {
			t.Fatal("checkpoint did not survive restart or was regenerated without new sources")
		}
		q.workflowRun["object_id"] = rows[3]["id"]
		older := q.chatPrepareCompaction(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolDecision", Input: M{"history": history, "padding": strings.Repeat("earlier ", 4000)}}, q.llmConfig())
		if len(obj(obj(M{"input": older.Input}, "input"), "conversation_checkpoint")) > 0 || compactions != 1 {
			t.Fatal("older turn saw future state or rolled the session checkpoint back")
		}
		q.workflowRun["object_id"] = turn["id"]
		if q.get("chat_requests", rows[0]["id"])["query"] != rows[0]["query"] {
			t.Fatal("compaction changed original")
		}
		if len(q.chatMissingSources(M{"id": turn["id"]}, M{})) == 0 {
			t.Fatal("checkpoint generation falsely counted as source consumption")
		}
	})
}

func TestChatAutoCompactionReadsLongSourceSequentially(t *testing.T) {
	s := testServer(t)
	turn, rows := compactionConversation(t, s, 3)
	text := strings.Repeat("Нейтральные технические детали.\n", 650) + "\nКод в середине: OMEGA-942\n" + strings.Repeat("Продолжение исходного материала.\n", 650)
	policySQL(t, s, "UPDATE chat_requests SET query=$2 WHERE id=$1", rows[0]["id"], text)
	chatWorkflowModel(t, s, func(input M) any { return compactionSyntheticNotes(input) })
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"], "mode": "live"}
		cfg := q.llmConfig()
		q.server.llmChatBudgets.Store(llmBudgetKey(cfg), M{"budget": 8192})
		completed := false
		last := 0
		for i := 0; i < 60; i++ {
			input := M{"user_request": turn["query"], "history": chatHistoryContext(q.chatSessionHistory(q.get("chat_requests", turn["id"]))), "padding": strings.Repeat("source ", 4000)}
			prepared := q.chatPrepareCompaction(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolDecision", Input: input}, cfg)
			checkpoint := obj(obj(M{"input": prepared.Input}, "input"), "conversation_checkpoint")
			if len(checkpoint) == 0 {
				t.Fatal("long source was discarded instead of paged")
			}
			revision := int(num(checkpoint, "revision"))
			if revision <= last {
				t.Fatal("compaction cursor did not advance", revision, last)
			}
			last = revision
			if !boolean(checkpoint, "has_more") {
				if !strings.Contains(string(workflowJSON(checkpoint)), "OMEGA-942") {
					t.Fatal("compaction lost a fact in the source middle")
				}
				completed = true
				break
			}
		}
		if !completed || last < 2 {
			t.Fatal("source did not finish across bounded automatic compactions")
		}
		if q.get("chat_requests", rows[0]["id"])["query"] != text {
			t.Fatal("original long source changed")
		}
	})
}

func TestChatAutoCompactionStartsBeforeHistoryIndexDropsDetails(t *testing.T) {
	s := testServer(t)
	turn, rows := compactionConversation(t, s, 3)
	text := "Цель — проверить контекст.\n" + strings.Repeat("Нейтральный текст.\n", 90) + "KITE-731: срок 12 дней, файл не отправляй.\n" + strings.Repeat("Нейтральное продолжение.\n", 90)
	policySQL(t, s, "UPDATE chat_requests SET query=$2 WHERE id=$1", rows[0]["id"], text)
	calls := 0
	chatWorkflowModel(t, s, func(input M) any {
		calls++
		for _, source := range workflowRecords(input["sources"]) {
			if strings.Contains(str(source, "text"), "KITE-731") {
				return M{"notes": []M{{"source_key": source["source_key"], "kind": "constraint", "quote": "KITE-731: срок 12 дней, файл не отправляй."}}}
			}
		}
		return compactionSyntheticNotes(input)
	})
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"], "mode": "live"}
		cfg := q.llmConfig()
		q.server.llmChatBudgets.Store(llmBudgetKey(cfg), M{"budget": 32768})
		history := chatHistoryContext(q.chatSessionHistory(q.get("chat_requests", turn["id"])))
		if llmTokenSize(history) <= 32768/16 || llmTokenSize(history) >= 32768/4 {
			t.Fatal("fixture must fall between history-index and previous compaction thresholds")
		}
		prepared := q.chatPrepareCompaction(AnalysisRequest{Purpose: "chat_intent", Schema: "ChatIntent", Prompt: "Короткая инструкция", Input: M{"user_request": turn["query"], "history": history}}, cfg)
		view := obj(obj(M{"input": prepared.Input}, "input"), "conversation_checkpoint")
		if calls != 1 || !strings.Contains(string(workflowJSON(view)), "KITE-731") {
			t.Fatal("history details were excerpted before automatic compaction")
		}
	})
}

func TestChatCompactionRejectsInventedQuotesAndPreservesAuthorship(t *testing.T) {
	source := chatCompactionSource(M{"request_id": newID(), "field": "answer", "role": "assistant", "order": 1}, "Я предположил, что отправка разрешена.", 0)
	notes, err := chatCompactionNotes(M{"notes": []M{{"source_key": source["source_key"], "kind": "decision", "quote": "отправка разрешена"}}}, []M{source}, 2048)
	if err != nil || obj(notes[0], "source")["role"] != "assistant" {
		t.Fatal("assistant statement changed author", err)
	}
	_, err = chatCompactionNotes(M{"notes": []M{{"source_key": source["source_key"], "kind": "decision", "quote": "Пользователь разрешил отправку"}}}, []M{source}, 2048)
	if err == nil {
		t.Fatal("invented quote accepted")
	}
}

func TestChatCompactionFailureKeepsHistoryAndResetInvalidatesCheckpoint(t *testing.T) {
	s := testServer(t)
	turn, _ := compactionConversation(t, s, 14)
	fail := true
	chatWorkflowModel(t, s, func(input M) any {
		if fail {
			return M{"notes": []M{{"source_key": "invented", "kind": "fact", "quote": "invented"}}}
		}
		return compactionSyntheticNotes(input)
	})
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"], "mode": "live"}
		current := q.get("chat_requests", turn["id"])
		history := chatHistoryContext(q.chatSessionHistory(current))
		call := AnalysisRequest{Purpose: "chat_intent", Schema: "ChatIntent", Input: M{"user_request": turn["query"], "history": history}}
		prepared := obj(M{"input": q.chatPrepareCompaction(call, q.llmConfig()).Input}, "input")
		if len(obj(prepared, "conversation_checkpoint")) > 0 || len(workflowRecords(prepared["history"])) != len(history) {
			t.Fatal("failed compaction silently dropped history")
		}
		if obj(prepared, "conversation_history")["reader"] != "core.chat_context.list_messages" {
			t.Fatal("old sources became inaccessible on failure")
		}
		fail = false
		prepared = obj(M{"input": q.chatPrepareCompaction(call, q.llmConfig()).Input}, "input")
		if len(obj(prepared, "conversation_checkpoint")) == 0 {
			t.Fatal("valid checkpoint not created")
		}
		q.exec("UPDATE chat_requests SET context_valid=false WHERE session_id=$1 AND id<>$2", current["session_id"], current["id"])
		prepared = obj(M{"input": q.chatPrepareCompaction(call, q.llmConfig()).Input}, "input")
		if len(obj(prepared, "conversation_checkpoint")) > 0 {
			t.Fatal("reset resurrected discarded context")
		}
	})
}

func TestChatCompactedHistoryReaderIsPaginatedAndSessionScoped(t *testing.T) {
	s := testServer(t)
	turn, rows := compactionConversation(t, s, 25)
	other, foreign := compactionConversation(t, s, 2)
	policySQL(t, s, "UPDATE chat_requests SET created_at=now()+interval '1 day' WHERE id=$1", rows[len(rows)-1]["id"])
	policyJob(t, s, func(q *request) {
		page := q.chatListMessages(turn, M{})
		if len(workflowRecords(page["items"])) != 20 || num(page, "next_offset") != 20 {
			t.Fatal("history not paginated")
		}
		tail := q.chatListMessages(turn, M{"offset": page["next_offset"]})
		if len(workflowRecords(tail["items"])) != 4 || tail["next_offset"] != nil {
			t.Fatal("future source leaked or history incomplete")
		}
		for _, item := range append(workflowRecords(page["items"]), workflowRecords(tail["items"])...) {
			for _, f := range foreign {
				if item["request_id"] == f["id"] || item["request_id"] == other["id"] {
					t.Fatal("foreign conversation leaked")
				}
			}
		}
	})
}
