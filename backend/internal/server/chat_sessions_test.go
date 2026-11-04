package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatSessionsKeepContextAndIsolateConversations(t *testing.T) {
	s := testServer(t)
	envelopes := []M{}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		json.NewDecoder(r.Body).Decode(&body)
		messages := body["messages"].([]any)
		last := M(messages[len(messages)-1].(map[string]any))
		var envelope M
		if json.Unmarshal([]byte(str(last, "content")), &envelope) != nil {
			t.Error("missing conversation envelope")
		}
		if envelope["classification_only"] == true {
			writeJSON(w, 200, M{"message": M{"content": `{"category":"search"}`}, "done": true, "done_reason": "stop"})
			return
		}
		if envelope["workflow_inventory"] != nil {
			writeJSON(w, 200, M{"message": M{"content": `{"operation":"none","workflow_id":"","name":"","request":"","questions":[]}`}, "done": true, "done_reason": "stop"})
			return
		}
		if _, selecting := envelope["candidates"]; selecting {
			writeJSON(w, 200, M{"message": M{"content": `{"reference_ids":[],"search_queries":[]}`}, "done": true, "done_reason": "stop"})
			return
		}
		envelopes = append(envelopes, envelope)
		writeJSON(w, 200, M{"message": M{"content": "Sample answer for " + str(envelope, "query")}, "done": true, "done_reason": "stop"})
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
		t.Fatalf("model calls: %v", envelopes)
	}
	for _, envelope := range envelopes {
		raw, _ := json.Marshal(envelope["history"])
		if strings.Contains(string(raw), "Forged context") {
			t.Fatal("client could inject saved conversation history")
		}
		if str(envelope, "query") == "Please clarify it" {
			if !strings.Contains(string(raw), "Sample plan") || !strings.Contains(string(raw), "Sample answer") {
				t.Fatal("follow-up lost saved context", envelope)
			}
		} else if len(envelope["history"].([]any)) != 0 {
			t.Fatal("another conversation leaked into first turn", envelope)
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
