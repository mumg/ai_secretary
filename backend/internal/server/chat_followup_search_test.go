package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatAsksRAGForMissingEvidence(t *testing.T) {
	s := testServer(t)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	ragJob(t, s, func(q *request) {
		q.ragPutDocument("file", "synthetic-orion-plan", "", "", "План ОРИОН", "Код ОРИОН: крайний срок — 5 мая.", M{})
	})
	if !s.processRAG(context.Background()) {
		t.Fatal("synthetic document was not indexed")
	}
	selectionCalls := 0
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		messages := payload["messages"].([]any)
		var input M
		if err := json.Unmarshal([]byte(str(M(messages[len(messages)-1].(map[string]any)), "content")), &input); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		answer := ""
		if candidates, ok := input["candidates"].([]any); ok {
			selectionCalls++
			if len(candidates) == 0 {
				answer = `{"reference_ids":[],"search_queries":["ОРИОН срок"]}`
			} else {
				if len(input["searched_queries"].([]any)) != 2 {
					t.Error("follow-up query history was not supplied")
				}
				id := str(M(candidates[0].(map[string]any)), "reference_id")
				answer = string(must(json.Marshal(M{"reference_ids": []string{id}, "search_queries": []string{}})))
			}
		} else if records, ok := input["records"].([]any); ok {
			if len(records) != 1 || !strings.Contains(str(M(records[0].(map[string]any)), "body"), "5 мая") {
				t.Error("follow-up evidence was not passed to the answer model")
			}
			answer = "Крайний срок — 5 мая [E1]."
		} else {
			t.Error("unexpected model input")
		}
		writeJSON(w, 200, M{"message": M{"content": answer}, "done": true, "done_reason": "stop"})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": model.URL, "model": "synthetic-model", "context_length": 8192}}}, 200)
	var result M
	ragJob(t, s, func(q *request) {
		result = q.archiveAnswer(M{"query": "Когда завершится работа?", "tag_ids": []string{}}, nil)
	})
	if selectionCalls != 2 || !strings.Contains(str(result, "answer"), "5 мая") {
		t.Fatalf("follow-up search did not answer: selections=%d result=%v", selectionCalls, result)
	}
	refs := result["references"].([]M)
	if len(refs) != 1 || str(refs[0], "title") != "План ОРИОН" {
		t.Fatalf("follow-up source was not cited: %v", refs)
	}
}
