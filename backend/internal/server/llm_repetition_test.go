package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLLMRepetitionGuard(t *testing.T) {
	if !repeatingLLMOutput(strings.Repeat(strings.Repeat("Repeated synthetic phrase. ", 24), 8)) {
		t.Fatal("long generation loop was not stopped")
	}
	if repeatingLLMOutput(strings.Repeat(" ", 8192)) {
		t.Fatal("whitespace is not a semantic generation loop")
	}
	var list strings.Builder
	for i := 0; i < 100; i++ {
		list.WriteString(strings.Repeat("Common table column ", 10))
		list.WriteString(strings.Repeat("x", i))
		list.WriteString("\n")
	}
	if repeatingLLMOutput(list.String()) {
		t.Fatal("distinct table rows were mistaken for a loop")
	}
}

func TestLLMRepetitiveStreamStopsBeforeSuccess(t *testing.T) {
	s := testServer(t)
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/x-ndjson")
		for i := 0; i < 12; i++ {
			json.NewEncoder(w).Encode(M{"message": M{"content": strings.Repeat("Synthetic repeated paragraph. ", 24)}, "done": false})
			w.(http.Flusher).Flush()
		}
		json.NewEncoder(w).Encode(M{"message": M{"content": ""}, "done": true})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL}}}, 200)
	var emitted string
	_, err := s.job(context.Background(), func(q *request) bool {
		must(q.llm("Generate", "Synthetic input", "", func(chunk string) { emitted += chunk }))
		return true
	})
	var failure *llmFailure
	if !errors.As(err, &failure) || !failure.terminal || !strings.Contains(failure.message, "зациклилась") || calls != 1 || emitted != "" {
		t.Fatal("repeated generation was accepted or retried", calls, err, len(emitted))
	}
}
