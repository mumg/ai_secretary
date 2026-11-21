package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A self-hosted OpenAI-compatible server may close a reasoning-only stream
// with finish_reason "stop" when its context fills up. The same schema is
// retried once without reasoning instead of failing the chat request.
func TestOpenAICompatibleReasoningOnlyStreamRetriesWithoutThinking(t *testing.T) {
	s := testServer(t)
	calls := 0
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			writeJSON(w, 404, M{"error": "not found"})
			return
		}
		var payload M
		check(json.NewDecoder(r.Body).Decode(&payload))
		calls++
		thinking := boolean(obj(payload, "chat_template_kwargs"), "enable_thinking")
		if thinking != (calls == 1) {
			t.Error("unexpected reasoning mode", calls, payload["chat_template_kwargs"])
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunk := func(delta M, finish any) {
			_, _ = w.Write([]byte("data: " + string(workflowJSON(M{"choices": []M{{"index": 0, "delta": delta, "finish_reason": finish}}})) + "\n\n"))
		}
		if calls == 1 {
			chunk(M{"content": "", "reasoning": "Synthetic unfinished reasoning"}, nil)
		} else {
			value := M{"understanding": M{"goal": "Ответить учебным словом", "completion_criteria": []string{"Ответ подготовлен"}, "scope": []string{}}, "plan": []string{}, "current_step": "Отвечаю", "action": "answer", "answer": "Готово.", "completion": M{"status": "achieved", "basis": "Учебный ответ подготовлен"}}
			chunk(M{"content": string(workflowJSON(value))}, nil)
		}
		chunk(M{}, "stop")
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	t.Cleanup(model.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL + "/v1", "model": "synthetic-reasoner", "thinking": 1}}}, 200)
	policyJob(t, s, func(q *request) {
		result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolStart", Reasoning: true, Prompt: "Ответь по полной схеме", Input: M{"user_request": "Ответь учебным словом"}})
		if err != nil || result["answer"] != "Готово." {
			t.Errorf("reasoning-only answer was not recovered: %v %v", result, err)
		}
	})
	if calls != 2 {
		t.Fatalf("calls=%d; want 2", calls)
	}
}
