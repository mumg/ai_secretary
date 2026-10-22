package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLLMGenerationUsesInactivityTimeout(t *testing.T) {
	for _, mode := range []string{"active-stream", "active-json", "idle-before-headers", "idle-after-fragment"} {
		t.Run(mode, func(t *testing.T) {
			s := testServer(t)
			stopHandler := make(chan struct{})
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				if mode == "idle-before-headers" {
					select {
					case <-r.Context().Done():
					case <-stopHandler:
					}
					return
				}
				if mode == "idle-after-fragment" {
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Partial response\"}}]}\n\n")
					w.(http.Flusher).Flush()
					select {
					case <-r.Context().Done():
					case <-stopHandler:
					}
					return
				}
				body := `{"choices":[{"message":{"content":"Synthetic answer"}}],"usage":{"prompt_tokens":12,"completion_tokens":3}}`
				if mode == "active-stream" {
					w.Header().Set("Content-Type", "text/event-stream")
					body = "data: {\"choices\":[{\"delta\":{\"content\":\"Synthetic answer\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"
				} else {
					w.Header().Set("Content-Type", "application/json")
				}
				// A complete JSON/SSE frame arrives after the former total deadline.
				// Raw byte arrivals must extend the timer even before a frame is parsed.
				step := (len(body) + 7) / 8
				for start := 0; start < len(body); start += step {
					select {
					case <-r.Context().Done():
						return
					case <-time.After(180 * time.Millisecond):
					}
					fmt.Fprint(w, body[start:min(len(body), start+step)])
					w.(http.Flusher).Flush()
				}
			}))
			defer func() { close(stopHandler); upstream.Close() }()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL, "model": "synthetic-idle-model"}}}, 200)
			started := time.Now()
			var attemptErr error
			_, err := s.job(context.Background(), func(q *request) bool {
				cfg := copyMap(q.llmConfig())
				cfg["provider"] = "openai"
				cfg["base_url"] = upstream.URL
				cfg["model"] = "synthetic-idle-model"
				cfg["request_timeout_seconds"] = 1
				_, attemptErr = q.attemptLLM(AnalysisRequest{Prompt: "Synthetic instruction", Input: "Synthetic material"}, cfg, 1024)
				return true
			})
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(mode, "active") {
				if attemptErr != nil || time.Since(started) < time.Second {
					t.Fatalf("active response hit total deadline: %v", attemptErr)
				}
			} else {
				if llmOutcome(attemptErr) != "timeout" {
					t.Fatalf("inactivity not classified as timeout: %v", attemptErr)
				}
				if time.Since(started) > 4*time.Second {
					t.Fatal("silent response was not canceled promptly")
				}
			}
			if mode == "idle-after-fragment" {
				var count int64
				if err := s.Pool.QueryRow(context.Background(), `SELECT output_tokens FROM llm_recent_requests ORDER BY id DESC LIMIT 1`).Scan(&count); err != nil || count <= 0 {
					t.Fatal("partial usage lost after timeout", err, count)
				}
			}
		})
	}
}

func TestLLMIdleTimeoutPreservesParentCancellation(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	ctx, idle := newLLMIdleTimeout(parent, time.Minute)
	defer idle.stop()
	idle.received()
	cancel()
	select {
	case <-ctx.Done():
		if !errors.Is(context.Cause(ctx), context.Canceled) {
			t.Fatal(context.Cause(ctx))
		}
	case <-time.After(time.Second):
		t.Fatal("parent cancellation ignored")
	}
}
