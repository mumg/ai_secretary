package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLLMCorrectionsPreserveProviderOutputDefaults(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		for _, static := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/static=%t", provider, static), func(t *testing.T) {
				s := testServer(t)
				decision := syntheticChatProgram()
				decision["execution_plan"] = syntheticChatExecutionState()["steps"]
				decision["execution_step_id"] = "synthetic_batch"
				var source strings.Builder
				for i := 0; i < 1200; i++ {
					fmt.Fprintf(&source, "// Synthetic correction line %04d\n", i)
				}
				source.WriteString(str(decision, "program"))
				if genericTokenCount(source.String()) <= 8192 {
					t.Fatal("fixture must exceed the former correction cap")
				}
				decision["program"] = source.String()
				content := string(workflowJSON(decision))
				if provider == "openai" {
					content = string(workflowJSON(M{"response": decision}))
				}
				calls := 0
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/api/show" {
						writeJSON(w, 200, M{})
						return
					}
					var payload M
					check(json.NewDecoder(r.Body).Decode(&payload))
					for _, key := range []string{"max_tokens", "max_completion_tokens", "max_output_tokens"} {
						if _, exists := payload[key]; exists {
							t.Error("application caps correction output", key)
						}
					}
					if provider == "ollama" && num(obj(payload, "options"), "num_predict") != -1 {
						t.Error("Ollama correction has an output cap")
					}
					calls++
					if provider == "openai" {
						writeJSON(w, 200, M{"choices": []M{{"finish_reason": "stop", "message": M{"content": content}}}, "usage": M{"prompt_tokens": 3000, "completion_tokens": 9000}})
					} else {
						writeJSON(w, 200, M{"message": M{"content": content}, "done": true, "done_reason": "stop", "prompt_eval_count": 3000, "eval_count": 9000})
					}
				}))
				defer upstream.Close()
				call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": provider, "base_url": upstream.URL, "context_length": 16384}}}, 200)
				_, err := s.job(context.Background(), func(q *request) bool {
					purpose := AnalysisPurpose("chat_program_correct")
					input := M{"pipeline_phase": "correction", "program_error": M{"message": "Synthetic runtime error"}}
					if static {
						purpose = "chat_program_plan"
						input["decision_error"] = M{"message": "Synthetic static rejection", "previous_response": M{"program": "return missing;"}}
					}
					result := must(q.analysisValue(AnalysisRequest{Purpose: purpose, Schema: "ChatProgramPlan", Prompt: "Repair synthetic program", Input: input}))
					if str(result, "program") != source.String() {
						t.Error("large valid correction was truncated")
					}
					return true
				})
				if err != nil || calls != 1 {
					t.Fatal("uncapped correction failed or repeated", err, calls)
				}
			})
		}
	}
}
