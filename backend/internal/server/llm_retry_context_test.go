package server

import (
	"strings"
	"testing"
)

func TestRetryContextShrinksHistoryButKeepsCurrentMessage(t *testing.T) {
	message := "Пожалуйста, проверьте новый документ и пришлите ответ."
	payload := M{
		"body":                    message,
		"previous_thread_summary": strings.Repeat("Согласовали исходные требования. ", 35),
		"previous_events_in_thread": []M{
			{"subject": "Тестовый вопрос", "semantic_summary": strings.Repeat("Обсудили требования. ", 30)},
			{"subject": "Предыдущее обсуждение", "semantic_summary": strings.Repeat("Сверили данные. ", 30)},
			{"subject": "Начало переписки", "semantic_summary": strings.Repeat("Начали работу. ", 30)},
		},
		"active_tasks_in_thread": []M{{"id": "task-1", "title": "Проверить документ", "status": "NEW", "description": strings.Repeat("Описание работы. ", 60), "evidence": strings.Repeat("Подтверждение. ", 40)}},
	}
	before, after := reduceRetryHistoricalContext(payload)
	if after > before*3/4 {
		t.Fatalf("history was not reduced by 25%%: before=%d after=%d", before, after)
	}
	if str(payload, "body") != message {
		t.Fatal("current instruction was shortened")
	}
	if rows := payload["previous_events_in_thread"].([]M); len(rows) == 0 || str(rows[0], "subject") != "Тестовый вопрос" {
		t.Fatal("most recent context was lost")
	}
	if tasks := payload["active_tasks_in_thread"].([]M); str(tasks[0], "id") != "task-1" || str(tasks[0], "title") != "Проверить документ" {
		t.Fatal("active task identity was lost")
	}
}

func TestRetryContextIsOnlyUsedAfterModelTimeout(t *testing.T) {
	for _, tc := range []struct {
		attempts int
		error    string
		want     bool
	}{
		{1, "Модель вернула HTTP 504; будет повторено", false},
		{2, "Модель вернула HTTP 504; будет повторено", true},
		{2, "Превышено время ожидания ответа модели; будет повторено", true},
		{2, "Модель вернула HTTP 400; будет повторено", false},
	} {
		got := retryAfterModelTimeout(M{"analysis_attempts": tc.attempts, "analysis_error": tc.error})
		if got != tc.want {
			t.Fatalf("attempts=%d error=%q: got %t, want %t", tc.attempts, tc.error, got, tc.want)
		}
	}
}
