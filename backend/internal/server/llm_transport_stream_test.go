package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestArchiveReferenceSelectionStreamsBeyondInactivityBudget(t *testing.T) {
	s := testServer(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		check(json.NewDecoder(r.Body).Decode(&payload))
		if payload["stream"] != true {
			t.Error("archive selection did not request streaming")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, part := range []string{`{"`, `reference`, `_ids`, `":[`, `"E1"`, `]`, `}`} {
			time.Sleep(180 * time.Millisecond)
			fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": part}}}}))
			w.(http.Flusher).Flush()
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL, "model": "synthetic-selector"}}}, 200)
	fragments := 0
	policyJob(t, s, func(q *request) {
		cfg := copyMap(q.llmConfig())
		cfg["provider"], cfg["base_url"], cfg["model"] = "openai", upstream.URL, "synthetic-selector"
		cfg["request_timeout_seconds"] = 1
		started := time.Now()
		answer, err := q.attemptLLM(AnalysisRequest{Purpose: "archive_reference_selection", Prompt: "Select synthetic sources", Input: M{"question": "Synthetic question"}, Schema: "RelevantReferenceSelection", Stream: AnalysisStream{Emit: func(string) { fragments++ }}}, cfg, 1024)
		if err != nil || strings.Join(stringsArray(answer["reference_ids"]), ",") != "E1" || fragments != 7 || time.Since(started) < time.Second {
			t.Error("active archive stream failed or lost progress", err, fragments)
		}
	})
}

func TestLLMStreamsWithoutProgressSubscriber(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			s := testServer(t)
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload M
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				calls++
				if !boolean(payload, "stream") {
					// Reproduce a gateway that cannot wait for a buffered answer.
					w.WriteHeader(http.StatusGatewayTimeout)
					return
				}
				content := "Ready"
				if payload["format"] != nil || payload["response_format"] != nil {
					content = `{"reference_ids":["E1"]}`
				}
				if provider == "openai" {
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprint(w, ": keepalive\n\nevent: message\n")
					for _, part := range []string{content[:2], content[2:]} {
						data := must(json.Marshal(M{"choices": []M{{"delta": M{"content": part}}}}))
						fmt.Fprintf(w, "data: %s\n\n", data)
					}
					fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
				} else {
					w.Header().Set("Content-Type", "application/x-ndjson")
					for _, part := range []string{content[:2], content[2:]} {
						json.NewEncoder(w).Encode(M{"message": M{"content": part}, "done": false})
					}
					json.NewEncoder(w).Encode(M{"message": M{"content": ""}, "done": true})
				}
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": provider, "base_url": upstream.URL}}}, 200)
			call(t, s, "POST", "/api/v1/admin/llm/connections/default/test", M{}, 200)
			_, err := s.job(context.Background(), func(q *request) bool {
				answer, err := q.analysisValue(AnalysisRequest{Purpose: "archive_reference_selection", Prompt: "Select sources", Input: M{"text": "Synthetic input"}, Schema: "RelevantReferenceSelection"})
				if err != nil || strings.Join(stringsArray(answer["reference_ids"]), ",") != "E1" {
					t.Errorf("structured streamed answer missing: %v %v", answer, err)
				}
				return true
			})
			if err != nil || calls != 2 {
				t.Fatalf("non-subscribed calls did not stream: calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestThreadStreamDraftSurvivesGatewayTimeoutAndWorkerRestart(t *testing.T) {
	s := testServer(t)
	const prefix = `{"overview":"Synthetic overview",`
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			return
		}
		if !boolean(payload, "stream") {
			t.Error("thread analysis did not request streaming")
		}
		calls++
		if calls > 1 {
			messages := payload["messages"].([]any)
			var input M
			if err := json.Unmarshal([]byte(str(messages[1].(map[string]any), "content")), &input); err != nil || str(input, "generated_tail") != prefix || str(obj(input, "original_input"), "subject") != "Synthetic thread" {
				t.Error("retry lost the draft or original input", err)
			}
		}
		if calls == 2 {
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		part := prefix
		if calls > 2 {
			part = `"topics":[],"changes":[]}`
		}
		data := must(json.Marshal(M{"choices": []M{{"delta": M{"content": part}}}}))
		fmt.Fprintf(w, "data: %s\n\n", data)
		if calls > 2 {
			fmt.Fprint(w, "data: [DONE]\n\n")
		} // The first response closes before completion, retaining its prefix.
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL}}}, 200)
	const scopeID = "33333333-3333-4333-8333-333333333333"
	analysisCall := AnalysisRequest{Purpose: "thread_topics", Scope: &AnalysisScope{ID: scopeID, Key: "0"}, Prompt: "Analyze synthetic thread", Input: M{"subject": "Synthetic thread"}, Schema: "ThreadTopicAnalysis"}
	var analysisErr error
	_, err := s.job(context.Background(), func(q *request) bool {
		_, analysisErr = q.analysisValue(analysisCall)
		return true
	})
	if err != nil || !modelTimedOut(analysisErr) || calls != 2 {
		t.Fatalf("interruption was not deferred: calls=%d error=%v/%v", calls, err, analysisErr)
	}
	var draft string
	if err := s.Pool.QueryRow(context.Background(), "SELECT result->>'_stream_draft' FROM llm_analysis_steps WHERE scope_id=$1", scopeID).Scan(&draft); err != nil || draft != prefix {
		t.Fatalf("empty gateway response erased saved draft: %q %v", draft, err)
	}
	restarted := New(s.Pool, s.Config, s.Version)
	_, err = restarted.job(context.Background(), func(q *request) bool {
		answer, err := q.analysisValue(analysisCall)
		if err != nil || str(answer, "overview") != "Synthetic overview" {
			t.Errorf("saved stream did not resume: %v %v", answer, err)
		}
		return true
	})
	if err != nil || calls != 3 {
		t.Fatalf("worker restarted generation instead of resuming: calls=%d err=%v", calls, err)
	}
}

func TestLLMLargeStreamEnvelopesDoNotTruncateContextBudget(t *testing.T) {
	s := testServer(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		padding := strings.Repeat("_", 1<<20)
		for i := 0; i < 17; i++ {
			json.NewEncoder(w).Encode(M{"message": M{"content": ""}, "metadata_padding": padding, "done": false})
		}
		json.NewEncoder(w).Encode(M{"message": M{"content": "Synthetic complete answer"}, "done": true})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL, "context_length": 32768}}}, 200)
	_, err := s.job(context.Background(), func(q *request) bool {
		answer := must(q.llm("Analyze", "Synthetic input", "", nil))
		if str(answer, "answer") != "Synthetic complete answer" {
			t.Fatal("large streamed envelope lost answer")
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}
