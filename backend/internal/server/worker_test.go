package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestEventWorkersFollowLLMCapacity(t *testing.T) {
	s := testServer(t)
	entered := make(chan struct{}, 3)
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	model := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		entered <- struct{}{}
		<-release
		writeJSON(w, 200, M{"message": M{"content": string(must(json.Marshal(M{
			"summary": "Обсудили рабочий вопрос", "thread_summary": "Обсудили рабочий вопрос",
			"tasks": []any{}, "mailing": M{"detected": false, "confidence": 1, "kind": "not_mailing"},
		})))}})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": model.URL, "model": "test", "max_parallel_requests": 2}}}, 200)
	for i := range 3 {
		sourceID := fmt.Sprintf("mail-%d", i)
		call(t, s, "POST", "/api/v1/admin/sources", M{"id": sourceID, "label": sourceID, "source_type": "imap", "enabled": false}, 201)
		call(t, s, "POST", "/api/v1/events", M{"source_id": sourceID, "source_type": "imap", "external_id": fmt.Sprintf("message-%d", i), "thread_external_id": fmt.Sprintf("thread-%d", i), "event_type": "email", "body": "Обсудили рабочий вопрос", "subject": fmt.Sprintf("Вопрос %d", i), "author": "colleague@example.test", "occurred_at": time.Date(2026, 9, 17, 10, i, 0, 0, time.UTC)}, 202)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); s.eventWorkers(ctx) }()
	defer func() { cancel(); unblock(); <-done }()
	for range 2 {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("two handlers did not reach the model")
		}
	}
	select {
	case <-entered:
		t.Fatal("a third handler ran above the configured capacity")
	case <-time.After(250 * time.Millisecond):
	}
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"max_parallel_requests": 3}}}, 200)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("a third handler was not started after the capacity increased")
	}
	unblock()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var completed int
		if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM communication_events WHERE analysis_state='COMPLETED'").Scan(&completed); err != nil {
			t.Fatal(err)
		}
		if completed == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d of 3 events completed", completed)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestEventWorkersKeepMessagesInOneThreadOrdered(t *testing.T) {
	s := testServer(t)
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	model := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		entered <- struct{}{}
		<-release
		writeJSON(w, 200, M{"message": M{"content": string(must(json.Marshal(M{
			"summary": "Первое обсуждение", "thread_summary": "Первое обсуждение",
			"tasks": []any{}, "mailing": M{"detected": false, "confidence": 1, "kind": "not_mailing"},
		})))}})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": model.URL, "model": "test", "max_parallel_requests": 2}}}, 200)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	for i := range 2 {
		call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": fmt.Sprintf("message-%d", i), "thread_external_id": "same-thread", "event_type": "email", "body": fmt.Sprintf("Сообщение %d", i), "subject": "Общий вопрос", "author": "colleague@example.test", "occurred_at": time.Date(2026, 9, 17, 10, i, 0, 0, time.UTC)}, 202)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); s.eventWorkers(ctx) }()
	defer func() { cancel(); unblock(); <-done }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first message did not reach the model")
	}
	select {
	case <-entered:
		t.Fatal("second message overtook the first in the same thread")
	case <-time.After(250 * time.Millisecond):
	}
	unblock()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("second message was not processed after the first")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		var completed int
		if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM communication_events WHERE analysis_state='COMPLETED'").Scan(&completed); err != nil {
			t.Fatal(err)
		}
		if completed == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d of 2 messages completed", completed)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestLaterMailWaitsForDelayedEarlierMail(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	earlier := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "earlier", "event_type": "email", "direction": "INCOMING", "thread_external_id": "ordered-thread", "subject": "Учебный вопрос", "body": "Первое письмо", "occurred_at": "2026-10-01T10:00:00Z"}, 202).(map[string]any)
	later := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "later", "event_type": "email", "direction": "OUTGOING", "thread_external_id": "ordered-thread", "subject": "Учебный вопрос", "body": "Ответ", "occurred_at": "2026-10-01T11:00:00Z"}, 202).(map[string]any)
	policyJob(t, s, func(q *request) {
		q.update("communication_events", earlier["id"], M{"next_analysis_at": time.Now().Add(time.Hour)})
		later = q.update("communication_events", later["id"], M{"analysis_state": "PROCESSING"})
		if q.eventThreadReady(later) {
			t.Fatal("later mail overtook delayed earlier mail")
		}
		q.update("communication_events", earlier["id"], M{"analysis_state": "COMPLETED", "analysis_result": M{"task_extraction": M{"status": "PENDING"}, "task_extraction_version": 2, "delegation_extraction_version": 4}, "semantic_version": 2, "semantic_summary": "Первое письмо", "mailing_version": 1})
		later = q.update("communication_events", later["id"], M{"analysis_state": "PROCESSING"})
		if q.eventThreadReady(later) {
			t.Fatal("later mail overtook unfinished task extraction")
		}
		q.update("communication_events", later["id"], M{"next_analysis_at": nil})
	})
	if s.processEvent(context.Background()) {
		t.Fatal("queue selected later mail before earlier task extraction")
	}
}

