package server

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func syntheticLLMDecisionCycle(size int) string {
	prefix := `{"action":"batch","execution_step_id":"preview","calls":[{"tool_id":"synthetic.preview","arguments":{"file_id":"synthetic-file","note":"Учебная диаграмма: `
	suffix := `"}}]}` + "\n" + `{"checks":[{"status":"met","evidence":"Вымышленное подтверждение инструмента"}],"verified":true}` + "\n" + `{"answer":"Учебная диаграмма готова","completion":{"status":"achieved"}}` + "\nУчебная диаграмма готова.\n[Учебный файл](https\n"
	var body strings.Builder
	for i := 0; body.Len() < size; i++ {
		fmt.Fprintf(&body, "%x", sha256.Sum256([]byte(fmt.Sprint(i))))
	}
	return prefix + body.String()[:size-len(prefix)-len(suffix)] + suffix
}

func TestLLMLongSingleResponseCycle(t *testing.T) {
	for _, size := range []int{6571, 32771} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			cycle := syntheticLLMDecisionCycle(size)
			response := "Префикс рассуждений.\n" + strings.Repeat(cycle, 9)
			if !repeatingLLMOutput(response[:len(response)-139]) {
				t.Fatal("long repeated cycle inside one response was not detected", len(cycle))
			}
			if repeatingLLMOutput(cycle) {
				t.Fatal("one long legitimate block was treated as a loop")
			}
		})
	}
}

func TestLLMVerificationDisablesThinking(t *testing.T) {
	q := &request{server: &Server{}}
	for _, schema := range []string{"ChatGoalReview", "ChatBatchAchievementReview", "ChatCompletionReview", "ChatStepFinal"} {
		t.Run(schema, func(t *testing.T) {
			original := M{"thinking": 1, "provider": "openai_compatible", "model": "synthetic-model"}
			effective := q.llmThinkingConfig(AnalysisRequest{Schema: schema, Reasoning: true}, original)
			if boolean(effective, "thinking_effective") {
				t.Fatal("verification still requests reasoning")
			}
			if num(original, "thinking") != 1 {
				t.Fatal("verification changed persistent connection configuration")
			}
		})
	}
	effective := q.llmThinkingConfig(AnalysisRequest{Schema: "ChatStepPlan", Reasoning: true}, M{"thinking": 1})
	if !boolean(effective, "thinking_effective") {
		t.Fatal("planning lost its configured reasoning mode")
	}
}

func TestLLMSingleDecisionStreamRejectsSimulatedConversation(t *testing.T) {
	for _, scenario := range []string{"extra_object", "extra_prose", "repeated_invalid"} {
		t.Run(scenario, func(t *testing.T) {
			s := testServer(t)
			expected := M{"action": "batch", "execution_step_id": "unit", "calls": []M{{"tool_id": "core.files.list", "arguments": M{}}}, "finish": M{"action": "verify", "achievements": []string{"Учебный список доступен"}}}
			var calls atomic.Int32
			var notCancelled atomic.Bool
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload M
				check(json.NewDecoder(r.Body).Decode(&payload))
				n := calls.Add(1)
				if n > 1 && (payload["reasoning_effort"] != "none" || obj(payload, "chat_template_kwargs")["enable_thinking"] != false) {
					t.Error("format recovery did not disable reasoning")
				}
				w.Header().Set("Content-Type", "text/event-stream")
				send := func(content string) {
					fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": content}}}}))
					w.(http.Flusher).Flush()
				}
				send(string(workflowJSON(expected)))
				if n == 1 || scenario == "repeated_invalid" {
					suffix := "\n" + `{"verified":true}`
					if scenario == "extra_prose" {
						suffix = "\nУчебный файл уже создан и показан."
					}
					// Split the first illegal token away from the completed decision.
					send(suffix[:1])
					send(suffix[1:])
					select {
					case <-r.Context().Done():
						return
					case <-time.After(300 * time.Millisecond):
						notCancelled.Store(true)
					}
				}
				fmt.Fprint(w, "data: [DONE]\n\n")
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": upstream.URL, "model": "synthetic-stream", "thinking": 1}}}, 200)
			policyJob(t, s, func(q *request) {
				before := len(q.wfRows(`SELECT id FROM wf_runs`))
				result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_program_step", Schema: "ChatStepPlan", Reasoning: true, Prompt: "Верни одно учебное решение", Input: M{"pipeline_phase": "execution", "execution_step": M{"id": "unit"}, "tools": []M{chatCatalogTool(q.toolCatalog(), "core.files.list")}}})
				if scenario == "repeated_invalid" {
					var failure *llmFailure
					if !errors.As(err, &failure) || !failure.terminal {
						t.Error("second malformed stream was accepted", result, err)
					}
				} else if err != nil || hash(result) != hash(expected) {
					t.Error("one bounded retry did not return the validated decision", result, err)
				}
				if len(q.wfRows(`SELECT id FROM wf_runs`)) != before {
					t.Error("a partial decision executed a tool")
				}
				if num(q.llmRoute("chat_program_step"), "thinking") != 1 {
					t.Error("temporary recovery changed persistent reasoning settings")
				}
			})
			if calls.Load() != 2 || notCancelled.Load() {
				t.Error("invalid stream was not cancelled early and retried exactly once", calls.Load(), notCancelled.Load())
			}
		})
	}
}

