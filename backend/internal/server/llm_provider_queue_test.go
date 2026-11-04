package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestProviderQueuesDoNotBlockOtherProviders(t *testing.T) {
	for _, provider := range []string{"ollama", "openai_compatible"} {
		for _, fixed := range []bool{false, true} {
			name := provider + "/routed"
			if fixed {
				name = provider + "/document-stage"
			}
			t.Run(name, func(t *testing.T) {
				s := testServer(t)
				ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
				defer cancel()
				up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					writeJSON(w, 200, M{"message": M{"content": "Synthetic answer"}, "done": true, "choices": []M{{"message": M{"content": "Synthetic answer"}, "finish_reason": "stop"}}})
				}))
				defer up.Close()
				a := routingConnection(t, s, "Synthetic busy provider", "ollama", up.URL, "synthetic-a", "", M{})
				b := routingConnection(t, s, "Synthetic available provider", provider, up.URL, "synthetic-b", "", M{})
				call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(a, "id")+"/default", nil, 200)
				routingModel(t, s, "message_analysis", M{}, M{"connection_id": b["id"], "settings": M{}})
				held := must(s.Pool.Begin(ctx))
				defer held.Rollback(context.Background())
				check(acquireLLMConnectionSlot(ctx, held, 1, str(a, "id")))
				worker := New(s.Pool, s.Config, s.Version)
				chat := startQueuedAnalysis(worker, ctx, "chat_intent")
				id := waitUnboundLLM(t, s, ctx)
				for {
					var queue string
					check(s.Pool.QueryRow(ctx, "SELECT queue_key FROM llm_recent_requests WHERE id=$1", id).Scan(&queue))
					if queue == str(a, "id") {
						break
					}
					select {
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					case <-time.After(10 * time.Millisecond):
					}
				}
				if fixed {
					_, err := s.job(ctx, func(q *request) bool {
						cfg, err := q.llmConnection(str(b, "id"))
						check(err)
						result, err := q.configuredLLM(AnalysisRequest{Purpose: "message_analysis", Prompt: "Synthetic document stage", Input: M{"body": "Synthetic document"}}, cfg)
						if err != nil || str(result, "answer") != "Synthetic answer" {
							t.Fatal("another provider's chat blocked a document stage", err)
						}
						return false
					})
					if err != nil {
						t.Fatal(err)
					}
				} else {
					queuedResult(t, ctx, startQueuedAnalysis(s, ctx, "message_analysis"), "synthetic-b")
				}
				select {
				case <-chat:
					t.Fatal("default alias bypassed its occupied provider slot")
				default:
				}
				check(held.Rollback(context.Background()))
				queuedResult(t, ctx, chat, "synthetic-a")
				// Provider A now has a live chat penalty; provider B stays usable.
				queuedResult(t, ctx, startQueuedAnalysis(s, ctx, "message_analysis"), "synthetic-b")
			})
		}
	}
}
