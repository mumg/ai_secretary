//go:build live_llm

package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"sync/atomic"
	"testing"
)

func TestLiveOllamaPlannerRecoversNativeCall(t *testing.T) {
	s := liveConnectionServer(t)
	policyJob(t, s, func(q *request) {
		cfg := q.llmRoute("chat_tools")
		if cfg["provider"] != "ollama" {
			t.Skip("requires a configured Ollama connection")
		}
		target, err := url.Parse(str(cfg, "base_url"))
		if err != nil {
			t.Fatal(err)
		}
		proxy := httputil.NewSingleHostReverseProxy(target)
		var calls atomic.Int64
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/chat" {
				n := calls.Add(1)
				data := must(io.ReadAll(r.Body))
				var payload M
				check(json.Unmarshal(data, &payload))
				if boolean(payload, "think") != (n == 1) {
					t.Error("unexpected recovery reasoning mode")
				}
				if n == 1 {
					w.Header().Set("Content-Type", "application/x-ndjson")
					json.NewEncoder(w).Encode(M{"message": M{"content": "", "thinking": "Synthetic reasoning", "tool_calls": []M{{"function": M{"name": "call", "arguments": M{"tool_id": "core.create_task", "arguments": `{"title":"Unvalidated synthetic action"}`}}}}}, "done": true, "done_reason": "stop"})
					return
				}
				r.Body = io.NopCloser(bytes.NewReader(data))
			}
			proxy.ServeHTTP(w, r)
		}))
		defer upstream.Close()
		cfg = copyMap(cfg)
		cfg["base_url"], cfg["thinking"] = upstream.URL, 1
		result, err := q.configuredLLM(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolStart", Reasoning: true, Prompt: chatToolPrompt, Input: M{"phase": "interpret", "user_request": "Ответь одним словом: готово.", "tools": []M{}, "observations": []M{}}}, cfg)
		if err != nil || result["action"] != "answer" || str(result, "answer") == "" || calls.Load() != 2 {
			t.Fatalf("live planner did not recover with a validated answer: calls=%d err=%v keys=%v", calls.Load(), err, result)
		}
	})
}