func TestIndependentMailThreadsWithSameSubjectDoNotBlock(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "earlier", "event_type": "email", "direction": "INCOMING", "thread_external_id": "first-thread", "subject": "Учебный вопрос", "body": "Первое письмо", "occurred_at": "2026-10-01T10:00:00Z"}, 202)
	later := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "later", "event_type": "email", "direction": "INCOMING", "thread_external_id": "second-thread", "subject": "Учебный вопрос", "body": "Независимое письмо", "occurred_at": "2026-10-01T11:00:00Z"}, 202).(map[string]any)
	policyJob(t, s, func(q *request) {
		q.prepareSourceMailQueue("mail")
		later = q.update("communication_events", later["id"], M{"analysis_state": "PROCESSING"})
		if !q.eventThreadReady(later) {
			t.Fatal("independent thread blocked by the same subject")
		}
	})
}

func TestWorkerAnalysisAndChat(t *testing.T) {
	s := testServer(t)
	llm := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		if e := json.NewDecoder(r.Body).Decode(&payload); e != nil {
			t.Error(e)
		}
		if payload["model"] != "test" {
			t.Error(payload)
		}
		result := M{"summary": "Поручение подготовить отчёт", "thread_summary": "Подготовить отчёт", "categories": []string{}, "keywords": []string{"отчёт"}, "people": []string{}, "organizations": []string{}, "decisions": []string{}, "agreements": []string{}, "tasks": []M{{"title": "Подготовить отчёт", "description": nil, "priority": "NORMAL", "assignee": "user", "assignee_address": "me@example.test", "confidence": 0.99, "evidence": "Подготовь отчёт", "assignment_evidence": "Подготовь отчёт"}}, "completion_candidates": []any{}, "mailing": M{"detected": false, "confidence": 1, "kind": "not_mailing"}}
		content := string(must(json.Marshal(result)))
		if obj(obj(payload, "format"), "properties")["category"] != nil {
			content = `{"category":"search"}`
		}
		if obj(obj(payload, "format"), "properties")["operation"] != nil {
			content = `{"operation":"none","workflow_id":"","name":"","request":"","questions":[]}`
		}

		if obj(obj(payload, "format"), "properties")["reference_ids"] != nil {
			content = `{"reference_ids":["E1","T2"]}`
		}
		if payload["format"] == nil {
			content = "Нужно подготовить отчёт [E1]."
		}
		messages := workflowRecords(payload["messages"])
		var input M
		if len(messages) > 0 {
			_ = json.Unmarshal([]byte(str(messages[len(messages)-1], "content")), &input)
		}
		if boolean(input, "classification_only") {
			content = `{"category":"search","continuation_request_id":null}`
		}
		writeJSON(w, 200, M{"message": M{"content": content}})
	}))
	defer llm.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": llm.URL, "model": "test"}}}, 200)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false, "settings": M{"username": "me@example.test"}}, 201)
	event := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "message-1", "event_type": "email", "body": "Подготовь отчёт", "subject": "Отчёт", "author": "sender@example.test", "participants": []M{{"address": "me@example.test", "role": "to"}}, "occurred_at": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)}, 202).(map[string]any)
	if !s.processEvent(context.Background()) {
		var errorText *string
		s.Pool.QueryRow(context.Background(), "SELECT analysis_error FROM communication_events WHERE id=$1", event["id"]).Scan(&errorText)
		t.Fatalf("event was not processed: %v", errorText)
	}
	tasks := call(t, s, "GET", "/api/v1/tasks", nil, 200).([]any)
	if len(tasks) != 1 || tasks[0].(map[string]any)["status"] != "NEW" {
		t.Fatal(tasks)
	}
	threads := call(t, s, "GET", "/api/v1/threads", nil, 200).(map[string]any)
	if len(threads["items"].([]any)) != 1 {
		t.Fatal(threads)
	}
	call(t, s, "GET", "/api/v1/threads/"+str(threads["items"].([]any)[0].(map[string]any), "id"), nil, 200)
	chat := call(t, s, "POST", "/api/v1/chat/requests", M{"query": "отчёт"}, 202).(map[string]any)
	if !s.processChat(context.Background()) {
		t.Fatal("chat was not processed")
	}
	chat = call(t, s, "GET", "/api/v1/chat/requests/"+str(chat, "id"), nil, 200).(map[string]any)
	if chat["status"] != "COMPLETED" || len(chat["references"].([]any)) == 0 {
		t.Fatal(chat)
	}
}

