package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDirectMessageAnalysisPreservesInputAndResumesDraft(t *testing.T) {
	s := testServer(t)
	body := strings.Repeat("Вымышленный каталог согласован. ", 900) + "Первое поручение: проверить каталог. Второе поручение: сохранить журнал."
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 200, M{"models": []any{}})
			return
		}
		var payload M
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			return
		}
		if !boolean(payload, "stream") {
			t.Error("analysis is not streamed")
		}
		messages := payload["messages"].([]any)
		var input M
		if err := json.Unmarshal([]byte(str(messages[1].(map[string]any), "content")), &input); err != nil {
			t.Error(err)
		}
		calls++
		if calls > 1 {
			if str(input, "generated_tail") != `{"summary":"Каталог согласован",` {
				t.Error("saved draft missing")
			}
			input = obj(input, "original_input")
		}
		if str(input, "body") != body || str(input, "current_datetime") != "2026-10-10T10:00:00Z" {
			t.Error("full message replaced by notes")
		}
		if calls == 2 {
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}
		segment, finish := `{"summary":"Каталог согласован",`, "length"
		if calls > 2 {
			segment, finish = `"thread_summary":"Каталог согласован"}`, "stop"
		}
		w.Header().Set("Content-Type", "text/event-stream")
		data, _ := json.Marshal(M{"choices": []M{{"delta": M{"content": segment}, "finish_reason": finish}}})
		fmt.Fprintf(w, "data: %s\n\n", data)
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL}}}, 200)
	scope := "11111111-1111-4111-8111-111111111111"
	payload := M{"subject": "Вымышленный каталог", "body": body, "current_datetime": "2026-10-10T10:00:00Z"}
	var firstErr error
	_, err := s.job(context.Background(), func(q *request) bool {
		_, firstErr = q.structuredAnalysis(scope, "message_analysis", "0", "Анализируй сообщение", "AnalysisResult", payload)
		return true
	})
	if err != nil || !modelTimedOut(firstErr) || calls != 2 {
		t.Fatalf("partial interruption not retained: calls=%d err=%v/%v", calls, err, firstErr)
	}
	payload["current_datetime"] = "2026-10-10T10:01:00Z"
	_, err = s.job(context.Background(), func(q *request) bool {
		answer, analysisErr := q.structuredAnalysis(scope, "message_analysis", "0", "Анализируй сообщение", "AnalysisResult", payload)
		if analysisErr != nil || str(answer, "summary") != "Каталог согласован" {
			t.Errorf("continuation failed: %v", analysisErr)
		}
		return true
	})
	if err != nil || calls != 3 {
		t.Fatalf("unexpected regeneration: %d %v", calls, err)
	}
	status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	runs := status["analysis_runs"].([]any)
	if len(runs) != 1 || runs[0].(map[string]any)["status"] != "completed" {
		t.Fatal("direct analysis progress not completed")
	}
}

func TestPairedAnalysisTimeoutDoesNotSummarizeMessages(t *testing.T) {
	s := testServer(t)
	body := strings.Repeat("Нейтральное описание проекта. ", 800)
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 200, M{"models": []any{}})
			return
		}
		var payload M
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			return
		}
		if !boolean(payload, "stream") {
			t.Error("pair is not streamed")
		}
		messages := payload["messages"].([]any)
		var input []M
		if err := json.Unmarshal([]byte(str(messages[1].(map[string]any), "content")), &input); err != nil {
			t.Error(err)
		}
		if len(input) != 2 || str(input[0], "body") != body || str(input[1], "body") != body {
			t.Error("pair lost source content")
		}
		calls++
		w.WriteHeader(http.StatusGatewayTimeout)
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": upstream.URL}}}, 200)
	_, err := s.job(context.Background(), func(q *request) bool {
		_, err := q.pairedAnalysis("22222222-2222-4222-8222-222222222222", "email_thread_match", "0", "Сопоставь письма", "EmailThreadMatch", []M{{"body": body}, {"body": body}})
		if !modelTimedOut(err) {
			t.Errorf("timeout not returned: %v", err)
		}
		return true
	})
	if err != nil || calls != 1 {
		t.Fatalf("unexpected pair fallback: %d %v", calls, err)
	}
}
