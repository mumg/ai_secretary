package server

import (
	"context"
	"testing"
	"time"
)

func terminologyTestMessage(q *request, id, kind, body string, extra M) M {
	values := M{"source_id": "synthetic_terms", "source_type": "exchange", "external_id": id, "thread_external_id": "synthetic-topic", "event_type": kind, "direction": "INCOMING", "subject": "Нейтральное обсуждение", "body": body, "content_hash": id, "occurred_at": time.Now().UTC()}
	for k, v := range extra {
		values[k] = v
	}
	return q.createEvent(values)
}

func TestTerminologyCorrespondenceDoesNotPopulateDictionary(t *testing.T) {
	s := testServer(t)
	ragJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "synthetic_terms", "label": "Synthetic correspondence", "source_type": "exchange", "enabled": true})
		terminologyTestMessage(q, "original-mail", "email", "Используем ZephyrDB и EP.", nil)
		terminologyTestMessage(q, "original-chat", "message", "Проверим CobaltDB.", nil)
	})
	if s.processTerminologyMessages(context.Background()) {
		t.Fatal("automatic dictionary worker still active")
	}
	items := call(t, s, "GET", "/api/v1/terminology/terms", nil, 200).(map[string]any)["items"].([]any)
	if len(items) != 0 {
		t.Fatal("correspondence populated dictionary")
	}
}

func TestTerminologyMessageCandidatesProtectNonVocabulary(t *testing.T) {
	terms := terminologyMessageCandidates("Обновление ZephyrDB", "Проверим API, Cobalt и МТСЛинк.\nhttps://SECRET-URL.example.test\nCONTACT-NAME@example.test\n`SECRET_CODE`\n```\nFENCED_CODE\n```\n> QUOTED_CODE\n--\nSIGNATURE_CODE")
	for _, name := range []string{"ZephyrDB", "API", "Cobalt", "МТСЛинк"} {
		if _, ok := terms[name]; !ok {
			t.Fatalf("missing technical name %s", name)
		}
	}
	if len(terms) != 4 {
		t.Fatalf("protected text became terminology: %v", terms)
	}
}
