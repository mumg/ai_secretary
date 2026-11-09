package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLLMDebugHubHasNoHistoryAndNeverBlocksModel(t *testing.T) {
	var hub llmDebugHub
	closed := hub.begin(AnalysisRequest{Purpose: "synthetic"}, M{"model": "synthetic"})
	closed.request(M{"messages": []M{{"content": "Before opening"}}})
	closed.append("Before opening")
	closed.finish(nil)
	ch, unsubscribe := hub.subscribe()
	if len(ch) != 0 {
		t.Fatal("opening replayed old traffic")
	}
	active := hub.begin(AnalysisRequest{Purpose: "synthetic"}, M{"model": "synthetic"})
	active.request(M{"stream": true})
	active.append("Live")
	active.finish(nil)
	if len(ch) != 4 {
		t.Fatal("live events missing", len(ch))
	}
	unsubscribe()
	active.append("After closing")
	next, closeNext := hub.subscribe()
	defer closeNext()
	if len(next) != 0 {
		t.Fatal("reopening replayed old traffic")
	}
	// An unresponsive viewer is disconnected instead of blocking inference.
	for i := 0; i < 70; i++ {
		active.append("Synthetic fragment")
	}
	hub.Lock()
	count := len(hub.clients)
	hub.Unlock()
	if count != 0 {
		t.Fatal("slow viewer was not disconnected")
	}
}
func TestLLMDebugLiveStreamIncludesAllCallsAndPersistsNothing(t *testing.T) {
	s := testServer(t)
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer SYNTHETIC_DEBUG_KEY" {
			t.Error("test credential was not sent to model")
		}
		var payload M
		check(json.NewDecoder(r.Body).Decode(&payload))
		if payload["stream"] != true {
			t.Error("model did not stream")
		}
		content := "SYNTHETIC_INVALID_JSON"
		if calls > 1 {
			content = `{"reference_ids":[]}`
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": content}}}}))
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL, "model": "synthetic-debug-model"}}}, 200)
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Synthetic question", "debug": true}, 202).(map[string]any))
	frontend := httptest.NewServer(s)
	defer frontend.Close()
	client := &http.Client{Timeout: 10 * time.Second}
	response := must(client.Get(frontend.URL + "/api/v1/chat/debug/live"))
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	read := func() M {
		t.Helper()
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data: ") {
				var event M
				check(json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event))
				return event
			}
		}
		t.Fatal("debug stream ended", scanner.Err())
		return nil
	}
	if read()["type"] != "connected" {
		t.Fatal("live stream did not connect")
	}
	// A separate Server instance models the actual API/worker process boundary.
	worker := New(s.Pool, s.Config, s.Version)
	analyze := func() {
		policyJob(t, worker, func(q *request) {
			cfg := copyMap(q.llmConfig())
			cfg["api_key"] = "SYNTHETIC_DEBUG_KEY"
			_, err := q.attemptLLM(AnalysisRequest{Purpose: "archive_reference_selection", Prompt: "Synthetic system prompt", Input: M{"question": fmt.Sprintf("Synthetic question %d", calls+1), "context": strings.Repeat("Synthetic context ", 1000)}, Schema: "RelevantReferenceSelection"}, cfg, 1024)
			if calls == 1 && err == nil {
				t.Error("invalid JSON was accepted")
			}
		})
	}
	analyze()
	analyze()
	requests, failures, deltas := 0, 0, 0
	for i := 0; i < 8; i++ {
		event := read()
		body := string(workflowJSON(event))
		data := obj(event, "call")
		if strings.Contains(body, "SYNTHETIC_DEBUG_KEY") {
			t.Fatal("credential leaked into debugger")
		}
		switch event["event"] {
		case "request":
			requests++
			payload := obj(data, "request")
			if payload["stream"] != true || len(workflowRecords(payload["messages"])) != 2 {
				t.Error("actual request missing")
			}
		case "delta":
			deltas++
			if str(data, "text") == "" {
				t.Error("empty response delta")
			}
		case "finished":
			if data["status"] == "FAILED" {
				failures++
			}
		}
	}
	if requests != 2 || deltas != 2 || failures != 1 {
		t.Fatal("live calls or invalid response missing", requests, deltas, failures)
	}
	// Execution output crosses the same worker/API boundary, preserving the
	// full return independently of the small projection selected for the model.
	result := M{"xml": strings.Repeat("<synthetic>данные</synthetic>", 1000), "model_output": M{"summary": "Synthetic diagram"}}
	program := M{"revision": "synthetic-revision", "plan": M{"program": "return input.result;"}}
	worker.llmDebug.programResult(turn, program, result)
	event := read()
	data := obj(event, "call")
	if event["event"] != "program_result" || hash(data["result"]) != hash(result) || data["request_id"] != turn["id"] || data["revision"] != program["revision"] || data["program"] != "return input.result;" {
		t.Fatal("script return or execution identity missing from live debugger", event["event"])
	}
	worker.llmDebug.programError(turn, M{"revision": "synthetic-failed", "plan": M{"program": "throw Error('Synthetic failure');"}, "error": M{"class": "program", "message": "Synthetic runtime failure"}})
	failed := read()
	if failed["event"] != "program_error" || obj(obj(failed, "call"), "error")["message"] != "Synthetic runtime failure" || obj(failed, "call")["status"] != "FAILED" {
		t.Fatal("runtime failure did not cross worker/API debug transport")
	}
	worker.llmDebug.programToolResult(turn, program, M{"run_id": "synthetic-run", "tool_id": "synthetic:read", "status": "COMPLETED", "result": result})
	returned := read()
	if returned["event"] != "program_tool_result" || hash(obj(returned, "call")["result"]) != hash(result) {
		t.Fatal("tool output did not cross worker/API debug transport")
	}
	response.Body.Close()
	deadline := time.Now().Add(time.Second)
	for {
		var count int
		check(s.Pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_locks WHERE locktype='advisory' AND classid=hashtext('llm-debug:'||current_schema())::oid AND objsubid=2 AND granted`).Scan(&count))
		if count == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("closed viewer still subscribed")
		}
		time.Sleep(time.Millisecond)
	}
	analyze() // This call occurs while no window is open and must disappear.
	worker.llmDebug.programResult(turn, program, M{"must_not_replay": true})
	response2 := must(client.Get(frontend.URL + "/api/v1/chat/debug/live"))
	defer response2.Body.Close()
	scanner = bufio.NewScanner(response2.Body)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	if read()["type"] != "connected" {
		t.Fatal("reopen did not connect")
	}
	analyze()
	for i := 0; i < 4; i++ {
		event := read()
		if event["event"] == "request" {
			messages := workflowRecords(obj(obj(event, "call"), "request")["messages"])
			if !strings.Contains(str(messages[1], "content"), "Synthetic question 4") {
				t.Fatal("reopen replayed an old request")
			}
			if len(str(messages[1], "content")) < 10000 {
				t.Fatal("large request was truncated by notification framing")
			}
		}
	}
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if boolean(row, "debug") || len(workflowRecords(row["debug_responses"])) != 0 {
		t.Fatal("debug was stored in chat history")
	}
	policyJob(t, s, func(q *request) {
		if len(q.rows(`SELECT request_id FROM chat_request_live WHERE debug_responses<>'[]'::jsonb`)) > 0 {
			t.Error("debug persisted to database")
		}
	})
}

// The upstream deliberately withholds the answer until each reasoning fragment
// is visible through the API/worker boundary. A buffered final response cannot
// satisfy this test, and reasoning must never enter structured answer parsing.
func TestLMStudioDebugStreamsReasoningBeforeAnswer(t *testing.T) {
	for _, field := range []string{"reasoning", "reasoning_content"} {
		t.Run(field, func(t *testing.T) {
			s := testServer(t)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			advance := make(chan struct{}, 2)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload M
				if json.NewDecoder(r.Body).Decode(&payload) != nil || payload["stream"] != true {
					t.Error("LM Studio request must stream")
				}
				w.Header().Set("Content-Type", "text/event-stream")
				for _, text := range []string{"Synthetic reasoning ", "continues"} {
					fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{field: text}}}}))
					w.(http.Flusher).Flush()
					select {
					case <-advance:
					case <-r.Context().Done():
						return
					}
				}
				fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": `{"reference_ids":[]}`}, "finish_reason": "stop"}}}))
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "lmstudio", "base_url": upstream.URL, "model": "synthetic-debug-model"}}}, 200)
			frontend := httptest.NewServer(s)
			defer frontend.Close()
			req := must(http.NewRequestWithContext(ctx, "GET", frontend.URL+"/api/v1/chat/debug/live", nil))
			response := must(http.DefaultClient.Do(req))
			defer response.Body.Close()
			scanner := bufio.NewScanner(response.Body)
			read := func() M {
				t.Helper()
				for scanner.Scan() {
					if line := scanner.Text(); strings.HasPrefix(line, "data: ") {
						var event M
						if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event); err != nil {
							t.Fatal(err)
						}
						return event
					}
				}
				t.Fatal("live debug stopped before reasoning arrived", scanner.Err())
				return nil
			}
			if read()["type"] != "connected" {
				t.Fatal("viewer did not connect")
			}
			worker := New(s.Pool, s.Config, s.Version)
			done := make(chan struct{})
			var analysisErr error
			go func() {
				defer close(done)
				var result M
				_, jobErr := worker.job(ctx, func(q *request) bool {
					result, analysisErr = q.attemptLLM(AnalysisRequest{Purpose: "archive_reference_selection", Prompt: "Synthetic prompt", Input: "Synthetic input", Schema: "RelevantReferenceSelection"}, q.llmConfig(), 0)
					return true
				})
				if jobErr != nil {
					analysisErr = jobErr
				}
				if analysisErr == nil && string(workflowJSON(result)) != `{"reference_ids":[]}` {
					analysisErr = fmt.Errorf("reasoning contaminated structured answer: %v", result)
				}
			}()
			defer func() { cancel(); <-done }()
			for _, kind := range []string{"started", "request", "reasoning", "reasoning"} {
				event := read()
				if event["event"] != kind {
					t.Fatalf("expected %s before the answer, got %s", kind, event["event"])
				}
				if kind == "reasoning" {
					if str(obj(event, "call"), "text") == "" {
						t.Fatal("empty reasoning fragment")
					}
					advance <- struct{}{}
				}
			}
			if event := read(); event["event"] != "delta" || str(obj(event, "call"), "text") != `{"reference_ids":[]}` {
				t.Fatal("answer missing or mixed with reasoning", event)
			}
			if event := read(); event["event"] != "finished" || str(obj(event, "call"), "status") != "COMPLETED" {
				t.Fatal("call did not complete", event)
			}
			select {
			case <-done:
				if analysisErr != nil {
					t.Fatal(analysisErr)
				}
			case <-ctx.Done():
				t.Fatal("worker did not finish", ctx.Err())
			}
		})
	}
}
