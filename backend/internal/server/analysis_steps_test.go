package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMessageAnalysisFunnelResumesSavedPartsAfterGatewayTimeout(t *testing.T) {
	s := testServer(t)
	body := strings.Repeat("Вымышленный каталог согласован. ", 450)
	noteCalls, resultCalls := 0, 0
	var received strings.Builder
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 200, M{"models": []any{}})
			return
		}
		var payload M
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		messages := payload["messages"].([]any)
		if strings.Contains(str(messages[0].(map[string]any), "content"), "Объедини тезисы фрагмента") {
			writeJSON(w, 200, M{"message": M{"content": "Краткие тезисы вымышленного каталога"}})
			return
		}
		input := M{}
		if err := json.Unmarshal([]byte(str(messages[1].(map[string]any), "content")), &input); err != nil {
			t.Error(err)
		}
		if payload["format"] == nil {
			noteCalls++
			received.WriteString(str(input, "text"))
			writeJSON(w, 200, M{"message": M{"content": str(input, "text")}})
			return
		}
		resultCalls++
		if resultCalls <= 3 {
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}
		writeJSON(w, 200, M{"message": M{"content": `{"summary":"Каталог согласован","thread_summary":"Каталог согласован"}`}})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": upstream.URL}}}, 200)
	scope := "11111111-1111-4111-8111-111111111111"
	payload := M{"subject": "Вымышленный каталог", "body": body}
	var firstErr error
	_, err := s.job(context.Background(), func(q *request) bool {
		_, firstErr = q.structuredAnalysis(scope, "message_analysis", "0", "Анализируй сообщение", "AnalysisResult", payload)
		return true
	})
	if err != nil || !modelTimedOut(firstErr) || received.String() != body {
		t.Fatalf("first attempt did not save every part: job=%v analysis=%v coverage=%t", err, firstErr, received.String() == body)
	}
	savedNotes := noteCalls
	_, err = s.job(context.Background(), func(q *request) bool {
		result, analysisErr := q.structuredAnalysis(scope, "message_analysis", "0", "Анализируй сообщение", "AnalysisResult", payload)
		if analysisErr != nil || str(result, "summary") != "Каталог согласован" {
			t.Errorf("analysis did not resume: result=%v error=%v", result, analysisErr)
		}
		return true
	})
	if err != nil || noteCalls != savedNotes || resultCalls != 4 {
		t.Fatalf("saved nodes were repeated: job=%v notes=%d/%d results=%d", err, noteCalls, savedNotes, resultCalls)
	}
	status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	runs := status["analysis_runs"].([]any)
	if len(runs) != 1 || runs[0].(map[string]any)["status"] != "completed" {
		t.Fatalf("funnel progress is absent from status: %v", runs)
	}
}

func TestGeneralAnalysisMergeRecursesAfterTimeout(t *testing.T) {
	s := testServer(t)
	var timedOut, completed int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		messages := payload["messages"].([]any)
		var input M
		if err := json.Unmarshal([]byte(str(messages[1].(map[string]any), "content")), &input); err != nil {
			t.Error(err)
		}
		if len([]rune(str(input, "text"))) > 500 {
			timedOut++
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}
		completed++
		writeJSON(w, 200, M{"message": M{"content": "Краткий тезис вымышленного проекта"}})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": upstream.URL}}}, 200)
	scope := "22222222-2222-4222-8222-222222222222"
	var result string
	_, err := s.job(context.Background(), func(q *request) bool {
		var mergeErr error
		result, mergeErr = q.mergeAnalysisNotes(scope, "message_analysis", "body", strings.Repeat("Тезис вымышленного проекта. ", 180), 1800)
		if mergeErr != nil {
			t.Error(mergeErr)
		}
		return true
	})
	if err != nil || timedOut == 0 || completed == 0 || len([]rune(result)) > 1800 {
		t.Fatalf("recursive merge failed: job=%v timeouts=%d completed=%d length=%d", err, timedOut, completed, len([]rune(result)))
	}
}
