package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRemoteLLMDoesNotCapAnswerOrRejectEstimatedContext(t *testing.T) {
	s := testServer(t)
	input := strings.Repeat("Синтетические данные для анализа. ", 2000)
	estimate, _ := llmInputEstimate([]M{{"role": "user", "content": input}}, nil)
	if estimate <= 16384 {
		t.Fatal("fixture must reproduce an overestimated context")
	}
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var payload M
		check(json.NewDecoder(r.Body).Decode(&payload))
		for _, key := range []string{"max_tokens", "max_completion_tokens", "max_output_tokens"} {
			if _, capped := payload[key]; capped {
				t.Error("application still imposes an answer limit", key)
			}
		}
		messages := workflowRecords(payload["messages"])
		if len(messages) == 0 || !strings.Contains(str(messages[len(messages)-1], "content"), input) {
			t.Error("input was truncated to fit an estimate")
		}
		writeJSON(w, 200, M{"choices": []M{{"finish_reason": "stop", "message": M{"content": "Completed synthetic analysis"}}}, "usage": M{"prompt_tokens": 5304, "completion_tokens": 1800}})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL, "context_length": 16384}}}, 200)
	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/message_analysis", M{"connection_id": "default", "settings": M{"max_output_tokens": 374}}, 200)
	_, err := s.job(context.Background(), func(q *request) bool {
		result := must(q.llm("Analyze synthetic content", M{"body": input}, "", nil, "message_analysis"))
		if result["answer"] != "Completed synthetic analysis" {
			t.Error("analysis did not finish")
		}
		return true
	})
	if err != nil || calls != 1 {
		t.Fatal("estimated overflow or a legacy limit caused extra requests", calls, err)
	}
}
