package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOllamaChatGrammarKeepsServerStringLimits(t *testing.T) {
	for _, oversized := range []bool{false, true} {
		t.Run(map[bool]string{false: "valid", true: "oversized"}[oversized], func(t *testing.T) {
			s := testServer(t)
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/show" {
					writeJSON(w, 200, M{"model_info": M{}})
					return
				}
				var payload M
				check(json.NewDecoder(r.Body).Decode(&payload))
				// Replay the actual model-server failure on the offending wire schema.
				var bounded func(any) bool
				bounded = func(value any) bool {
					switch v := value.(type) {
					case map[string]any:
						if num(M(v), "maxLength") >= 2000 {
							return true
						}
						for _, item := range v {
							if bounded(item) {
								return true
							}
						}
					case []any:
						for _, item := range v {
							if bounded(item) {
								return true
							}
						}
					}
					return false
				}
				if bounded(payload["format"]) {
					writeJSON(w, 200, M{"error": `{"error":{"code":400,"message":"Failed to initialize samplers: failed to parse grammar","type":"invalid_request_error"}}`})
					return
				}
				var format M
				check(json.Unmarshal(workflowJSON(payload["format"]), &format))
				if len(workflowRecords(format["anyOf"])) != 4 {
					t.Error("action union was removed from the wire")
				}
				goal := "Ответить учебным словом"
				if oversized {
					goal = strings.Repeat("я", 4001)
				}
				content := string(workflowJSON(M{"understanding": M{"goal": goal, "completion_criteria": []string{"Ответ подготовлен"}, "scope": []string{}}, "plan": []string{}, "current_step": "Отвечаю", "action": "answer", "answer": "Готово.", "completion": M{"status": "achieved", "basis": "Ответ подготовлен"}}))
				writeJSON(w, 200, M{"message": M{"content": content}, "done": true})
			}))
			t.Cleanup(model.Close)
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": model.URL, "model": "synthetic-grammar"}}}, 200)
			_, err := s.job(context.Background(), func(q *request) bool {
				result, e := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolStart", Prompt: "Ответь по схеме", Input: M{"user_request": "Ответь: Готово.", "tools": []M{{"id": "core.application.capabilities"}}}})
				if oversized {
					if e == nil || !strings.Contains(e.Error(), "не соответствует схеме") {
						t.Errorf("server accepted oversized model output or failed before validating it: %v", e)
					}
				} else if e != nil || result["answer"] != "Готово." {
					t.Errorf("chat planner grammar failed: %v", e)
				}
				return true
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestOllamaGrammarSchemaPreservesOrderAndOtherConstraints(t *testing.T) {
	source := json.RawMessage(`{"type":"object","properties":{"goal":{"type":"string","minLength":1,"maxLength":4000,"description":"literal maxLength:4000"},"short":{"type":"string","maxLength":1999},"items":{"type":"array","maxItems":8,"items":{"type":"string","maxLength":2000}}},"required":["goal"],"additionalProperties":false}`)
	actual := string(ollamaGrammarSchema(source))
	wanted := `{"type":"object","properties":{"goal":{"type":"string","minLength":1,"description":"literal maxLength:4000"},"short":{"type":"string","maxLength":1999},"items":{"type":"array","maxItems":8,"items":{"type":"string"}}},"required":["goal"],"additionalProperties":false}`
	if actual != wanted {
		t.Fatal("wire adaptation reordered fields or changed unrelated constraints", actual)
	}
	unchanged := json.RawMessage(`{ "type": "string", "maxLength": 1999 }`)
	if string(ollamaGrammarSchema(unchanged)) != string(unchanged) {
		t.Fatal("compatible schema was rewritten")
	}
}
