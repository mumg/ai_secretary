package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
)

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
