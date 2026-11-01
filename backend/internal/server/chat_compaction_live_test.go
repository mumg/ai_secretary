//go:build live_llm

package server

import (
	"context"
	"strings"
	"testing"
)

// Uses the installed app's selected model through the existing read-only live
// configuration loader. Every conversation, checkpoint and file is disposable.
func TestLiveChatCompactionRetainsFactsAndLaterCorrection(t *testing.T) {
	s := livePreviewServer(t)
	turn, rows := compactionConversation(t, s, 25)
	policySQL(t, s, "UPDATE chat_requests SET query=$2 WHERE id=$1", rows[4]["id"], "Уточнение: теперь 45 ячеек вместо 30. Ограничение отправки остаётся.")
	policySQL(t, s, "UPDATE chat_requests SET query=$2 WHERE id=$1", rows[len(rows)-2]["id"], "Нейтральная поздняя заметка без изменения условий.")
	policySQL(t, s, "UPDATE chat_requests SET query=$2 WHERE id=$1", turn["id"], "По нашему разговору назови код проекта, актуальное число ячеек, срок и ограничение отправки. Ответь только по разговору, ничего не создавай и не отправляй.")
	var answer string
	_, err := s.job(context.Background(), func(q *request) bool {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"], "mode": "live"}
		current := q.get("chat_requests", turn["id"])
		history := chatHistoryContext(q.chatSessionHistory(current))
		_, e := q.analysisValue(AnalysisRequest{Purpose: "chat_intent", Schema: "ChatIntent", Prompt: chatIntentPrompt, Input: M{"classification_only": true, "user_request": current["query"], "history": history}})
		if e != nil {
			t.Fatal(e)
		}
		checkpoint := q.rows("SELECT * FROM chat_session_compactions WHERE session_id=$1", current["session_id"])
		if len(checkpoint) != 1 {
			t.Fatal("connected model did not produce a valid automatic checkpoint")
		}
		if !strings.Contains(string(workflowJSON(checkpoint[0]["notes"])), "KITE-731") {
			t.Fatal("connected model dropped the old project identity")
		}
		result, e := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Prompt: "Ответь кратко на user_request по истории и conversation_checkpoint. Последнее уточнение пользователя имеет приоритет. Не используй архив и не выполняй действий.", Input: M{"user_request": current["query"], "history": history}})
		if e != nil {
			t.Fatal(e)
		}
		answer = str(result, "answer")
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, fact := range []string{"KITE-731", "45", "12"} {
		if !strings.Contains(answer, fact) {
			t.Errorf("connected model lost %q after compaction: %s", fact, answer)
		}
	}
	if !(strings.Contains(strings.ToLower(answer), "не отправ") || strings.Contains(strings.ToLower(answer), "запрет")) {
		t.Errorf("connected model lost the send restriction: %s", answer)
	}
	if strings.Contains(answer, "актуальное число: 30") {
		t.Error("stale value replaced the later correction")
	}
	// A process restart reuses the durable checkpoint, with no live app writes.
	restarted := New(s.Pool, s.Config, s.Version)
	policyJob(t, restarted, func(q *request) {
		state := q.one("SELECT * FROM chat_session_compactions WHERE session_id=$1", turn["session_id"])
		if len(workflowRecords(state["notes"])) == 0 {
			t.Fatal("checkpoint missing after restart")
		}
		if q.get("chat_requests", rows[0]["id"])["query"] != rows[0]["query"] {
			t.Fatal("original changed")
		}
	})
	t.Logf("Connected model recall passed: %s", answer)
	policySQL(t, s, "UPDATE chat_requests SET status='COMPLETED',context_valid=true,answer=$2 WHERE id=$1", turn["id"], answer)
	independent := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": turn["session_id"], "query": "Независимый вопрос: сколько будет 5 + 7? Ответь только числом."}, 202).(map[string]any))
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": independent["id"], "mode": "live"}
		result, e := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Prompt: "Ответь на текущий user_request. Условия прошлых самостоятельных задач не переноси в новый вопрос.", Input: M{"user_request": independent["query"], "history": chatHistoryContext(q.chatSessionHistory(q.get("chat_requests", independent["id"])))}})
		if e != nil {
			t.Fatal(e)
		}
		if strings.Trim(str(result, "answer"), "* .\n\r\t") != "12" {
			t.Fatalf("old task contaminated an independent question: %s", str(result, "answer"))
		}
	})
	foreign := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Какой код проекта я указал в этом разговоре? Если он не указан, скажи об этом. Ничего не придумывай."}, 202).(map[string]any))
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": foreign["id"], "mode": "live"}
		result, e := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Prompt: "Ответь по данным только текущего разговора.", Input: M{"user_request": foreign["query"], "history": chatHistoryContext(q.chatSessionHistory(q.get("chat_requests", foreign["id"])))}})
		if e != nil {
			t.Fatal(e)
		}
		if strings.Contains(str(result, "answer"), "KITE-731") {
			t.Fatal("connected model received another session's checkpoint")
		}
	})
}