func TestFocusedTaskTimeoutRetriesWithoutRepeatingPrimaryAnalysis(t *testing.T) {
	s := testServer(t)
	primaryCalls, focusedCalls := 0, 0
	model := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request M
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		format := obj(request, "format")
		if len(obj(format, "properties")) == 1 {
			focusedCalls++
			if focusedCalls == 1 {
				writeJSON(w, http.StatusGatewayTimeout, M{"error": "gateway timeout"})
				return
			}
			writeJSON(w, 200, M{"message": M{"content": `{"tasks":[]}`}})
			return
		}
		primaryCalls++
		writeJSON(w, 200, M{"message": M{"content": `{"summary":"Новая просьба","thread_summary":"Новая просьба","tasks":[],"mailing":{"detected":false,"confidence":1,"kind":"not_mailing"}}`}})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": model.URL, "model": "test"}}}, 200)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false, "settings": M{"username": "me@example.test"}}, 201)
	event := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "message-1", "event_type": "email", "body": "Пожалуйста, проверь новый документ.", "subject": "Рабочий вопрос", "author": "colleague@example.test", "participants": []M{{"address": "me@example.test", "role": "to"}}, "occurred_at": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)}, 202).(map[string]any)
	if !s.processEvent(context.Background()) {
		t.Fatal("primary analysis was not processed")
	}
	var status, check string
	if err := s.Pool.QueryRow(context.Background(), "SELECT analysis_state,analysis_result::jsonb->'task_extraction'->>'status' FROM communication_events WHERE id=$1", event["id"]).Scan(&status, &check); err != nil || status != "COMPLETED" || check != "PENDING" {
		t.Fatalf("primary result was not committed: %s %s %v", status, check, err)
	}
	if !s.processTaskExtraction(context.Background()) || primaryCalls != 1 || focusedCalls != 1 {
		t.Fatalf("focused timeout started an immediate fallback: primary=%d focused=%d", primaryCalls, focusedCalls)
	}
	if s.processTaskExtraction(context.Background()) {
		t.Fatal("focused timeout did not respect the retry delay")
	}
	if _, err := s.Pool.Exec(context.Background(), `UPDATE communication_events
		SET analysis_result=analysis_result::jsonb #- '{task_extraction,next_at}' WHERE id=$1`, event["id"]); err != nil {
		t.Fatal(err)
	}
	if !s.processTaskExtraction(context.Background()) || primaryCalls != 1 || focusedCalls != 2 {
		t.Fatalf("focused timeout did not retry independently: primary=%d focused=%d", primaryCalls, focusedCalls)
	}
	if err := s.Pool.QueryRow(context.Background(), "SELECT analysis_result::jsonb->'task_extraction'->>'status' FROM communication_events WHERE id=$1", event["id"]).Scan(&check); err != nil || check != "COMPLETED" {
		t.Fatalf("focused check did not finish: %s %v", check, err)
	}
}

func TestTimedOutEmailRetriesOriginalInput(t *testing.T) {
	s := testServer(t)
	inputs := []M{}
	model := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request M
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		messages := request["messages"].([]any)
		var input M
		if err := json.Unmarshal([]byte(str(messages[1].(map[string]any), "content")), &input); err != nil {
			t.Error(err)
		}
		inputs = append(inputs, input)
		if len(inputs) == 1 {
			writeJSON(w, http.StatusGatewayTimeout, M{"error": "timeout"})
			return
		}
		writeJSON(w, 200, M{"message": M{"content": `{"summary":"Текущий ответ","thread_summary":"Обсудили вопрос","tasks":[],"mailing":{"detected":false,"confidence":1,"kind":"not_mailing"}}`}})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": model.URL, "model": "test"}}}, 200)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	policyJob(t, s, func(q *request) {
		q.createEvent(M{"source_id": "mail", "source_type": "imap", "external_id": "previous", "thread_external_id": "thread", "event_type": "email", "direction": "INCOMING", "subject": "Рабочий вопрос", "subject_key": subjectKey("Рабочий вопрос"), "body": "Ранее обсудили содержание документа.", "author": "colleague@example.test", "occurred_at": time.Date(2026, 9, 17, 10, 0, 0, 0, time.UTC), "content_hash": "previous", "analysis_state": "COMPLETED", "semantic_summary": strings.Repeat("Обсудили требования документа. ", 60), "semantic_version": 2})
	})
	event := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "current", "thread_external_id": "thread", "event_type": "email", "body": "Получил новую версию документа.", "subject": "Рабочий вопрос", "author": "colleague@example.test", "occurred_at": "2026-09-17T10:01:00Z"}, 202).(map[string]any)
	s.processEvent(context.Background())
	if len(inputs) != 1 {
		t.Fatalf("timeout started intermediate requests: %d", len(inputs))
	}
	if _, err := s.Pool.Exec(context.Background(), "UPDATE communication_events SET next_analysis_at=now() WHERE id=$1", event["id"]); err != nil {
		t.Fatal(err)
	}
	s.processEvent(context.Background())
	if len(inputs) != 2 {
		t.Fatalf("direct retry did not run: %d", len(inputs))
	}
	first, last := inputs[0], inputs[len(inputs)-1]
	if str(first, "body") != str(last, "body") || retryHistoryBytes(last) != retryHistoryBytes(first) {
		t.Fatalf("direct retry changed the current message or history: before=%d after=%d", retryHistoryBytes(first), retryHistoryBytes(last))
	}
	var state string
	if err := s.Pool.QueryRow(context.Background(), "SELECT analysis_state FROM communication_events WHERE id=$1", event["id"]).Scan(&state); err != nil || state != "COMPLETED" {
		t.Fatalf("message analysis did not complete after timeout: %s %v", state, err)
	}
}

