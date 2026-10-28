package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProviderContextRefusalRecoversWholeDocument(t *testing.T) {
	cases := []struct {
		provider, name string
		errorBody      M
	}{
		{"ollama", "available-context", M{"error": "request (428070 tokens) exceeds the available context size (262144 tokens), try increasing it"}},
		{"ollama", "top-level-code", M{"error": "Synthetic localized refusal", "code": "context_length_exceeded"}},
		{"openai", "structured-code", M{"error": M{"message": "Synthetic localized refusal", "code": "context_length_exceeded"}}},
		{"lmstudio", "n-keep", M{"error": M{"message": "The number of tokens to keep from the initial prompt is greater than the context length."}}},
		{"llama_cpp", "structured-type", M{"error": M{"message": "Synthetic localized refusal", "type": "exceed_context_size_error"}}},
		{"openai_compatible", "vllm", M{"error": M{"type": "BadRequestError", "message": "The prompt exceeds the model's maximum context length."}}},
		{"openai_compatible", "sglang", M{"error": M{"message": "The input (9000 tokens) is longer than the model's context length (4096 tokens)."}}},
		{"openai_compatible", "tgi", M{"error": "`inputs` must have less than 4096 tokens. Given: 9000", "error_type": "validation"}},
	}
	for _, tc := range cases {
		for _, transport := range []string{"http400", "http413", "http422", "http500", "json200", "stream200"} {
			t.Run(tc.provider+"/"+tc.name+"/"+transport, func(t *testing.T) {
				s := testServer(t)
				original, facts, verified, final := 0, 0, 0, 0
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var payload M
					check(json.NewDecoder(r.Body).Decode(&payload))
					messages := workflowRecords(payload["messages"])
					prompt := str(messages[0], "content")
					var input M
					_ = json.Unmarshal([]byte(str(messages[len(messages)-1], "content")), &input)
					var value M
					switch {
					case strings.HasPrefix(prompt, documentFactsPrompt):
						facts++
						fragment := []rune(str(obj(input, "fragment"), "text"))
						quote := string(fragment[:min(64, len(fragment))])
						value = M{"facts": []M{{"text": "Вымышленный факт", "quotes": []string{quote}, "uncertain": true}}}
					case strings.HasPrefix(prompt, documentGroupsPrompt):
						value = documentTestGroup(t, input)
					case strings.HasPrefix(prompt, documentVerifyPrompt):
						verified++
						value = M{"supported": false, "text": "Подтверждённых решений нет."}
					case strings.HasPrefix(prompt, documentFinalPrompt):
						final++
						if !boolean(input, "complete_document_scanned") {
							t.Error("partial document reached final synthesis")
						}
					default:
						original++
						if transport == "stream200" {
							if tc.provider == "ollama" {
								w.Header().Set("Content-Type", "application/x-ndjson")
								fmt.Fprintln(w, string(workflowJSON(tc.errorBody)))
								return
							}
							w.Header().Set("Content-Type", "text/event-stream")
							fmt.Fprintf(w, "event: error\ndata: %s\n\n", workflowJSON(tc.errorBody))
							return
						}
						status := map[string]int{"http400": 400, "http413": 413, "http422": 422, "http500": 500, "json200": 200}[transport]
						writeJSON(w, status, tc.errorBody)
						return
					}
					content := string(workflowJSON(value))
					if strings.HasPrefix(prompt, documentFinalPrompt) {
						content = "Документ проверен целиком."
					}
					if tc.provider == "ollama" {
						writeJSON(w, 200, M{"message": M{"content": content}, "done": true})
					} else {
						writeJSON(w, 200, M{"choices": []M{{"message": M{"content": content}, "finish_reason": "stop"}}})
					}
				}))
				defer upstream.Close()
				if tc.provider == "llama_cpp" {
					key := filepath.Join(t.TempDir(), "synthetic-key")
					check(os.WriteFile(key, []byte("synthetic-provider-key"), 0o600))
					t.Setenv("LOCAL_LLM_URL", upstream.URL)
					t.Setenv("RAG_EMBEDDING_KEY_FILE", key)
				}
				model := "synthetic-context-model"
				if tc.provider == "llama_cpp" {
					model = "qwen3-4b-q4-k-m"
				}
				call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": tc.provider, "base_url": upstream.URL, "model": model}}}, 200)
				if tc.provider == "llama_cpp" {
					connection := routingConnection(t, s, "Synthetic built-in context test", tc.provider, upstream.URL, model, "", M{})
					call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(connection, "id")+"/default", M{}, 200)
				}
				_, err := s.job(context.Background(), func(q *request) bool {
					var body strings.Builder
					for i := 0; i < 350; i++ {
						fmt.Fprintf(&body, "Вымышленное нейтральное сообщение %04d.\n", i)
					}
					answer, e := q.configuredLLM(AnalysisRequest{Prompt: "Проверь полный документ", Input: M{"body": body.String()}}, q.llmConfig(), false)
					if e != nil || str(answer, "answer") != "Документ проверен целиком." {
						t.Error("document recovery failed", answer, e)
					}
					return true
				})
				if err != nil || original != 1 || facts < 2 || verified != 1 || final != 1 {
					t.Fatal("wrong recovery path", err, original, facts, verified, final)
				}
			})
		}
	}
}

func TestProviderNonContextRefusalsNeverSplit(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   M
	}{
		{"quota", 400, M{"error": M{"code": "insufficient_quota", "message": "Too many tokens; context length exceeded"}}},
		{"authentication-status", 401, M{"error": M{"code": "context_length_exceeded"}}},
		{"permission-status", 403, M{"error": "context length exceeded"}},
		{"rate-status", 429, M{"error": "context length exceeded"}},
		{"body-size", 413, M{"error": "Request body too large"}},
		{"memory", 400, M{"error": "CUDA out of memory while allocating context length 262144"}},
		{"truncated-output", 200, M{"choices": []M{{"message": M{"content": "Неполный ответ"}, "finish_reason": "length"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t)
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				writeJSON(w, tc.status, tc.body)
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": upstream.URL, "model": "synthetic-context-model"}}}, 200)
			_, err := s.job(context.Background(), func(q *request) bool {
				cfg := q.llmConfig()
				cfg["explicit_cascade"] = true
				_, failure := q.configuredLLM(AnalysisRequest{Prompt: "Проверь документ", Input: M{"body": "Вымышленные сведения."}}, cfg, false)
				if failure == nil || documentOverflowError(failure) {
					t.Error("unrelated refusal classified as document overflow", failure)
				}
				return true
			})
			if err != nil || calls != 1 {
				t.Fatal("unrelated refusal triggered splitting or retries", err, calls)
			}
		})
	}
}
