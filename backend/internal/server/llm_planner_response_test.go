package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOllamaPlannerRecoversUnexpectedNativeCalls(t *testing.T) {
	for _, tc := range []struct {
		name, response, second, wantError string
		buffered, thinkingOff             bool
		wantCalls                         int
	}{
		{name: "streamed-call", wantCalls: 2},
		{name: "buffered-call", buffered: true, wantCalls: 2},
		{name: "stream-parser-error", response: "xml", wantCalls: 2},
		{name: "buffered-parser-error", response: "xml", buffered: true, wantCalls: 2},
		{name: "invalid-recovery", second: "invalid", wantError: "не соответствует схеме", wantCalls: 2},
		{name: "bounded-recovery", second: "native", wantError: "нативный вызов", wantCalls: 2},
		{name: "explicit-no-thinking", thinkingOff: true, wantError: "нативный вызов", wantCalls: 1},
		{name: "reasoning-only", response: "empty", wantCalls: 2},
		{name: "genuinely-empty", response: "empty", thinkingOff: true, wantError: "без текста ответа", wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t)
			calls := 0
			var firstFormat string
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/show" {
					writeJSON(w, 200, M{"model_info": M{}})
					return
				}
				var payload M
				check(json.NewDecoder(r.Body).Decode(&payload))
				calls++
				if calls > tc.wantCalls {
					t.Error("unbounded model retry")
				}
				if boolean(payload, "think") != (calls == 1 && !tc.thinkingOff) {
					t.Error("unexpected reasoning mode", calls)
				}
				format := hash(payload["format"])
				if calls == 1 {
					firstFormat = format
				} else if firstFormat != format {
					t.Error("recovery weakened the response schema")
				}
				message := M{"content": "", "thinking": "Private synthetic reasoning"}
				response := M{"message": message, "done": true, "done_reason": "stop"}
				if calls == 1 && tc.response == "xml" {
					response = M{"error": "XML syntax error on line 3: unexpected end element </function>; synthetic-private-value"}
				} else if calls == 1 && tc.response != "empty" || calls > 1 && tc.second == "native" {
					message["tool_calls"] = []M{{"function": M{"name": "call", "arguments": M{"tool_id": "core.create_task", "arguments": `{"title":"Unvalidated synthetic action"}`}}}}
				} else if calls > 1 {
					value := M{"understanding": M{"goal": "Ответить учебным словом", "completion_criteria": []string{"Ответ подготовлен"}, "scope": []string{}}, "plan": []string{}, "current_step": "Отвечаю", "action": "answer", "answer": "Готово.", "completion": M{"status": "achieved", "basis": "Учебный ответ подготовлен"}}
					if tc.second == "invalid" {
						delete(value, "understanding")
					}
					message["content"] = string(workflowJSON(value))
				}
				if tc.buffered {
					writeJSON(w, 200, response)
				} else {
					w.Header().Set("Content-Type", "application/x-ndjson")
					check(json.NewEncoder(w).Encode(response))
				}
			}))
			t.Cleanup(model.Close)
			thinking := 1
			if tc.thinkingOff {
				thinking = 0
			}
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": model.URL, "model": "synthetic-planner", "thinking": thinking}}}, 200)
			policyJob(t, s, func(q *request) {
				result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolStart", Reasoning: true, Prompt: "Ответь по полной схеме", Input: M{"user_request": "Ответь учебным словом"}})
				if tc.wantError == "" {
					if err != nil || result["answer"] != "Готово." || result["action"] != "answer" {
						t.Errorf("planner recovery did not produce a validated decision: %v %v", result, err)
					}
				} else if err == nil || !strings.Contains(err.Error(), tc.wantError) || strings.Contains(err.Error(), "synthetic-private-value") {
					t.Errorf("wrong recovery failure: %v", err)
				}
				if num(q.llmRoute("chat_tools"), "thinking") != float64(thinking) {
					t.Error("recovery changed saved reasoning settings")
				}
				if num(q.one(`SELECT count(*) AS n FROM tasks`), "n") != 0 {
					t.Error("native provider call was executed")
				}
			})
			if calls != tc.wantCalls {
				t.Fatalf("calls=%d; want %d", calls, tc.wantCalls)
			}
		})
	}
}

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
