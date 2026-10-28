package server

import (
	"context"
	"strings"
	"testing"
)

func TestDynamicChatProgressShowsConcreteToolDetails(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"server": M{"timezone": "Europe/Moscow"}}}, 200)
	policyJob(t, s, func(q *request) {
		text := q.chatToolProgress(M{"name": "Проверка календарей"}, M{"emails": []string{"first@example.test", "second@example.test"}, "start": "2026-10-30T06:00:00Z", "end": "2026-10-30T15:00:00Z", "availability_id": "do-not-display-this-id"}, nil)
		for _, detail := range []string{"Проверка календарей", "Участников: 2", "30.10 09:00", "30.10 18:00", "Europe/Moscow"} {
			if !strings.Contains(text, detail) {
				t.Error("missing concrete progress detail", detail, text)
			}
		}
		if strings.Contains(text, "do-not-display") || strings.Contains(text, "@") {
			t.Fatal("technical identifiers or unnecessary addresses leaked into progress", text)
		}
		filter := q.chatToolProgress(M{"name": "Поиск окон"}, M{"duration_minutes": 60, "statuses": []string{"free", "tentative"}}, nil)
		if !strings.Contains(filter, "60 мин") || !strings.Contains(filter, "free | tentative") {
			t.Fatal("duration and status filter hidden", filter)
		}
		result := q.chatResultProgress(M{"name": "Поиск окон"}, M{"slots": []M{{"status": "tentative"}}, "complete": false}, "COMPLETED")
		if !strings.Contains(result, "Окон: 1") || !strings.Contains(result, "неполные") {
			t.Fatal("result count or incompleteness is hidden", result)
		}
	})
	for _, tc := range []struct{ input, want string }{
		{`{"current_step":"Проверить календари",`, "Проверить календари"},
		{`{"arguments":{"summary":"Nested source text"},"summary":"Ищу окна на час",`, "Ищу окна на час"},
		{`{"arguments":{"summary":"Nested source text"},`, ""},
		{`{"summary":"Незавершённая строка`, ""},
	} {
		if value := chatPublicDecisionProgress(tc.input); value != tc.want {
			t.Fatal("public progress parser leaked nested or incomplete data", tc.input, value)
		}
	}
}

func TestDynamicChatLiveDetailsSurviveWriterRestart(t *testing.T) {
	s := testServer(t)
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Синтетическая проверка прогресса"}, 202).(map[string]any))
	first := &chatLiveWriter{server: s, ctx: context.Background(), id: row["id"]}
	first.publish(chatUpdate{Stage: "tool_execution", Message: "Ищу контакт: Вымышленный Участник"})
	first.publish(chatUpdate{Stage: "tool_result", Message: "Найдено две записи"})
	second := &chatLiveWriter{server: s, ctx: context.Background(), id: row["id"]}
	second.publish(chatUpdate{Stage: "completion_verification", Message: "Сверяю найденные записи с поручением"})
	second.publish(chatUpdate{Stage: "completion_verification", Message: "Сверяю два адреса с поручением"})
	second.flush()
	policyJob(t, s, func(q *request) {
		live := q.one(`SELECT steps,message FROM chat_request_live WHERE request_id=$1`, row["id"])
		steps := workflowRecords(live["steps"])
		if len(steps) != 3 || steps[0]["message"] != "Ищу контакт: Вымышленный Участник" || steps[2]["message"] != "Сверяю два адреса с поручением" || live["message"] != steps[2]["message"] {
			t.Fatal("progress history was reset or replaced by stale same-stage text", live)
		}
	})
}
