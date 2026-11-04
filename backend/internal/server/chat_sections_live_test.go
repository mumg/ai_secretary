package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestChatSectionedFirstResponseStreamsBeforeModelEnds(t *testing.T) {
	for _, retry := range []bool{false, true} {
		t.Run(fmt.Sprint(retry), func(t *testing.T) {
			s := testServer(t)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			t.Cleanup(cancel)
			release := make(chan struct{})
			var releaseOnce sync.Once
			allowEnd := func() { releaseOnce.Do(func() { close(release) }) }
			t.Cleanup(allowEnd)
			var calls atomic.Int64
			var mu sync.Mutex
			prefixes := []string{}
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload M
				check(json.NewDecoder(r.Body).Decode(&payload))
				messages := workflowRecords(payload["messages"])
				prefix := regexp.MustCompile(`(?m)^(---------------[0-9a-f]{32}-)MESSAGE\r?$`).FindStringSubmatch(str(messages[0], "content"))
				if len(prefix) != 2 {
					t.Error("model did not receive the exact generated MESSAGE marker")
					writeJSON(w, 400, M{"error": "missing framing instruction"})
					return
				}
				mu.Lock()
				prefixes = append(prefixes, prefix[1])
				mu.Unlock()
				if payload["response_format"] != nil || payload["format"] != nil {
					t.Error("a JSON-only provider grammar prevents section framing")
				}
				if calls.Add(1) == 1 && retry {
					writeJSON(w, 400, M{"error": M{"message": "thinking is not supported"}})
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				write := func(delta string) {
					fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": delta}}}}))
					w.(http.Flusher).Flush()
				}
				// The protocol header itself is split across provider deltas.
				write(prefix[1] + "MESS")
				write("AGE\nГотов")
				write("о.")
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
				write("\n" + prefix[1] + "END\n")
				// Deliberately never send [DONE] or close the upstream stream.
				// A valid END must suffice to finish the domain response.
				<-r.Context().Done()
			}))
			t.Cleanup(model.Close)
			thinking := 0
			if retry {
				thinking = 1
			}
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-sections", "context_length": 32768, "thinking": thinking}}}, 200)
			row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Ответь одним словом: готово."}, 202).(map[string]any))
			frontend := httptest.NewServer(s)
			t.Cleanup(frontend.Close)
			req := must(http.NewRequestWithContext(ctx, "GET", frontend.URL+"/api/v1/chat/requests/"+str(row, "id")+"/live", nil))
			response := must(http.DefaultClient.Do(req))
			t.Cleanup(func() { response.Body.Close() })
			workDone := make(chan struct{})
			go func() { defer close(workDone); s.processChat(ctx) }()
			t.Cleanup(func() { allowEnd(); cancel(); <-workDone })
			scanner := bufio.NewScanner(response.Body)
			publicBeforeEnd := false
			for scanner.Scan() {
				if !strings.HasPrefix(scanner.Text(), "data: ") {
					continue
				}
				var update M
				check(json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &update))
				if strings.Contains(str(update, "partial_answer"), "---------------") {
					t.Fatal("protocol marker leaked into the conversation")
				}
				if partial := str(update, "partial_answer"); partial != "" && strings.HasPrefix("Готово.", partial) && update["status"] != "COMPLETED" {
					publicBeforeEnd = true
					allowEnd()
				}
				if update["status"] == "COMPLETED" {
					wantCalls := int64(1)
					if retry {
						wantCalls++
					}
					if !publicBeforeEnd || update["answer"] != "Готово." || calls.Load() != wantCalls {
						t.Fatal("direct reply did not stream in the first successful model call", publicBeforeEnd, update["answer"], calls.Load())
					}
					mu.Lock()
					if retry && (len(prefixes) != 2 || prefixes[0] == prefixes[1]) {
						t.Error("generation retry reused the previous stream ID")
					}
					mu.Unlock()
					return
				}
			}
			t.Fatal("no final reply after the model's END marker", scanner.Err())
		})
	}
}

func TestChatSectionsRetryMalformedOpeningOnce(t *testing.T) {
	for _, recover := range []bool{true, false} {
		t.Run(fmt.Sprint(recover), func(t *testing.T) {
			s := testServer(t)
			var calls atomic.Int64
			var prefixes []string
			var mu sync.Mutex
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body M
				check(json.NewDecoder(r.Body).Decode(&body))
				messages := workflowRecords(body["messages"])
				prefix := regexp.MustCompile(`(?m)^(---------------[0-9a-f]{32}-)MESSAGE$`).FindStringSubmatch(str(messages[0], "content"))
				if len(prefix) != 2 {
					t.Error("missing nonce")
					return
				}
				mu.Lock()
				prefixes = append(prefixes, prefix[1])
				mu.Unlock()
				text := "Проверю материалы."
				if calls.Add(1) > 1 && recover {
					text = prefix[1] + "MESSAGE\nГотово.\n" + prefix[1] + "END\n"
				}
				writeJSON(w, 200, M{"choices": []M{{"message": M{"content": text}, "finish_reason": "stop"}}})
			}))
			defer model.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-framing-retry"}}}, 200)
			policyJob(t, s, func(q *request) {
				answer, err := q.analysisValue(AnalysisRequest{Purpose: "chat_intent", Schema: "ChatIntent", chatSections: true, Prompt: chatIntentPrompt, Input: M{"user_request": "Ответь: готово."}})
				if recover && (err != nil || answer["answer"] != "Готово.") {
					t.Error("malformed opening was not recovered", err)
				}
				if !recover && err == nil {
					t.Error("unframed response accepted")
				}
			})
			if calls.Load() != 2 {
				t.Fatal("framing recovery must make exactly one retry", calls.Load())
			}
			mu.Lock()
			defer mu.Unlock()
			if prefixes[0] == prefixes[1] {
				t.Fatal("retry reused nonce")
			}
		})
	}
}