func TestThreadAnalysisCarriesEarlierSummary(t *testing.T) {
	s := testServer(t)
	var secondPayload M
	llm := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request M
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		messages, _ := request["messages"].([]any)
		if len(messages) > 1 {
			var input M
			if err := json.Unmarshal([]byte(str(messages[1].(map[string]any), "content")), &input); err != nil {
				t.Error(err)
			}
			if str(input, "body") == "Теперь согласовали срок." {
				secondPayload = input
			}
		}
		result := M{"summary": "Согласовали срок", "thread_summary": "Причина задержки — неполные данные. Теперь согласовали срок.", "tasks": []any{}, "mailing": M{"detected": false, "confidence": 1, "kind": "not_mailing"}}
		writeJSON(w, 200, M{"message": M{"content": string(must(json.Marshal(result)))}})
	}))
	defer llm.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": llm.URL, "model": "test"}}}, 200)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	for i, body := range []string{"Причина задержки — неполные данные.", "Теперь согласовали срок.\n\nПричина задержки — неполные данные."} {
		call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": fmt.Sprintf("message-%d", i), "thread_external_id": "thread", "event_type": "email", "body": body, "subject": "Вопрос по данным", "author": "colleague@example.test", "occurred_at": time.Date(2026, 9, 17, 10, i, 0, 0, time.UTC)}, 202)
		if !s.processEvent(context.Background()) {
			t.Fatal("event was not processed")
		}
	}
	if got := str(secondPayload, "previous_thread_summary"); got != "Причина задержки — неполные данные. Теперь согласовали срок." {
		t.Fatalf("previous summary was not supplied: %q", got)
	}
	if len(secondPayload["previous_events_in_thread"].([]any)) != 1 {
		t.Fatal("recent message context was lost")
	}
	if got := str(secondPayload, "body"); got != "Теперь согласовали срок." {
		t.Fatalf("repeated prior email leaked into the model payload: %q", got)
	}
	if previous := secondPayload["previous_events_in_thread"].([]any)[0].(map[string]any); previous["body"] != nil {
		t.Fatal("prior full message leaked into compact context")
	}
}

func TestTaskCandidateRequiresEvidenceInCurrentEmail(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	policyJob(t, s, func(q *request) {
		body := "Роман, подготовьте отчёт по смете.\n@Лена, подтвердите отсутствие возражений.\nFrom: colleague@example.test\nЛена, подтвердите отсутствие возражений."
		event := q.createEvent(M{"source_id": "mail", "source_type": "imap", "external_id": "message", "event_type": "email", "direction": "INCOMING", "body": body, "participants": []M{{"name": "Роман Иванов", "address": "me@example.test", "role": "to"}, {"name": "Лена Петрова", "address": "colleague@example.test", "role": "to"}}, "occurred_at": time.Now().UTC(), "content_hash": "message"})
		candidate := M{"title": "Подтвердить отсутствие возражений", "priority": "NORMAL", "assignee": "user", "assignee_address": "me@example.test", "confidence": 0.99}
		for _, evidence := range []string{"В старом письме Лена должна подтвердить отсутствие возражений", "Лена, подтвердите отсутствие возражений.", "@Лена, подтвердите отсутствие возражений."} {
			candidate["evidence"] = evidence
			q.taskCandidate(event, candidate, M{"eligible": true}, []string{"me@example.test"}, []string{"Роман Иванов"}, obj(q.settings(), "llm"))
		}
		if count := len(q.rows("SELECT id FROM tasks")); count != 0 {
			t.Fatalf("unverified or quoted evidence created %d tasks", count)
		}
		candidate["title"] = "Подготовить отчёт"
		candidate["evidence"] = "Роман, подготовьте отчёт по смете."
		q.taskCandidate(event, candidate, M{"eligible": true}, []string{"me@example.test"}, []string{"Роман Иванов"}, obj(q.settings(), "llm"))
		if count := len(q.rows("SELECT id FROM tasks")); count != 1 {
			t.Fatalf("current message assignment created %d tasks", count)
		}
	})
}

