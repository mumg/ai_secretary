package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLLMExplicitCorrectionBudgetReachesProvider(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			s := testServer(t)
			seen := false
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/show" {
					writeJSON(w, 200, M{})
					return
				}
				var payload M
				check(json.NewDecoder(r.Body).Decode(&payload))
				limit := num(payload, "max_completion_tokens")
				if provider == "ollama" {
					limit = num(obj(payload, "options"), "num_predict")
				}
				if limit != 4096 {
					t.Error("explicit correction cap absent or ignored", limit)
				}
				seen = true
				if provider == "openai" {
					writeJSON(w, 200, M{"choices": []M{{"finish_reason": "stop", "message": M{"content": "Synthetic correction completed"}}}})
				} else {
					writeJSON(w, 200, M{"message": M{"content": "Synthetic correction completed"}, "done": true})
				}
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": provider, "base_url": upstream.URL, "context_length": 16384}}}, 200)
			_, err := s.job(context.Background(), func(q *request) bool {
				must(q.analysisValue(AnalysisRequest{Purpose: "chat_program_correct", Prompt: "Repair synthetic program", Input: M{}, OutputTokens: 8192}))
				return true
			})
			if err != nil || !seen {
				t.Fatal("bounded correction failed", err)
			}
		})
	}
}
