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
	"time"
)

func TestTokenUsagePreservesZeroAndReplacesCumulativeFrames(t *testing.T) {
	var m llmTokenCount
	m.begin([]M{{"role": "user", "content": "Synthetic request"}}, nil)
	if m.inputTokens == nil || *m.inputTokens == 0 || m.outputTokens == nil || *m.outputTokens != 0 {
		t.Fatal("initial input/output estimates share state")
	}
	m.generated.WriteString("hello")
	m.observe(M{"usage": M{"prompt_tokens": float64(12), "completion_tokens": float64(4)}})
	m.observe(M{"usage": M{"prompt_tokens": float64(12), "completion_tokens": float64(4)}})
	m.finish()
	if *m.inputTokens != 12 || *m.outputTokens != 4 || m.inputTokensEstimated || m.outputTokensEstimated {
		t.Fatal("provider usage was double-counted or estimated")
	}
	m.observe(M{"usage": M{"prompt_tokens": float64(0), "completion_tokens": float64(0)}})
	if *m.inputTokens != 0 || *m.outputTokens != 0 {
		t.Fatal("explicit zero was ignored")
	}
	for _, value := range []any{nil, "50", float64(-1), float64(1.5)} {
		if tokenNumber(value) != nil {
			t.Fatal("accepted invalid token usage")
		}
	}
}

func TestLLMTokenUsageAcrossTransportsAndRollback(t *testing.T) {
	cases := []struct {
		name, provider, body, contentType string
		failure, estimated                bool
		input, output                     int64
	}{
		{"ollama-json", "ollama", `{"message":{"content":"hello"},"prompt_eval_count":55,"eval_count":8}`, "application/json", false, false, 55, 8},
		{"openai-stream", "openai", "data: {\"choices\":[{\"delta\":{\"content\":\"hello\"},\"finish_reason\":\"stop\"}]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":44,\"completion_tokens\":9}}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":44,\"completion_tokens\":9}}\n\ndata: [DONE]\n\n", "text/event-stream", false, false, 44, 9},
		{"openai-truncated-usage-after-finish", "openai", "data: {\"choices\":[{\"delta\":{\"content\":\"hello\"},\"finish_reason\":\"length\"}]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":66,\"completion_tokens\":10}}\n\ndata: [DONE]\n\n", "text/event-stream", true, false, 66, 10},
		{"ollama-length", "ollama", "{\"message\":{\"content\":\"hello\"},\"done\":true,\"done_reason\":\"length\",\"prompt_eval_count\":77,\"eval_count\":11}\n", "application/x-ndjson", true, false, 77, 11},
		{"fallback-chunks", "ollama", "{\"message\":{\"content\":\"hel\"}}\n{\"message\":{\"content\":\"lo\"},\"done\":true}\n", "application/x-ndjson", false, true, 0, 2},
		{"interrupted-fallback", "ollama", "{\"message\":{\"content\":\"hello\"}}\n", "application/x-ndjson", true, true, 0, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var p M
				_ = json.NewDecoder(r.Body).Decode(&p)
				if r.Method == "POST" && tc.provider == "openai" && !boolean(obj(p, "stream_options"), "include_usage") {
					t.Error("stream usage not requested")
				}
				w.Header().Set("Content-Type", tc.contentType)
				fmt.Fprint(w, tc.body)
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": tc.provider, "base_url": upstream.URL, "model": "synthetic-token-model", "max_output_tokens": 1024}}}, 200)
			var callErr error
			_, err := s.job(context.Background(), func(q *request) bool {
				_, callErr = q.llm("Synthetic instruction", M{"subject": "Synthetic token request", "body": "Sample message"}, "", nil, "message_analysis")
				panic(errors.New("synthetic rollback"))
			})
			if err == nil || (callErr != nil) != tc.failure {
				t.Fatalf("expected result/rollback mismatch: %v %v", callErr, err)
			}
			var input, output int64
			var inputEstimated, outputEstimated bool
			if e := s.Pool.QueryRow(context.Background(), `SELECT input_tokens,output_tokens,input_tokens_estimated,output_tokens_estimated FROM llm_recent_requests ORDER BY id DESC LIMIT 1`).Scan(&input, &output, &inputEstimated, &outputEstimated); e != nil {
				t.Fatal(e)
			}
			if output != tc.output || (!tc.estimated && input != tc.input) || input <= 0 || inputEstimated != tc.estimated || outputEstimated != tc.estimated {
				t.Fatalf("wrong persisted counters %d %d %t %t", input, output, inputEstimated, outputEstimated)
			}
			status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
			usage := obj(obj(status, "llm_token_usage"), "periods")
			total := obj(obj(usage, "day"), "total")
			if num(total, "input_tokens") != float64(input) || num(total, "output_tokens") != float64(output) || num(total, "counted_requests") != 1 {
				t.Fatal("usage lost after rollback", total)
			}
		})
	}
}