func TestCompletedTaskIsNotRecreatedWhenSourceEventIsReanalyzed(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	policyJob(t, s, func(q *request) {
		at := time.Now().UTC()
		event := q.createEvent(M{"source_id": "mail", "source_type": "imap", "external_id": "first", "thread_external_id": "thread", "event_type": "email", "direction": "INCOMING", "body": "Подготовь отчёт", "occurred_at": at, "content_hash": "first"})
		candidate := M{"title": "Подготовить отчёт", "priority": "NORMAL", "assignee": "user", "assignee_address": "me@example.test", "confidence": 0.99, "evidence": "Подготовь отчёт", "assignment_evidence": "Подготовь отчёт"}
		assignment := M{"eligible": true}
		addresses := []string{"me@example.test"}
		llm := obj(q.settings(), "llm")
		q.taskCandidate(event, candidate, assignment, addresses, nil, llm)
		rows := q.rows("SELECT id FROM tasks")
		if len(rows) != 1 {
			t.Fatalf("first analysis created %d tasks", len(rows))
		}
		q.updateTask(rows[0]["id"], M{"status": "COMPLETED", "completed_at": q.now()})
		q.taskCandidate(event, candidate, assignment, addresses, nil, llm)
		if count := len(q.rows("SELECT id FROM tasks")); count != 1 {
			t.Fatalf("reanalysis created %d tasks", count)
		}
		newEvent := q.createEvent(M{"source_id": "mail", "source_type": "imap", "external_id": "second", "thread_external_id": "thread", "event_type": "email", "direction": "INCOMING", "body": "Подготовь отчёт", "occurred_at": at.Add(time.Minute), "content_hash": "second"})
		q.taskCandidate(newEvent, candidate, assignment, addresses, nil, llm)
		if count := len(q.rows("SELECT id FROM tasks")); count != 2 {
			t.Fatalf("new message should create a new task, got %d", count)
		}
	})
}
func TestEditedTaskSurvivesNewMessageInThread(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	at := time.Now().UTC()
	var id string
	policyJob(t, s, func(q *request) {
		event := q.createEvent(M{"source_id": "mail", "source_type": "imap", "external_id": "first", "thread_external_id": "thread", "event_type": "email", "direction": "INCOMING", "body": "Подготовь отчёт", "occurred_at": at, "content_hash": "first"})
		candidate := M{"title": "Подготовить отчёт", "description": "Исходное описание", "priority": "NORMAL", "assignee": "user", "assignee_address": "me@example.test", "confidence": 0.99, "evidence": "Подготовь отчёт", "assignment_evidence": "Подготовь отчёт"}
		q.taskCandidate(event, candidate, M{"eligible": true}, []string{"me@example.test"}, nil, obj(q.settings(), "llm"))
		rows := q.rows("SELECT id FROM tasks")
		if len(rows) != 1 {
			t.Fatalf("first analysis created %d tasks", len(rows))
		}
		id = str(rows[0], "id")
	})
	call(t, s, "PATCH", "/api/v1/tasks/"+id, M{"title": "Проверить отчёт", "description": "Исправленное описание"}, 200)
	policyJob(t, s, func(q *request) {
		event := q.createEvent(M{"source_id": "mail", "source_type": "imap", "external_id": "second", "thread_external_id": "thread", "event_type": "email", "direction": "INCOMING", "body": "Подготовь отчёт", "occurred_at": at.Add(time.Minute), "content_hash": "second"})
		candidate := M{"title": "Подготовить отчёт", "description": "Новое описание модели", "priority": "NORMAL", "assignee": "user", "assignee_address": "me@example.test", "confidence": 0.99, "evidence": "Подготовь отчёт", "assignment_evidence": "Подготовь отчёт"}
		q.taskCandidate(event, candidate, M{"eligible": true}, []string{"me@example.test"}, nil, obj(q.settings(), "llm"))
		rows := q.rows("SELECT id,title,description,analysis_title FROM tasks")
		if len(rows) != 1 || str(rows[0], "id") != id || str(rows[0], "title") != "Проверить отчёт" || str(rows[0], "description") != "Исправленное описание" || str(rows[0], "analysis_title") != "Подготовить отчёт" {
			t.Fatal("manual task edit was lost or duplicated", rows)
		}
	})
}
func TestCalendarWorkerAndMIME(t *testing.T) {
	s := testServer(t)
	raw := []byte("From: sender@example.test\r\nTo: me@example.test\r\nSubject: Meeting\r\nMessage-ID: <m1>\r\nDate: Thu, 17 Sep 2026 10:00:00 +0300\r\nMIME-Version: 1.0\r\nContent-Type: text/calendar; method=REQUEST; charset=utf-8\r\n\r\nBEGIN:VCALENDAR\r\nMETHOD:REQUEST\r\nBEGIN:VEVENT\r\nUID:meeting-1\r\nDTSTART;TZID=Europe/Moscow:20990917T103000\r\nDTEND;TZID=Europe/Moscow:20990917T113000\r\nSUMMARY:Рабочая встреча\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	parsed, e := parseMail(raw, "1")
	if e != nil {
		t.Fatal(e)
	}
	if parsed.Event["event_type"] != "meeting_invitation" {
		t.Fatal(parsed.Event)
	}
	source := call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201).(map[string]any)
	_, e = s.job(context.Background(), func(q *request) bool { return q.persistMail(source, "INCOMING", parsed) })
	if e != nil {
		t.Fatal(e)
	}
	if !s.processEvent(context.Background()) {
		t.Fatal("meeting was not processed")
	}
	meetings := call(t, s, "GET", "/api/v1/meetings", nil, 200).(map[string]any)
	items := meetings["items"].([]any)
	if len(items) != 1 {
		t.Fatal(meetings)
	}
	m := items[0].(map[string]any)
	if due := timestamp(m["starts_at"]); due == nil || due.UTC().Hour() != 7 {
		t.Fatal(m)
	}
	ctx := call(t, s, "POST", "/api/v1/meetings/"+str(m, "id")+"/context/refresh", M{}, 200).(map[string]any)
	if ctx["status"] != "PENDING" {
		t.Fatal(ctx)
	}
}
func TestMTSImport(t *testing.T) {
	for _, shape := range []string{"array", "data-array", "items", "data-items"} {
		t.Run(shape, func(t *testing.T) { testMTSImport(t, shape) })
	}
}
func testMTSImport(t *testing.T, shape string) {
	wrap := func(items any) any {
		switch shape {
		case "array":
			return items
		case "data-array":
			return M{"data": items}
		case "items":
			return M{"items": items}
		default:
			return M{"data": M{"items": items}}
		}
	}
	var sessionID, activityID, transcriptID any = "session1", "activity1", "transcript1"
	if shape == "array" {
		sessionID = json.Number("9007199254740993")
		activityID = json.Number("9007199254740995")
		transcriptID = json.Number("12345678901234567")
	}
	transcriptPath := "/api/transcript/" + fmt.Sprint(transcriptID)
	s := testServer(t)
	upstream := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer access" {
			t.Error("missing access token")
		}
		switch r.URL.Path {
		case "/api/eventsessions/schedule":
			writeJSON(w, 200, wrap([]M{{"id": sessionID, "activitySessionId": activityID, "name": "Встреча", "startsAt": "2026-09-10T10:00:00Z", "endsAt": "2026-09-10T11:00:00Z"}}))
		case "/api/eventsessions/endless":
			writeJSON(w, 200, wrap([]any{}))
		case "/api/event-sessions/activity-sessions/transcript-states":
			if r.URL.Query().Get("items[0][eventSessionId]") != fmt.Sprint(sessionID) || r.URL.Query().Get("items[0][activitySessionId]") != fmt.Sprint(activityID) {
				t.Error("numeric session identifiers changed")
			}
			writeJSON(w, 200, wrap([]M{
				{"eventSessionId": sessionID, "activitySessionId": activityID, "transcriptId": "unpublished", "isPublished": true},
				{"eventSessionId": sessionID, "activitySessionId": activityID, "transcriptId": "removed", "isPublished": true},
				{"eventSessionId": sessionID, "activitySessionId": activityID, "transcriptId": transcriptID, "isPublished": true, "status": "ready"},
			}))
		case "/api/transcript/unpublished/details":
			w.WriteHeader(404)
		case "/api/transcript/removed/details":
			writeJSON(w, 200, M{"data": M{}})
		case "/api/transcript/removed":
			w.WriteHeader(410)
		case transcriptPath + "/details":
			writeJSON(w, 200, M{"data": M{"transcriptName": "Итоги", "createdAt": "2026-09-10T11:01:00Z", "ownerName": "Иван"}})
		case transcriptPath:
			writeJSON(w, 200, wrap([]M{{"nickname": "Иван", "text": "Обсудим план", "dateTime": "2026-09-10T10:05:00Z"}, {"nickname": "Анна", "text": "План согласован", "dateTime": "2026-09-10T10:55:00Z"}}))
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer upstream.Close()
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mts", "label": "MTS", "source_type": "mts_link", "settings": M{"base_url": upstream.URL}, "credential": "access"}, 201)
	for i := 0; i < 2; i++ {
		_, e := s.job(context.Background(), func(q *request) bool {
			n := q.mtsSync(q.get("communication_sources", "mts"), false)
			if n != 1-i {
				t.Errorf("import count %d", n)
			}
			return true
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	results := call(t, s, "GET", "/api/v1/meeting-results", nil, 200).(map[string]any)
	if len(results["items"].([]any)) != 1 {
		t.Fatal(results)
	}
}
func TestCalendarQuotedTimezone(t *testing.T) {
	calendar := parseCalendar("BEGIN:VCALENDAR\nMETHOD:REQUEST\nBEGIN:VEVENT\nUID:x\nDTSTART;TZID=\"(UTC+03:00) Example Time\":20260911T120000\nEND:VEVENT\nEND:VCALENDAR", "")
	if tstamp := timestamp(calendar["starts_at"]); tstamp == nil || tstamp.UTC().Hour() != 9 {
		t.Fatal(calendar)
	}
	if parseCalendar("BEGIN:VCALENDAR\nMETHOD:REPLY\nBEGIN:VEVENT\nUID:x\nDTSTART:20260911T120000Z\nEND:VEVENT\nEND:VCALENDAR", "") != nil {
		t.Fatal("calendar reply became a meeting")
	}
}
func TestLLMFailureIsRetriedWithoutLosingEvent(t *testing.T) {
	s := testServer(t)
	upstream := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 503, M{"error": "secret-provider-error"}) }))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": upstream.URL}}}, 200)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	event := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "retry", "event_type": "email", "body": "hello", "occurred_at": time.Now().Format(time.RFC3339)}, 202).(map[string]any)
	s.processEvent(context.Background())
	row := must(s.Pool.Query(context.Background(), "SELECT analysis_state,analysis_attempts,analysis_error,next_analysis_at FROM communication_events WHERE id=$1", event["id"]))
	defer row.Close()
	if !row.Next() {
		t.Fatal("event lost")
	}
	var state, detail string
	var attempts int
	var next time.Time
	if e := row.Scan(&state, &attempts, &detail, &next); e != nil {
		t.Fatal(e)
	}
	if state != "PENDING" || attempts != 1 || strings.Contains(detail, "secret-provider-error") || !strings.Contains(detail, "HTTP 503") || !next.After(time.Now()) {
		t.Fatal(state, attempts, detail, next)
	}
}

