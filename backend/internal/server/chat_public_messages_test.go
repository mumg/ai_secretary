package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

func TestChatPublicMessagesSurviveRoutingRetriesAndLaterFailure(t *testing.T) {
	s := testServer(t)
	var attempts atomic.Int64
	wanted := []string{"Проверяю актуальный каталог.", "Составляю список возможностей.", "Повторно проверяю доступные подключения."}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		messages := workflowRecords(body["messages"])
		prefix := regexp.MustCompile(`(?m)^(---------------[0-9a-f]{32}-)MESSAGE$`).FindStringSubmatch(str(messages[0], "content"))
		if len(prefix) != 2 {
			t.Error("missing unique framing instruction")
			w.WriteHeader(400)
			return
		}
		current := []string{wanted[2]}
		if attempts.Add(1) == 1 {
			current = wanted[:2]
		}
		content := prefix[1] + "INTENT\n" + `{"category":"tools","continuation_request_id":null}` + "\n"
		for _, text := range current {
			content += prefix[1] + "MESSAGE\n" + text + "\n"
		}
		content += prefix[1] + "END\n"
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": content}}}}))
	}))
	t.Cleanup(model.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-public-sections", "context_length": 32768}}}, 200)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Перечисли установленные учебные плагины."}, 202).(map[string]any))
	for attempt := 0; attempt < 2; attempt++ {
		policyJob(t, s, func(q *request) {
			q.workflowRun = M{"id": newID(), "mode": "live", "object_type": "chat", "object_id": row["id"]}
			live := &chatLiveWriter{server: s, ctx: q.Context, id: row["id"]}
			result := q.chatManageWorkflow(row, live.publish)
			live.flush()
			if !boolean(result, "tool_agent") {
				t.Fatal("did not continue to tools")
			}
		})
	}
	// The following model call fails. Public messages must remain readable even
	// when provisional answer storage is cleared and the client reconnects.
	policyJob(t, s, func(q *request) {
		(&chatLiveWriter{server: s, ctx: q.Context, id: row["id"]}).publish(chatUpdate{Stage: "failed", Message: "Ошибка учебной модели"})
		q.exec(`UPDATE chat_requests SET status='FAILED',error='Ошибка учебной модели' WHERE id=$1`, row["id"])
	})
	result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(row, "id"), nil, 200).(map[string]any))
	actual := []string{}
	for _, message := range workflowRecords(result["messages"]) {
		if message["role"] == "assistant" {
			actual = append(actual, str(message, "content"))
		}
	}
	if strings.Join(actual, "\n") != strings.Join(wanted, "\n") {
		t.Fatalf("MESSAGE sections disappeared or were combined across retries: got %q; want %q", actual, wanted)
	}
	if str(obj(result, "live"), "partial_answer") != "" {
		t.Fatal("completed sections were duplicated in the provisional answer")
	}
}