func TestLLMJSONStreamPreservesNestedStringsAndWhitespace(t *testing.T) {
	raw := string(workflowJSON(M{"text": "Учебная строка: { } [ ] \\\" ", "items": []M{{"value": "скобки } внутри строки"}}}))
	var stream llmJSONStream
	for i := 0; i < len(raw); i++ {
		if !stream.feed(raw[i : i+1]) {
			t.Fatal("valid JSON rejected at byte", i)
		}
		if stream.complete && i < len(raw)-1 {
			t.Fatal("quoted delimiter ended JSON early", i)
		}
	}
	if !stream.complete || !stream.feed("\n\t ") {
		t.Fatal("one complete JSON with whitespace rejected")
	}
	if stream.feed(`{"invented_result":true}`) {
		t.Fatal("a second root was accepted")
	}
	var incomplete llmJSONStream
	if !incomplete.feed(`{"answer":"not finished`) || incomplete.complete {
		t.Fatal("partial JSON was considered a completed decision")
	}
}

func TestLLMRepetitionPreservesLargeDistinctRows(t *testing.T) {
	var table strings.Builder
	for i := 0; table.Len() < 2<<20; i++ {
		fmt.Fprintf(&table, "{\"id\":%d,\"columns\":[\"Учебная общая колонка\",\"Значение %d\"]}\n", i, i)
	}
	if repeatingLLMOutput(table.String()) {
		t.Fatal("large table with distinct rows was treated as a repeated generation")
	}
	cycle := syntheticLLMDecisionCycle(6571)
	if !repeatingLLMOutput(table.String() + strings.Repeat(cycle, 9)) {
		t.Fatal("a loop after a large valid response was missed")
	}
}

func TestLLMDecisionStreamKeepsLegacyWrappedJSON(t *testing.T) {
	s := testServer(t)
	var calls atomic.Int32
	expected := M{"skill_ids": []string{"synthetic-method"}}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": "```json\n" + string(workflowJSON(expected)) + "\n```"}}}}))
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": upstream.URL, "model": "synthetic-wrapped"}}}, 200)
	policyJob(t, s, func(q *request) {
		result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_intent", Schema: "ChatSkillSelection", Input: M{"candidates": []M{{"id": "synthetic-method"}}}})
		if err != nil || hash(result) != hash(expected) {
			t.Error("legacy single-object wrapper was rejected", result, err)
		}
	})
	if calls.Load() != 1 {
		t.Error("valid wrapped JSON was retried", calls.Load())
	}
}