func TestEventQueueAlternatesMailAndMeetingTranscripts(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	base := time.Now().UTC().Add(-time.Hour)
	ids := make([]string, 0, 4)
	for i, kind := range []string{"meeting_transcript", "meeting_transcript", "email", "email"} {
		event := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": fmt.Sprintf("fair-%d", i), "event_type": kind, "direction": "INCOMING", "body": "Тестовое сообщение", "occurred_at": base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339)}, 202).(map[string]any)
		id := str(event, "id")
		ids = append(ids, id)
		if _, err := s.Pool.Exec(context.Background(), "UPDATE communication_events SET raw_headers=$2 WHERE id=$1", id, `{"Auto-Submitted":"auto-replied"}`); err != nil {
			t.Fatal(err)
		}
	}
	for _, expected := range []int{3, 1, 2, 0} {
		if !s.processEvent(context.Background()) {
			t.Fatal("queued event was not processed")
		}
		var state string
		if err := s.Pool.QueryRow(context.Background(), "SELECT analysis_state FROM communication_events WHERE id=$1", ids[expected]).Scan(&state); err != nil || state != "IGNORED" {
			t.Fatalf("event %d was not selected in turn: state=%q err=%v", expected, state, err)
		}
	}
}

func TestAbandonedEventClaimRecovered(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	event := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "abandoned", "event_type": "email", "body": "hello", "occurred_at": time.Now().Format(time.RFC3339)}, 202).(map[string]any)
	_, err := s.Pool.Exec(context.Background(), "UPDATE communication_events SET analysis_state='PROCESSING',analysis_attempts=2,updated_at=now()-interval '16 minutes',raw_headers=$2 WHERE id=$1", event["id"], `{"Auto-Submitted":"auto-replied"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !s.processEvent(context.Background()) {
		t.Fatal("abandoned claim not recovered")
	}
	var state string
	var attempts int
	if err := s.Pool.QueryRow(context.Background(), "SELECT analysis_state,analysis_attempts FROM communication_events WHERE id=$1", event["id"]).Scan(&state, &attempts); err != nil {
		t.Fatal(err)
	}
	if state != "IGNORED" || attempts != 3 {
		t.Fatal(state, attempts)
	}
}

func TestEventQueueProcessesNewestThreadBeforeOlderUnrelatedFailure(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	ids := []any{}
	for i, name := range []string{"old-failure", "new-mail"} {
		event := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": name, "event_type": "email", "body": "Automatic reply", "occurred_at": time.Now().Add(time.Duration(i-2) * time.Hour).Format(time.RFC3339)}, 202).(map[string]any)
		ids = append(ids, event["id"])
		attempts := 0
		if i == 0 {
			attempts = 7
		}
		_, err := s.Pool.Exec(context.Background(), "UPDATE communication_events SET analysis_attempts=$2,next_analysis_at=now()-interval '1 minute',raw_headers=$3 WHERE id=$1", event["id"], attempts, `{"Auto-Submitted":"auto-replied"}`)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []any{ids[1], ids[0]} {
		if !s.processEvent(context.Background()) {
			t.Fatal("eligible event was not processed")
		}
		var state string
		if err := s.Pool.QueryRow(context.Background(), "SELECT analysis_state FROM communication_events WHERE id=$1", id).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state != "IGNORED" {
			t.Fatal("mail was not processed by newest conversation", state)
		}
	}
}

func TestEventQueueWaitsForCompleteMailSyncBeforeNewestThreadAnalysis(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	ctx := context.Background()
	if _, err := s.Pool.Exec(ctx, "UPDATE communication_sources SET enabled=true,sync_in_progress=true WHERE id='mail'"); err != nil {
		t.Fatal(err)
	}
	newer := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "newer-inbox", "event_type": "email", "body": "Automatic reply", "occurred_at": time.Now().Add(-time.Hour).Format(time.RFC3339)}, 202).(map[string]any)
	if _, err := s.Pool.Exec(ctx, "UPDATE communication_events SET raw_headers=$2 WHERE id=$1", newer["id"], `{"Auto-Submitted":"auto-replied"}`); err != nil {
		t.Fatal(err)
	}
	if s.processEvent(ctx) {
		t.Fatal("mail was analyzed before the source finished importing")
	}
	older := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "older-sent", "event_type": "email", "body": "Automatic reply", "occurred_at": time.Now().Add(-2 * time.Hour).Format(time.RFC3339)}, 202).(map[string]any)
	if _, err := s.Pool.Exec(ctx, "UPDATE communication_events SET raw_headers=$2 WHERE id=$1", older["id"], `{"Auto-Submitted":"auto-replied"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, "UPDATE communication_sources SET sync_in_progress=false WHERE id='mail'"); err != nil {
		t.Fatal(err)
	}
	if !s.processEvent(ctx) {
		t.Fatal("older mail was not processed")
	}
	var olderState, newerState string
	if err := s.Pool.QueryRow(ctx, "SELECT analysis_state FROM communication_events WHERE id=$1", older["id"]).Scan(&olderState); err != nil {
		t.Fatal(err)
	}
	if err := s.Pool.QueryRow(ctx, "SELECT analysis_state FROM communication_events WHERE id=$1", newer["id"]).Scan(&newerState); err != nil {
		t.Fatal(err)
	}
	if olderState != "PENDING" || newerState != "IGNORED" {
		t.Fatalf("out-of-order analysis: older=%s newer=%s", olderState, newerState)
	}
}

