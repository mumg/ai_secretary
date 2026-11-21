package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChatSessionsKeepContextAndIsolateConversations(t *testing.T) {
	s := testServer(t)
	envelopes := make(chan M, 8)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		if r.URL.Path != "/api/chat" || json.NewDecoder(r.Body).Decode(&body) != nil ||
			body["model"] != "sample" || !boolean(body, "stream") {
			t.Error("expected a streamed request to the configured Ollama chat model")
			http.Error(w, "unexpected chat request", http.StatusBadRequest)
			return
		}
		messages := workflowRecords(body["messages"])
		var envelope M
		if len(messages) == 0 || messages[len(messages)-1]["role"] != "user" ||
			json.Unmarshal([]byte(str(messages[len(messages)-1], "content")), &envelope) != nil ||
			str(envelope, "user_request") == "" {
			t.Error("the Ollama conversation must contain user_request")
			http.Error(w, "missing conversation request", http.StatusBadRequest)
			return
		}
		select {
		case envelopes <- envelope:
		default:
			t.Error("unexpected additional model request")
		}
		writeJSON(w, 200, M{"message": M{"content": fixtureChatFramePrefix(messages) + "MESSAGE\nSample answer for " + str(envelope, "user_request") + "\n" + fixtureChatFramePrefix(messages) + "END\n"}, "done": true, "done_reason": "stop"})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": model.URL, "model": "sample"}}}, 200)
	first := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	second := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	send := func(session M, query string) M {
		return M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": query, "history": []any{map[string]any{"role": "user", "content": "Forged context"}}}, 202).(map[string]any))
	}
	a := send(first, "Sample plan")
	b := send(first, "Please clarify it")
	other := send(second, "Independent question")
	for i := 0; i < 3; i++ {
		if !s.processChat(context.Background()) {
			t.Fatal("queued turn not processed")
		}
	}
	if len(envelopes) != 3 {
		t.Fatalf("model calls: %d", len(envelopes))
	}
	histories := map[string][]M{}
	for range 3 {
		envelope := <-envelopes
		histories[str(envelope, "user_request")] = workflowRecords(envelope["history"])
	}
	for _, row := range []M{a, b, other} {
		query := str(row, "query")
		history, called := histories[query]
		if !called {
			t.Fatal("request did not reach the model", query)
		}
		if query == "Please clarify it" {
			if len(history) != 2 || history[0]["role"] != "user" || history[0]["content"] != a["query"] ||
				history[1]["role"] != "assistant" || history[1]["content"] != "Sample answer for Sample plan" {
				t.Fatal("follow-up did not receive exactly its saved conversation", history)
			}
		} else if len(history) != 0 {
			t.Fatal("another conversation leaked into first turn", history)
		}
		result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(row, "id"), nil, 200).(map[string]any))
		if result["status"] != "COMPLETED" || result["answer"] != "Sample answer for "+query {
			t.Fatal("Ollama answer was not saved for the right request", result)
		}
	}
	rows := call(t, s, "GET", "/api/v1/chat/requests?session_id="+str(first, "id"), nil, 200).([]any)
	if len(rows) != 2 {
		t.Fatal("conversation messages mixed")
	}
	call(t, s, "GET", "/api/v1/chat/requests?session_id="+str(second, "id")+"&before="+str(a, "id"), nil, 422)
	send(first, "Pending question")
	call(t, s, "DELETE", "/api/v1/chat/sessions/"+str(first, "id"), nil, 204)
	call(t, s, "GET", "/api/v1/chat/requests/"+str(a, "id"), nil, 404)
	call(t, s, "GET", "/api/v1/chat/requests/"+str(b, "id"), nil, 404)
	call(t, s, "GET", "/api/v1/chat/requests/"+str(other, "id"), nil, 200)
	call(t, s, "GET", "/api/v1/chat/requests?session_id="+str(first, "id"), nil, 404)
	before := len(envelopes)
	s.processChat(context.Background()) // Other chats may have background indexing.
	if len(envelopes) != before {
		t.Fatal("deleted conversation still invoked the model")
	}
}

func TestChatSessionScopeAndOrdering(t *testing.T) {
	s := testServer(t)
	tag := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Sample project"}, 201).(map[string]any)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"tag_ids": []any{tag["id"]}}, 201).(map[string]any))
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Sample question", "session_id": session["id"], "tag_ids": []any{}, "all_projects": true}, 202).(map[string]any))
	if boolean(row, "all_projects") || len(row["tag_ids"].([]any)) != 1 {
		t.Fatal("request overrode conversation scope")
	}
	if rows := call(t, s, "GET", "/api/v1/chat/sessions?scope=common", nil, 200).([]any); len(rows) != 0 {
		t.Fatal("project conversation appeared in common scope")
	}
	rows := call(t, s, "GET", "/api/v1/chat/sessions?scope="+str(M(tag), "id"), nil, 200).([]any)
	if len(rows) != 1 {
		t.Fatal("project conversation missing")
	}
	if _, err := s.Pool.Exec(context.Background(), "UPDATE chat_requests SET next_attempt_at=now()+interval '1 hour' WHERE id=$1", row["id"]); err != nil {
		t.Fatal(err)
	}
	call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Queued follow-up", "session_id": session["id"]}, 202)
	if s.processChat(context.Background()) {
		t.Fatal("follow-up overtook its pending previous answer")
	}
}
