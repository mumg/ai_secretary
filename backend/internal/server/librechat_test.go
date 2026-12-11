package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLibreChatUsesSecretaryTurnsAndPreviews(t *testing.T) {
	s, plugin, _, _ := previewFixture(t)
	message := newID()
	payload := M{"conversationId": "new", "messageId": message, "text": "Покажи демонстрационный слайд"}
	const submit = "/librechat/api/agents/chat/agents"
	generation := M(call(t, s, "POST", submit, payload, 200).(map[string]any))
	if got := M(call(t, s, "POST", submit, payload, 200).(map[string]any)); str(got, "conversationId") != str(generation, "conversationId") {
		t.Fatal("Retry created another topic")
	}
	conversation := str(generation, "conversationId")
	var row M
	policyJob(t, s, func(q *request) { row = q.libreChatLatest(conversation) })
	if str(row, "query") != payload["text"] {
		t.Fatal("Missing Secretary request")
	}
	run := previewRun(t, s, row, str(plugin, "id")+":preview", previewSpec())
	step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
	if step["run_id"] != run {
		t.Fatalf("Unexpected renderer run: %v", step["run_id"])
	}
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", previewBody(step), 200)
	call(t, s, "POST", "/librechat/api/agents/chat/abort", pick(generation, "streamId", "generationCreatedAt"), 200)
	policyJob(t, s, func(q *request) {
		if got := q.chatWorkState(q.libreChatLatest(conversation)); got != "cancelled" {
			t.Fatalf("Stop state: %s", got)
		}
	})
	messages := call(t, s, "GET", "/librechat/api/messages/"+conversation, nil, 200)
	body, err := json.Marshal(messages)
	if err != nil || !strings.Contains(string(body), "/pages/second") || strings.Contains(string(body), "Открыть диалог в AI Секретаре") {
		t.Fatalf("Unexpected transcript: %s", body)
	}
	var pages []M
	policyJob(t, s, func(q *request) { pages = workflowRecords(q.libreChatStatus(q.libreChatLatest(conversation))["pages"]) })
	if len(pages) != 2 {
		t.Fatalf("Expected two rendered pages, got %d", len(pages))
	}
	for _, prefix := range []string{"", libreChatPath} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, prefix+str(pages[1], "url"), nil))
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), previewPNG("Второй слайд")) {
			t.Fatalf("Preview response for %q: %d %v", prefix, w.Code, w.Header())
		}
	}
	call(t, s, "DELETE", "/api/v1/chat/sessions/"+conversation, nil, 204)
	call(t, s, "GET", "/librechat/api/convos/"+conversation, nil, 404)
}