func TestExhaustedOldestMailReleasesChronologicalQueue(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Fictional mail", "source_type": "imap", "enabled": false}, 201)
	base := time.Now().Add(-2 * time.Hour)
	older := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "older", "thread_external_id": "fictional-thread", "event_type": "email", "body": "Сложный вымышленный документ", "occurred_at": base.Format(time.RFC3339)}, 202).(map[string]any)
	newer := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "newer", "thread_external_id": "fictional-thread", "event_type": "email", "body": "Automatic reply", "occurred_at": base.Add(time.Hour).Format(time.RFC3339)}, 202).(map[string]any)
	ctx := context.Background()
	if _, err := s.Pool.Exec(ctx, "UPDATE communication_events SET analysis_attempts=8,analysis_error='Тезисы документа не помещаются в лимит модели',next_analysis_at=now()+interval '1 hour' WHERE id=$1", older["id"]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, "UPDATE communication_events SET raw_headers=$2 WHERE id=$1", newer["id"], `{"Auto-Submitted":"auto-replied"}`); err != nil {
		t.Fatal(err)
	}
	first, second := s.processEvent(ctx), s.processEvent(ctx)
	if !first || !second {
		var oldState, newState string
		_ = s.Pool.QueryRow(ctx, "SELECT analysis_state FROM communication_events WHERE id=$1", older["id"]).Scan(&oldState)
		_ = s.Pool.QueryRow(ctx, "SELECT analysis_state FROM communication_events WHERE id=$1", newer["id"]).Scan(&newState)
		t.Fatalf("exhausted older mail did not release the next mail: worked=%t,%t state=%s,%s", first, second, oldState, newState)
	}
	for _, item := range []struct{ id, want string }{{str(older, "id"), "FAILED"}, {str(newer, "id"), "IGNORED"}} {
		var got string
		if err := s.Pool.QueryRow(ctx, "SELECT analysis_state FROM communication_events WHERE id=$1", item.id).Scan(&got); err != nil || got != item.want {
			t.Fatalf("mail state = %s, want %s: %v", got, item.want, err)
		}
	}
}

