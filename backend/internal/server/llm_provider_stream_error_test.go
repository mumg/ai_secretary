package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLMStudioContextErrorInSuccessfulHTTPStream(t *testing.T) {
	for _, streaming := range []bool{true, false} {
		t.Run(fmt.Sprint(streaming), func(t *testing.T) {
			s := testServer(t)
			calls := 0
			seenInputs := map[string]bool{}
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				var payload M
				check(json.NewDecoder(r.Body).Decode(&payload))
				fingerprint := hash(payload["messages"])
				if seenInputs[fingerprint] {
					t.Error("identical rejected request repeated")
				}
				seenInputs[fingerprint] = true
				errorBody := M{"error": M{"message": "The number of tokens to keep from the initial prompt is greater than the context length. Try to load the model with a larger context length. synthetic-private-value"}}
				if streaming {
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprintf(w, "event: error\ndata: %s\n\n", workflowJSON(errorBody))
					return
				}
				writeJSON(w, 200, errorBody)
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "lmstudio", "base_url": upstream.URL}}}, 200)
			_, err := s.job(context.Background(), func(q *request) bool {
				must(q.llm("Analyze synthetic data", M{"body": "Synthetic transcript"}, "AnalysisResult", nil, "message_analysis"))
				return true
			})
			var failure *llmFailure
			if !errors.As(err, &failure) || !failure.contextLimit || !failure.terminal || llmOutcome(err) != "context_limit" || calls != 2 {
				t.Fatal("provider context refusal was lost or retried", calls, err)
			}
			if strings.Contains(err.Error(), "synthetic-private-value") {
				t.Fatal("raw provider details leaked into the public error")
			}
			var outcome string
			check(s.Pool.QueryRow(context.Background(), `SELECT outcome FROM llm_recent_requests ORDER BY id DESC LIMIT 1`).Scan(&outcome))
			if outcome != "context_limit" {
				t.Fatal("statistics still report a format error", outcome)
			}
		})
	}
}

func TestLMStudioBackendFailureIsNotFormatError(t *testing.T) {
	s := testServer(t)
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: error\ndata: {\"error\":{\"message\":\"Error in iterating prediction stream: Encountered fatal exception in the backend generation thread. synthetic-private-value\"}}\n\n")
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "lmstudio", "base_url": upstream.URL}}}, 200)
	_, err := s.job(context.Background(), func(q *request) bool {
		must(q.llm("Synthetic schema request", M{}, "AnalysisResult", nil, "message_analysis"))
		return true
	})
	var failure *llmFailure
	if !errors.As(err, &failure) || !failure.providerError || !failure.terminal || llmOutcome(err) != "provider_error" || calls != 1 {
		t.Fatal("fatal provider engine error was misclassified or retried", calls, err)
	}
	if strings.Contains(err.Error(), "synthetic-private-value") {
		t.Fatal("raw engine trace leaked")
	}
}

func TestEmptyProviderCompletionIsNotSchemaError(t *testing.T) {
	for _, streaming := range []bool{true, false} {
		t.Run(fmt.Sprint(streaming), func(t *testing.T) {
			s := testServer(t)
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if streaming {
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprint(w, "data: {\"choices\":[]}\n\ndata: [DONE]\n\n")
				} else {
					writeJSON(w, 200, M{"choices": []M{}})
				}
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL, "model": "synthetic"}}}, 200)
			_, err := s.job(t.Context(), func(q *request) bool {
				must(q.llm("Plan a synthetic protocol probe", M{"pipeline_phase": "planning"}, "ChatProgramPlan", nil))
				return true
			})
			var failure *llmFailure
			if !errors.As(err, &failure) || !failure.providerError || !failure.terminal || llmOutcome(err) != "provider_error" || calls != 1 || !strings.Contains(err.Error(), "без текста") {
				t.Fatal("empty provider result treated as a bad model decision or retried", calls, err)
			}
		})
	}
}
