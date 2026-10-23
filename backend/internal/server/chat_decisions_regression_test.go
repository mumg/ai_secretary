//go:build regression

package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestReportedChatUsesFullSelectedMeetingDecision(t *testing.T) {
	var scenario struct {
		ID               string `json:"id"`
		ReportedBehavior string `json:"reported_behavior"`
		ExpectedBehavior string `json:"expected_behavior"`
		Question         string `json:"question"`
		ExpectedFact     string `json:"expected_fact"`
	}
	data, err := os.ReadFile("../../../regression/cases/chat-selected-meeting-decisions.json")
	if err != nil || json.Unmarshal(data, &scenario) != nil || scenario.ID == "" || scenario.ReportedBehavior == "" || scenario.ExpectedBehavior == "" || scenario.Question == "" || scenario.ExpectedFact == "" {
		t.Fatal("incomplete anonymized chat regression case", err)
	}
	s := testServer(t)
	selectionShortened := false
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		if json.NewDecoder(r.Body).Decode(&payload) != nil {
			t.Error("invalid model request")
			w.WriteHeader(400)
			return
		}
		messages := payload["messages"].([]any)
		var input M
		if json.Unmarshal([]byte(str(M(messages[len(messages)-1].(map[string]any)), "content")), &input) != nil {
			t.Error("invalid model input")
			w.WriteHeader(400)
			return
		}
		answer := "Конкретное решение не найдено."
		if candidates, ok := input["candidates"].([]any); ok {
			answer = `{"reference_ids":[]}`
			for _, raw := range candidates {
				candidate := M(raw.(map[string]any))
				if strings.HasPrefix(str(candidate, "body"), "ЦЕЛЕВОЙ ПРОТОКОЛ: ") {
					selectionShortened = !strings.Contains(str(candidate, "body"), scenario.ExpectedFact)
					answer = string(must(json.Marshal(M{"reference_ids": []string{str(candidate, "reference_id")}})))
					break
				}
			}
		} else if records, ok := input["records"].([]any); ok {
			for _, raw := range records {
				record := M(raw.(map[string]any))
				if strings.Contains(str(record, "body"), scenario.ExpectedFact) {
					answer = scenario.ExpectedFact + " [" + str(record, "reference_id") + "]"
				}
			}
		}
		writeJSON(w, 200, M{"message": M{"content": answer}, "done": true, "done_reason": "stop"})
	}))
	defer model.Close()
	// The token budget must shorten all candidates but keep one selected record whole.
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": model.URL, "model": "synthetic-model", "context_length": 4096}}}, 200)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	for i := 0; i < 7; i++ {
		memoryFixture(t, s, "Обсуждение варианта испытательного стенда", strings.Repeat("Вариант стенда требует дополнительного обсуждения. ", 23), "ACTIVE", nil, nil)
	}
	memoryFixture(t, s, "Решение тестового комитета", "ЦЕЛЕВОЙ ПРОТОКОЛ: "+strings.Repeat("Участники обсудили варианты испытательного стенда. ", 22)+scenario.ExpectedFact, "ACTIVE", nil, nil)
	var result M
	ragJob(t, s, func(q *request) {
		result = q.archiveAnswer(M{"query": scenario.Question, "tag_ids": []string{}}, nil)
	})
	if !selectionShortened {
		t.Fatal("selection input did not exercise shortened candidates")
	}
	if !strings.Contains(str(result, "answer"), scenario.ExpectedFact) {
		t.Fatalf("selected evidence lost before answer: %q", str(result, "answer"))
	}
	if len(result["references"].([]M)) != 1 {
		t.Fatal("decision was not linked to its source")
	}
}