func TestLLMTokenUsagePeriodsAndConnectionGroups(t *testing.T) {
	s := testServer(t)
	now := time.Now().UTC()
	insert := func(age time.Duration, kind, conn string, input, output any, estimated bool) {
		_, err := s.Pool.Exec(context.Background(), `INSERT INTO llm_recent_requests(started_at,finished_at,request_type,connection_id,outcome,input_tokens,output_tokens,input_tokens_estimated,output_tokens_estimated)
   VALUES($1,$1,$2,$3,'success',$4,$5,$6,$6)`, now.Add(-age), kind, conn, input, output, estimated)
		if err != nil {
			t.Fatal(err)
		}
	}
	insert(time.Hour, "message_analysis", "connection-a", 100, 20, false)
	insert(48*time.Hour, "message_analysis", "connection-b", 200, 30, true)
	insert(10*24*time.Hour, "meeting_summary", "connection-a", 300, 40, false)
	insert(31*24*time.Hour, "message_analysis", "connection-a", 9999, 9999, false)
	insert(time.Hour, "legacy", "default", nil, nil, false)
	_, err := s.Pool.Exec(context.Background(), `INSERT INTO llm_recent_requests(request_type,connection_id,outcome,input_tokens,output_tokens) VALUES('pending','connection-a','pending',500,500)`)
	if err != nil {
		t.Fatal(err)
	}
	status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	periods := obj(obj(status, "llm_token_usage"), "periods")
	for _, tc := range []struct {
		id                                       string
		input, output, requests, counted, groups int
	}{{"day", 100, 20, 2, 1, 2}, {"week", 300, 50, 3, 2, 3}, {"month", 600, 90, 4, 3, 3}} {
		p := obj(periods, tc.id)
		total := obj(p, "total")
		if num(total, "input_tokens") != float64(tc.input) || num(total, "output_tokens") != float64(tc.output) || num(total, "requests") != float64(tc.requests) || num(total, "counted_requests") != float64(tc.counted) {
			t.Fatalf("%s total %v", tc.id, total)
		}
		connections := p["by_connection"].([]any)
		if len(connections) != tc.groups {
			t.Fatalf("%s groups: %v", tc.id, connections)
		}
	}
	week := obj(obj(periods, "week"), "total")
	if num(week, "estimated_input_tokens") != 200 || num(week, "estimated_output_tokens") != 30 || num(week, "estimated_requests") != 1 {
		t.Fatal("estimates were not separated", week)
	}
	// Legacy records must remain unknown, even when byte counters exist.
	var unknown int
	if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM llm_recent_requests WHERE request_type='legacy' AND input_tokens IS NULL AND output_tokens IS NULL").Scan(&unknown); err != nil || unknown != 1 {
		t.Fatal("legacy usage was fabricated")
	}
}

func TestTokenUsageResolvesSelectedDefaultConnection(t *testing.T) {
	s := testServer(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, M{"message": M{"content": "sample"}, "prompt_eval_count": float64(5), "eval_count": float64(2)})
	}))
	defer upstream.Close()
	conn := call(t, s, "POST", "/api/v1/admin/llm/connections", M{"label": "Synthetic connection", "provider": "ollama", "base_url": upstream.URL, "model": "sample", "settings": M{}}, 201).(map[string]any)
	id := str(M(conn), "id")
	call(t, s, "POST", "/api/v1/admin/llm/connections/"+id+"/default", M{}, 200)
	_, err := s.job(context.Background(), func(q *request) bool { must(q.llm("Sample", "Sample", "", nil)); return true })
	if err != nil {
		t.Fatal(err)
	}
	var actual string
	if err := s.Pool.QueryRow(context.Background(), "SELECT connection_id FROM llm_recent_requests ORDER BY id DESC LIMIT 1").Scan(&actual); err != nil || actual != id {
		t.Fatalf("default connection identity lost: %s %v", actual, err)
	}
	if strings.TrimSpace(actual) == "default" {
		t.Fatal("logical alias persisted")
	}
}

