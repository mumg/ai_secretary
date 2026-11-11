package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStepRepetitionRecoversOnceWithoutExecutingActions(t *testing.T) {
	for _, scenario := range []string{"valid", "repeated", "unsupported_control"} {
		t.Run(scenario, func(t *testing.T) {
			s := testServer(t)
			calls := 0
			format, input := "", ""
			expected := M{"action": "batch", "execution_step_id": "unit", "calls": []M{{"tool_id": "core.files.list", "arguments": M{}}}, "finish": M{"action": "verify", "achievements": []string{"Учебный список файлов доступен"}}}
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload M
				check(json.NewDecoder(r.Body).Decode(&payload))
				calls++
				messages := workflowRecords(payload["messages"])
				current := str(messages[len(messages)-1], "content")
				if calls == 1 {
					format, input = hash(payload["response_format"]), current
					if payload["chat_template_kwargs"] != nil {
						t.Error("normal OpenAI request acquired custom controls")
					}
				} else {
					if format != hash(payload["response_format"]) || input != current {
						t.Error("recovery changed schema or evidence")
					}
					if calls == 2 && obj(payload, "chat_template_kwargs")["enable_thinking"] != false {
						t.Error("custom endpoint recovery did not disable default thinking")
					}
					if calls == 2 && payload["reasoning_effort"] != "none" {
						t.Error("custom protocol recovery omitted the effective reasoning control")
					}
				}
				if scenario == "unsupported_control" && calls == 2 {
					writeJSON(w, 400, M{"error": M{"message": "Unsupported parameter: chat_template_kwargs"}})
					return
				}
				if calls == 3 && payload["chat_template_kwargs"] != nil {
					t.Error("rejected custom field was resent")
				}
				w.Header().Set("Content-Type", "text/event-stream")
				send := func(delta M) {
					_, _ = w.Write(append(append([]byte("data: "), workflowJSON(M{"choices": []M{{"delta": delta}}})...), []byte("\n\n")...))
					w.(http.Flusher).Flush()
				}
				if calls == 1 || scenario == "repeated" {
					for i := 0; i < 12; i++ {
						send(M{"reasoning_content": strings.Repeat("Synthetic repeated planning paragraph. ", 24)})
					}
				} else {
					send(M{"content": string(workflowJSON(M{"response": expected}))})
				}
				_, _ = w.Write([]byte("data: [DONE]\n\n"))
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL, "model": "synthetic-template-model", "thinking": 1}}}, 200)
			policyJob(t, s, func(q *request) {
				before := len(q.wfRows(`SELECT id FROM wf_runs`))
				result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_program_step", Schema: "ChatStepPlan", Reasoning: true, Prompt: "Верни учебное решение", Input: M{"pipeline_phase": "execution", "execution_step": M{"id": "unit"}, "tools": []M{chatCatalogTool(q.toolCatalog(), "core.files.list")}}})
				if scenario == "repeated" {
					var failure *llmFailure
					if !errors.As(err, &failure) || !failure.terminal {
						t.Error("second repetition was accepted", err)
					}
				} else if err != nil || hash(result) != hash(expected) {
					t.Error("recovery did not preserve the validated decision", result, err)
				}
				if len(q.wfRows(`SELECT id FROM wf_runs`)) != before {
					t.Error("pure decision recovery executed an action")
				}
				cfg := q.llmRoute("chat_program_step")
				if num(cfg, "thinking") != 1 {
					t.Error("persistent model settings changed")
				}
				if _, cached := q.server.llmThinkingUnsupported.Load(llmBudgetKey(cfg)); cached {
					t.Error("temporary recovery changed the capability cache")
				}
			})
			want := 2
			if scenario == "unsupported_control" {
				want = 3
			}
			if calls != want {
				t.Errorf("got %d HTTP requests, want %d", calls, want)
			}
		})
	}
}

func TestRecoveryTemplateControlExcludesHostedOpenAI(t *testing.T) {
	for _, endpoint := range []string{"https://api.openai.com/v1", "https://example.openai.azure.com/openai", "https://example.cognitiveservices.azure.com", ""} {
		if llmRecoveryTemplateControl(M{"provider": "openai", "base_url": endpoint}) {
			t.Fatal("hosted API received a custom template switch", endpoint)
		}
	}
	if !llmRecoveryTemplateControl(M{"provider": "openai", "base_url": "http://127.0.0.1:9999/v1"}) {
		t.Fatal("custom OpenAI-protocol recovery cannot disable default thinking")
	}
}