func TestTokenExhaustionStopsEventRetriesAndExposesReason(t *testing.T) {
	s := testServer(t)
	calls := 0
	upstream := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		writeJSON(w, 200, M{"done_reason": "length", "message": M{"content": ""}})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL}}}, 200)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	event := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "exhausted", "event_type": "email", "body": "hello", "occurred_at": time.Now().Format(time.RFC3339)}, 202).(map[string]any)
	s.processEvent(context.Background())
	result := call(t, s, "GET", "/api/v1/events/"+str(event, "id"), nil, 200).(map[string]any)
	if result["analysis_state"] != "FAILED" || !strings.Contains(str(result, "analysis_error"), "лимиту токенов") || calls != 1 {
		t.Fatal("event did not stop with visible reason", result, calls)
	}
	var retry *time.Time
	if err := s.Pool.QueryRow(context.Background(), "SELECT next_analysis_at FROM communication_events WHERE id=$1", event["id"]).Scan(&retry); err != nil || retry != nil {
		t.Fatal("failed event retained retry", retry, err)
	}
	if s.processEvent(context.Background()) || calls != 1 {
		t.Fatal("failed event retried automatically", calls)
	}
}

func retryHistoryBytes(payload M) int {
	data, _ := json.Marshal(pick(payload, "previous_thread_summary", "previous_events_in_thread", "active_tasks_in_thread"))
	return len(data)
}

// After a complete initial import, failure of an incremental poll must not
// block messages that were already downloaded.
func TestFailedIncrementalSourceSyncDoesNotBlockQueuedMailAnalysis(t *testing.T) {
	s := testServer(t)
	s.Config.DatabaseURL = s.Pool.Config().ConnConfig.ConnString()
	probe, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	closedPort := probe.Addr().(*net.TCPAddr).Port
	if e = probe.Close(); e != nil {
		t.Fatal(e)
	}
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": true, "credential": "test-password", "settings": M{"host": "127.0.0.1", "port": closedPort, "tls": false, "poll_interval_seconds": 2, "username": "user@example.test"}}, 201)
	ids := []any{}
	for i := range 2 {
		event := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": fmt.Sprintf("message-%d", i), "event_type": "email", "body": "Automatic reply", "occurred_at": time.Now().Add(time.Duration(i-2) * time.Hour).Format(time.RFC3339)}, 202).(map[string]any)
		id := str(event, "id")
		ids = append(ids, id)
		if _, err := s.Pool.Exec(context.Background(), "UPDATE communication_events SET raw_headers=$2 WHERE id=$1", id, `{"Auto-Submitted":"auto-replied"}`); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Pool.Exec(context.Background(), "UPDATE communication_sources SET sync_in_progress=true,last_sync_at=now()-interval '1 day' WHERE id='mail'"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	syncDone := make(chan struct{})
	go func() { defer close(syncDone); s.syncSources(ctx) }()
	workersDone := make(chan struct{})
	go func() { defer close(workersDone); s.eventWorkers(ctx) }()
	defer func() { cancel(); <-syncDone; <-workersDone }()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		var pending int
		if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM communication_events WHERE analysis_state='PENDING'").Scan(&pending); err != nil {
			t.Fatal(err)
		}
		if pending == 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	var inProgress bool
	var lastError *string
	_ = s.Pool.QueryRow(context.Background(), "SELECT sync_in_progress,last_error FROM communication_sources WHERE id='mail'").Scan(&inProgress, &lastError)
	states := M{}
	for _, id := range ids {
		var state string
		_ = s.Pool.QueryRow(context.Background(), "SELECT analysis_state FROM communication_events WHERE id=$1", id).Scan(&state)
		states[fmt.Sprint(id)] = state
	}
	t.Fatalf("queued mail stayed unprocessed while source sync failed: sync_in_progress=%t last_error=%v states=%v", inProgress, lastError, states)
}

func TestProviderRejectionStopsEventRetries(t *testing.T) {
	for _, status := range []int{400, 413, 422} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			s := testServer(t)
			calls := 0
			upstream := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				writeJSON(w, status, M{"error": M{"message": "maximum context length exceeded: fictional-private-input"}})
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL}}}, 200)
			call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Synthetic mail", "source_type": "imap", "enabled": false}, 201)
			event := M(call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "rejected", "event_type": "email", "body": "Synthetic input", "occurred_at": time.Now().Format(time.RFC3339)}, 202).(map[string]any))
			s.processEvent(context.Background())
			result := M(call(t, s, "GET", "/api/v1/events/"+str(event, "id"), nil, 200).(map[string]any))
			if result["analysis_state"] != "FAILED" || calls != 2 || strings.Contains(str(result, "analysis_error"), "fictional-private-input") {
				t.Fatal("rejected request was retried or leaked input", calls, result["analysis_state"])
			}
			if s.processEvent(context.Background()) || calls != 2 {
				t.Fatal("terminal event retried")
			}
		})
	}
}
