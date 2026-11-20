package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLLMRepetitionGuard(t *testing.T) {
	if !repeatingLLMOutput(strings.Repeat(strings.Repeat("Repeated synthetic phrase. ", 24), 8)) {
		t.Fatal("long generation loop was not stopped")
	}
	if !repeatingLLMOutput(`{"faithful": true, "permissions": [{"flag": "app_admin", "quote": "Разрешаю"` + strings.Repeat("\t", 4096)) {
		t.Fatal("a started JSON answer stuck on whitespace was not stopped")
	}
	if repeatingLLMOutput(`{"faithful": true,` + strings.Repeat("\n", 64) + `"issues": []}`) {
		t.Fatal("ordinary JSON indentation was treated as a loop")
	}
	if repeatingLLMOutput(strings.Repeat(" ", 8192)) {
		t.Fatal("whitespace is not a semantic generation loop")
	}
	var list strings.Builder
	for i := 0; i < 100; i++ {
		list.WriteString(strings.Repeat("Common table column ", 10))
		list.WriteString(strings.Repeat("x", i))
		list.WriteString("\n")
	}
	if repeatingLLMOutput(list.String()) {
		t.Fatal("distinct table rows were mistaken for a loop")
	}
}

func TestLLMRepetitiveStreamStopsBeforeSuccess(t *testing.T) {
	s := testServer(t)
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/x-ndjson")
		for i := 0; i < 12; i++ {
			json.NewEncoder(w).Encode(M{"message": M{"content": strings.Repeat("Synthetic repeated paragraph. ", 24)}, "done": false})
			w.(http.Flusher).Flush()
		}
		json.NewEncoder(w).Encode(M{"message": M{"content": ""}, "done": true})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL}}}, 200)
	var emitted string
	_, err := s.job(context.Background(), func(q *request) bool {
		must(q.llm("Generate", "Synthetic input", "", func(chunk string) { emitted += chunk }))
		return true
	})
	var failure *llmFailure
	if !errors.As(err, &failure) || !failure.terminal || !strings.Contains(failure.message, "зациклилась") || calls != 1 || emitted != "" {
		t.Fatal("repeated generation was accepted or retried", calls, err, len(emitted))
	}
}

func TestLLMReviewRepetitionRetriesOnlyOnce(t *testing.T) {
	testLLMReadOnlyRecovery(t, "ChatGoalReview")
}

func TestLLMSkillSelectionRepetitionRetriesOnlyOnce(t *testing.T) {
	testLLMReadOnlyRecovery(t, "ChatSkillSelection")
}

func TestArtifactRecoveryContentRepetitionRetriesOnlyOnce(t *testing.T) {
	testLLMReadOnlyRecovery(t, "ArtifactContentReview")
}

func testLLMReadOnlyRecovery(t *testing.T, schema string) {
	t.Helper()
	for _, scenario := range []string{"valid", "negative", "repeated"} {
		t.Run(scenario, func(t *testing.T) {
			s := testServer(t)
			calls, format, originalInput := 0, "", ""
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload M
				check(json.NewDecoder(r.Body).Decode(&payload))
				calls++
				messages := workflowRecords(payload["messages"])
				input := str(messages[len(messages)-1], "content")
				if calls == 1 {
					format, originalInput = hash(payload["response_format"]), input
				} else if format != hash(payload["response_format"]) || originalInput != input || !strings.Contains(str(messages[0], "content"), "только JSON") {
					t.Error("recovery weakened the contract, changed evidence or omitted format correction")
				}
				w.Header().Set("Content-Type", "text/event-stream")
				send := func(text string) {
					_, _ = w.Write(append(append([]byte("data: "), workflowJSON(M{"choices": []M{{"delta": M{"content": text}}}})...), []byte("\n\n")...))
					w.(http.Flusher).Flush()
				}
				if calls == 1 || scenario == "repeated" {
					for i := 0; i < 12; i++ {
						send(strings.Repeat("Synthetic scope review keeps considering the same question. ", 24))
					}
				} else {
					faithful := scenario == "valid"
					verdict := M{"faithful": faithful, "issues": []string{}, "permissions": []M{}}
					if schema == "ArtifactContentReview" {
						delete(verdict, "permissions")
						verdict["coverage"] = []M{}
					}
					if schema == "ChatSkillSelection" {
						ids := []string{}
						if faithful {
							ids = append(ids, "synthetic-method")
						}
						verdict = M{"skill_ids": ids}
					}
					send(string(workflowJSON(verdict)))
				}
				_, _ = w.Write([]byte("data: [DONE]\n\n"))
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": upstream.URL, "model": "synthetic-review", "thinking": 1}}}, 200)
			policyJob(t, s, func(q *request) {
				result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: schema, Reasoning: true, Prompt: "Проверь учебное понимание", Input: M{"user_request": "Покажи учебный макет", "candidates": []M{{"id": "synthetic-method"}}, "proposed_understanding": M{"goal": "Показать учебный макет"}}})
				positive := boolean(result, "faithful")
				if schema == "ChatSkillSelection" {
					positive = len(stringsArray(result["skill_ids"])) == 1
				}
				if scenario == "repeated" {
					var failure *llmFailure
					if !errors.As(err, &failure) || !failure.terminal {
						t.Error("second invalid review was accepted or can retry without a bound", result, err)
					}
				} else if err != nil || positive != (scenario == "valid") {
					t.Error("recovery did not preserve the validated positive or negative verdict", result, err)
				}
				if num(q.llmRoute("chat_tools"), "thinking") != 1 {
					t.Error("review recovery changed the saved model settings")
				}
			})
			if calls != 2 {
				t.Fatalf("got %d calls; expected one bounded recovery", calls)
			}
		})
	}
}