func TestLLMLiveTokenCountersBeforeCompletion(t *testing.T) {
	s := testServer(t)
	frames := make(chan string)
	received := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(received)
		w.Header().Set("Content-Type", "text/event-stream")
		for frame := range frames {
			fmt.Fprint(w, frame)
			w.(http.Flusher).Flush()
		}
	}))
	defer upstream.Close()
	defer close(frames)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL, "model": "synthetic-progress-model", "max_output_tokens": 1024}}}, 200)
	finished := make(chan error, 1)
	go func() {
		_, err := s.job(context.Background(), func(q *request) bool {
			_, err := q.llm("Synthetic instruction", "Sample input", "", nil)
			if err != nil {
				panic(err)
			}
			return true
		})
		finished <- err
	}()
	select {
	case <-received:
	case <-time.After(5 * time.Second):
		t.Fatal("request not sent")
	}
	waitCounters := func(output int64, estimated bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			var input, out *int64
			var estimate bool
			var outcome string
			err := s.Pool.QueryRow(context.Background(), `SELECT input_tokens,output_tokens,output_tokens_estimated,outcome FROM llm_recent_requests ORDER BY id DESC LIMIT 1`).Scan(&input, &out, &estimate, &outcome)
			if err == nil && input != nil && *input > 0 && out != nil && *out == output && estimate == estimated && outcome == "pending" {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("live counters did not update before response completion")
	}
	waitCounters(0, true) // The provider has not even sent response headers.
	frames <- "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"h\"}}]}\n\n"
	waitCounters(1, true)
	frames <- "data: {\"choices\":[{\"delta\":{\"content\":\"ello\"}}]}\n\n"
	waitCounters(2, true) // Timer flushes the latest fragment even without another frame.
	var generation float64
	if err := s.Pool.QueryRow(context.Background(), `SELECT generation_ms FROM llm_recent_requests ORDER BY id DESC LIMIT 1`).Scan(&generation); err != nil || generation <= 0 {
		t.Fatal("live generation timing missing", generation, err)
	}
	frames <- "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":55,\"completion_tokens\":7}}\n\n"
	waitCounters(7, false)
	var afterUsage float64
	if err := s.Pool.QueryRow(context.Background(), `SELECT generation_ms FROM llm_recent_requests ORDER BY id DESC LIMIT 1`).Scan(&afterUsage); err != nil || afterUsage != generation {
		t.Fatal("usage-only tail changed decoding speed", generation, afterUsage, err)
	}
	frames <- "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":55,\"completion_tokens\":7}}\n\ndata: [DONE]\n\n"
	// End the handler while keeping deferred close safe on failure.
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("request did not complete")
	}
	var input, output int64
	var estimated bool
	if err := s.Pool.QueryRow(context.Background(), `SELECT input_tokens,output_tokens,output_tokens_estimated FROM llm_recent_requests ORDER BY id DESC LIMIT 1`).Scan(&input, &output, &estimated); err != nil {
		t.Fatal(err)
	}
	if input != 55 || output != 7 || estimated {
		t.Fatalf("final usage changed: %d %d %t", input, output, estimated)
	}
	// A delayed progress write must not replace final authoritative counters.
	var stale llmTokenCount
	stale.begin([]M{{"role": "user", "content": "stale"}}, nil)
	var id int64
	if err := s.Pool.QueryRow(context.Background(), `SELECT id FROM llm_recent_requests ORDER BY id DESC LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	s.updateLLMRecentTokens(id, &stale)
	if err := s.Pool.QueryRow(context.Background(), `SELECT output_tokens FROM llm_recent_requests WHERE id=$1`, id).Scan(&output); err != nil || output != 7 {
		t.Fatal("late progress overwrote final usage", err, output)
	}
}
