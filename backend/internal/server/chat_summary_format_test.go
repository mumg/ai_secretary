package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

const syntheticFlatChatSummary = "Демо-чат координирует поддержку. (1) Каталог: Временную позицию DEMO-42 попросили убрать; срок не согласован. (2) Ошибки стенда: Получены ошибки 503; стенд восстановлен, причина ещё уточняется. (3) Маршруты: Для выгрузки запрошена дата отправки."

func TestChatSummaryPresentationDoesNotReinterpretText(t *testing.T) {
	got := formatChatSummary(syntheticFlatChatSummary)
	for _, part := range []string{"Демо-чат координирует поддержку.", "### Каталог\n\nВременную позицию DEMO-42 попросили убрать; срок не согласован.", "### Ошибки стенда\n\nПолучены ошибки 503; стенд восстановлен, причина ещё уточняется.", "### Маршруты\n\nДля выгрузки запрошена дата отправки."} {
		if !strings.Contains(got, part) {
			t.Fatalf("section or source text lost: %q", part)
		}
	}
	for _, unchanged := range []string{
		"## Кратко\n\nПроверка.\n\n### Каталог\n\n- DEMO-42\n- Срок не согласован.",
		"Коды (1) Вариант: один, (3) Вариант: три.",
		"Адреса (1) https://one.example.test (2) https://two.example.test",
		"Время (1) 10:30 (2) 11:20",
		"Один факт: (1) Каталог: позиция добавлена.",
	} {
		if formatChatSummary(unchanged) != unchanged {
			t.Errorf("unstructured or existing Markdown changed: %q", unchanged)
		}
	}
}

func syntheticSummaryThread(t *testing.T, s *Server) string {
	t.Helper()
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_mts_summary", "label": "Демо-чат", "source_type": "imap", "enabled": false}, 201)
	id := ""
	policyJob(t, s, func(q *request) {
		for i, body := range []string{"В демо-каталоге попросили убрать временную позицию DEMO-42; срок не согласован.", "На тестовом стенде получены ошибки 503. Стенд восстановлен; причина ещё уточняется.", "Для выгрузки маршрутов запрошена дата отправки. Ответа пока нет."} {
			e := q.createEvent(M{"source_id": "synthetic_mts_summary", "source_type": "plugin", "event_type": "message", "external_id": string(rune('a' + i)), "thread_external_id": "demo-support", "subject": "Демо-поддержка", "body": body, "occurred_at": time.Now().Add(time.Duration(i-10) * time.Minute), "content_hash": ragDigest(body)})
			q.rebuildThread(e, M{})
		}
		id = str(q.one("SELECT id FROM conversation_threads WHERE source_id='synthetic_mts_summary'"), "id")
	})
	return id
}

func TestLegacyChatSummaryHasStructuredPresentationWithoutReanalysis(t *testing.T) {
	s := testServer(t)
	id := syntheticSummaryThread(t, s)
	policySQL(t, s, "UPDATE conversation_threads SET summary=$2,topic_summary_status='READY',topic_summary_version=$3 WHERE id=$1", id, syntheticFlatChatSummary, chatSummaryRevision+"synthetic")
	got := M(call(t, s, "GET", "/api/v1/threads/"+id, nil, 200).(map[string]any))
	if str(got, "summary") != formatChatSummary(syntheticFlatChatSummary) {
		t.Fatal("saved flat chat summary was not presented as sections")
	}
	policyJob(t, s, func(q *request) {
		if q.get("conversation_threads", id)["summary"] != syntheticFlatChatSummary {
			t.Fatal("read rewrote the original summary")
		}
		if num(q.one("SELECT count(*) AS n FROM tasks"), "n") != 0 {
			t.Fatal("presentation created tasks")
		}
	})
}

func TestChatSummaryMarkdownSurvivesGenerationAndRead(t *testing.T) {
	s := testServer(t)
	id := syntheticSummaryThread(t, s)
	summary := "Короткий итог демо-переписки.\n\n## Каталог\n\n- Убрать DEMO-42; срок не согласован.\n\n## Ошибки стенда\n\n- Ошибки 503; причина уточняется.\n\n## Открытые вопросы\n\n- Какая дата отправки маршрутов?"
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		prompt := str(workflowRecords(body["messages"])[0], "content")
		if !strings.Contains(prompt, "Markdown") || !strings.Contains(prompt, "заголовками") {
			t.Error("model was not instructed to structure the summary")
		}
		writeJSON(w, 200, M{"message": M{"content": string(workflowJSON(M{"summary": summary, "tasks": []M{}}))}, "done": true})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": model.URL, "model": "synthetic-markdown-summary"}}}, 200)
	if !s.processThreadTopics(t.Context()) {
		t.Fatal("chat summary was not processed")
	}
	policyJob(t, s, func(q *request) {
		if q.get("conversation_threads", id)["summary"] != summary {
			t.Fatal("Markdown was flattened during storage")
		}
	})
	got := M(call(t, s, "GET", "/api/v1/threads/"+id, nil, 200).(map[string]any))
	if str(got, "summary") != summary || !regexp.MustCompile(`(?m)^- `).MatchString(str(got, "summary")) {
		t.Fatal("HTTP detail lost Markdown structure")
	}
}
