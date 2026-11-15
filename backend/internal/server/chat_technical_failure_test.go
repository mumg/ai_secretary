package server

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatHistoricalArtifactFailureHidesTechnicalDetails(t *testing.T) {
	s := testServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Создай учебную презентацию"}, 202).(map[string]any))
	detail := `Результат не соответствует условиям качества инструмента: /: 'not' failed. Фактическая диагностика: {"automatic_adjustments":[{"kind":"font_size","from":48,"to":47}],"context_ref":{"id":"synthetic-internal-reference"},"presentation":{"slides":[{"notes":"synthetic-private-layout"}]}}`
	answer := "Не удалось завершить подготовку результата: " + detail
	policyJob(t, s, func(q *request) {
		q.exec(`UPDATE chat_requests SET status='COMPLETED',answer=$2 WHERE id=$1`, row["id"], answer)
		q.exec(`UPDATE chat_request_live SET stage='failed',message=$2,partial_answer=$2 WHERE request_id=$1`, row["id"], answer)
		q.chatActivity(row["id"], "failure", "assistant", answer, M{})
		q.chatActivity(row["id"], "quoted", "user", answer, M{})
	})
	restarted := New(s.Pool, s.Config, s.Version)
	assertPublic := func(result M) {
		t.Helper()
		visible := string(workflowJSON(pick(result, "answer", "error", "partial_answer", "message", "live")))
		for _, message := range workflowRecords(result["messages"]) {
			if message["role"] == "assistant" {
				visible += str(message, "content")
			} else if message["content"] != answer {
				t.Error("user quotation was modified")
			}
		}
		for _, technical := range []string{"automatic_adjustments", "context_ref", "synthetic-private-layout", "'not' failed"} {
			if strings.Contains(visible, technical) {
				t.Errorf("chat API exposes technical failure detail %q", technical)
			}
		}
		if !strings.Contains(str(result, "answer"), "Не удалось") {
			t.Error("failure must remain visible as an understandable message")
		}
	}
	assertPublic(M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(row, "id"), nil, 200).(map[string]any)))
	listed := call(t, restarted, "GET", "/api/v1/chat/requests?session_id="+str(session, "id"), nil, 200)
	results := workflowRecords(listed)
	if len(results) != 1 {
		t.Fatal("missing historical turn", results)
	}
	for _, result := range results {
		assertPublic(result)
	}
	frontend := httptest.NewServer(restarted)
	defer frontend.Close()
	response, err := frontend.Client().Get(frontend.URL + "/api/v1/chat/requests/" + str(row, "id") + "/live")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var update M
	if err := json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(string(data), "data: "))), &update); err != nil {
		t.Fatal(err)
	}
	assertPublic(update)
	policyJob(t, restarted, func(q *request) {
		if str(q.get("chat_requests", row["id"]), "answer") != answer {
			t.Fatal("historical diagnostics were destructively rewritten")
		}
		if str(q.chatDialogue(row["id"])[0], "content") != answer {
			t.Fatal("internal dialogue lost diagnostic evidence")
		}
	})
}

func TestChatPublicFailurePreservesRequestedContent(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		for _, text := range []string{
			`{"automatic_adjustments":[],"context_ref":{"id":"example"}}`,
			"Пример ошибки: Не удалось завершить подготовку результата: /: 'not' failed",
			"Файл сохранён и показан в чате.",
		} {
			if got := q.chatPublicFailureText(text); got != text {
				t.Fatalf("requested content changed: %q", got)
			}
		}
	})
}
