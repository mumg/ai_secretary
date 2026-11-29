package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestThreadMessagePartsKeepEveryOriginalCharacter(t *testing.T) {
	body := strings.Repeat("А", 11001)
	parts, originals := threadMessageParts([]M{{"id": "message", "body": body}})
	joined := ""
	for _, part := range parts {
		joined += str(part, "body")
	}
	if joined != body || originals["message"] != body || len(parts) != 7 {
		t.Fatal("long message was truncated before topic analysis")
	}
}

func TestThreadMessageBatchesPreserveLongConversationOrder(t *testing.T) {
	events := []M{}
	for i := 0; i < 11; i++ {
		events = append(events, M{"id": string(rune('a' + i)), "body": strings.Repeat("Т", 2100)})
	}
	parts, _ := threadMessageParts(events)
	batches := threadMessageBatches(parts)
	if len(batches) < 2 {
		t.Fatal("long conversation was not split into model-sized batches")
	}
	index := 0
	for _, batch := range batches {
		for _, part := range batch {
			if str(part, "event_id") != str(events[index/2], "id") {
				t.Fatal("conversation order changed or message was skipped")
			}
			index++
		}
	}
	if index != len(events)*2 {
		t.Fatalf("analyzed %d of %d message parts", index, len(events)*2)
	}
}

func TestThreadTopicsRebuildOnlyForRulesAndMessages(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	var requests atomic.Int32
	var seenBodies []string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		messages := payload["messages"].([]any)
		var input M
		if err := json.Unmarshal([]byte(messages[1].(map[string]any)["content"].(string)), &input); err != nil {
			t.Error(err)
		}
		current := input["messages"].([]any)
		changes := []M{}
		formatID, scheduleID := "", ""
		for _, value := range current {
			message := value.(map[string]any)
			body := str(message, "body")
			seenBodies = append(seenBodies, body)
			topic := "Срок внедрения"
			if strings.Contains(body, "Формат") {
				topic, formatID = "Формат обмена", str(message, "event_id")
			} else {
				scheduleID = str(message, "event_id")
			}
			changes = append(changes, M{"topic": topic, "kind": "update", "text": body, "event_id": message["event_id"], "evidence": body})
		}
		changes = append(changes, M{"topic": "Формат обмена", "kind": "update", "text": "Неподтверждённый пункт", "event_id": current[0].(map[string]any)["event_id"], "evidence": "Цитаты нет в письме"})
		result := M{"overview": "Текущий итог по интеграции", "topics": []M{{"title": "Формат обмена", "current_state": "Формат подтверждён", "decisions": []M{{"text": "Формат подтверждён", "event_id": formatID}, {"text": "Ссылка на чужое письмо", "event_id": "unknown"}}, "open_questions": []M{}, "next_steps": []M{}}, {"title": "Срок внедрения", "current_state": "Срок открыт", "decisions": []M{}, "open_questions": []M{{"text": "Когда будет готово?", "event_id": scheduleID}}, "next_steps": []M{}}}, "changes": changes}
		requests.Add(1)
		writeJSON(w, 200, M{"message": M{"content": string(must(json.Marshal(result)))}})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": model.URL, "model": "test-model"}}}, 200)
	base := time.Now().UTC().Add(-3 * time.Hour)
	add := func(external, body string, at time.Time) {
		t.Helper()
		policyJob(t, s, func(q *request) {
			event := q.createEvent(M{"source_id": "mail", "source_type": "imap", "external_id": external, "thread_external_id": "topic-thread", "event_type": "email", "direction": "INCOMING", "subject": "Обсуждение интеграции", "author": "colleague@example.test", "body": body, "content_hash": external, "occurred_at": at, "analysis_state": "COMPLETED", "semantic_summary": body})
			q.rebuildThread(event, M{})
		})
	}
	add("format", "Формат обмена подтверждён.", base)
	add("schedule", "Срок реализации пока открыт.", base.Add(time.Hour))
	_, statusErr := s.job(context.Background(), func(q *request) bool {
		metrics := obj(q.processingStatus(), "metrics")
		if num(metrics, "topics_pending") != 1 || num(metrics, "topics_processing") != 0 {
			t.Error("topic backlog is absent from processing status", metrics)
		}
		return false
	})
	if statusErr != nil {
		t.Fatal(statusErr)
	}
	if !s.processThreadTopics(context.Background()) {
		t.Fatal("initial topic analysis was not scheduled")
	}
	items := call(t, s, "GET", "/api/v1/threads", nil, 200).(map[string]any)["items"].([]any)
	threadID := str(items[0].(map[string]any), "id")
	assertReady := func(wantVersion string, wantChanges int) {
		t.Helper()
		thread := call(t, s, "GET", "/api/v1/threads/"+threadID, nil, 200).(map[string]any)
		if thread["topic_summary_status"] != "READY" || thread["topic_summary_version"] != wantVersion || thread["summary"] != "Текущий итог по интеграции" || len(thread["topics"].([]any)) != 2 || len(thread["topic_changes"].([]any)) != wantChanges {
			t.Fatal(thread)
		}
		for _, value := range thread["topic_changes"].([]any) {
			if str(value.(map[string]any), "text") == "Неподтверждённый пункт" {
				t.Fatal("change without a source quote was retained")
			}
		}
		for _, value := range thread["topics"].([]any) {
			for _, decision := range value.(map[string]any)["decisions"].([]any) {
				if str(decision.(map[string]any), "event_id") == "unknown" {
					t.Fatal("decision with an unknown source was retained")
				}
			}
		}
	}
	assertReady(threadTopicsRevision, 2)
	if s.processThreadTopics(context.Background()) || requests.Load() != 1 || len(seenBodies) != 2 {
		t.Fatal("topic analysis repeated without a rule or message change", requests.Load(), seenBodies)
	}
	previousVersion := s.Version
	s.Version = "9.9.9"
	if s.processThreadTopics(context.Background()) || requests.Load() != 1 {
		t.Fatal("release version reanalyzed an unchanged thread")
	}
	_, statusErr = s.job(context.Background(), func(q *request) bool {
		if num(obj(q.processingStatus(), "metrics"), "topics_pending") != 0 {
			t.Error("unchanged release left a phantom topic backlog")
		}
		return false
	})
	if statusErr != nil {
		t.Fatal(statusErr)
	}
	policyJob(t, s, func(q *request) {
		q.exec("UPDATE conversation_threads SET topic_summary_target_version='old-rules' WHERE id=$1", threadID)
	})
	if !s.processThreadTopics(context.Background()) || requests.Load() != 1 {
		t.Fatal("unchanged topic input did not reuse its saved analysis")
	}
	assertReady(threadTopicsRevision, 2)
	add("update", "Нужна проверка срока внедрения.", base.Add(2*time.Hour))
	if current := call(t, s, "GET", "/api/v1/threads/"+threadID, nil, 200).(map[string]any); current["summary"] != "Текущий итог по интеграции" {
		t.Fatal("new message replaced structured overview", current)
	}
	if !s.processThreadTopics(context.Background()) || requests.Load() != 2 {
		t.Fatal("new message did not update topics")
	}
	assertReady(threadTopicsRevision, 3)
	if len(seenBodies) != 3 || s.processThreadTopics(context.Background()) {
		t.Fatal("source messages were skipped or same state repeated", seenBodies)
	}
	s.Version = previousVersion
	if got := policyCount(t, s, "tasks"); got != 0 {
		t.Fatal("topic reanalysis created tasks", got)
	}
}

func TestThreadTopicsSupersedesRunningMailSnapshot(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_topics", "label": "Synthetic mail", "source_type": "imap", "enabled": false}, 201)
	firstCall, release := make(chan struct{}), make(chan struct{})
	var requests atomic.Int32
	var lastMessageSeen atomic.Bool
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		check(json.NewDecoder(r.Body).Decode(&payload))
		if requests.Add(1) == 1 {
			close(firstCall)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		if strings.Contains(string(workflowJSON(payload)), "Последнее учебное письмо.") {
			lastMessageSeen.Store(true)
		}
		result := M{"overview": "Учебная сводка переписки", "topics": []M{}, "changes": []M{}}
		writeJSON(w, 200, M{"message": M{"content": string(workflowJSON(result))}})
	}))
	defer model.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": model.URL, "model": "synthetic-mail-topics"}}}, 200)
	start := time.Now().UTC().Add(-time.Hour)
	add := func(id, text string, minute int) {
		policyJob(t, s, func(q *request) {
			event := q.createEvent(M{"source_id": "synthetic_topics", "source_type": "imap", "external_id": id,
				"thread_external_id": "synthetic-thread", "event_type": "email", "direction": "INCOMING",
				"subject": "Учебная переписка", "author": "synthetic@example.test", "body": text,
				"content_hash": id, "occurred_at": start.Add(time.Duration(minute) * time.Minute), "analysis_state": "COMPLETED"})
			q.rebuildThread(event, M{})
		})
	}
	add("message-one", "Первое учебное письмо.", 1)
	add("message-two", "Второе учебное письмо.", 2)
	add("message-three", "Третье учебное письмо.", 3)
	finished := make(chan bool, 1)
	go func() { finished <- s.processThreadTopics(ctx) }()
	select {
	case <-firstCall:
	case <-ctx.Done():
		t.Fatal("first snapshot did not reach the model")
	}
	add("message-four", "Последнее учебное письмо.", 4)
	// A long model call has exceeded the old reclaim threshold on the thread.
	policyJob(t, s, func(q *request) {
		q.exec("UPDATE conversation_threads SET updated_at=now()-interval '31 minutes' WHERE thread_external_id='synthetic-thread'")
	})
	var duplicate bool
	policyJob(t, s, func(q *request) {
		duplicate = len(q.rows(threadTopicsClaimSQL)) != 0
	})
	close(release)
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal("first snapshot did not settle")
	}
	if duplicate {
		t.Fatal("second snapshot was claimed while the previous workflow was still computing")
	}
	if requests.Load() != 1 {
		t.Fatalf("obsolete snapshot analyzed additional batches: %d requests", requests.Load())
	}
	if !s.processThreadTopics(ctx) {
		t.Fatal("new snapshot was not scheduled after retiring the old workflow")
	}
	policyJob(t, s, func(q *request) {
		rows := q.wfRows("SELECT state FROM wf_runs WHERE object_type='thread_topics' ORDER BY created_at,id")
		if len(rows) != 2 || rows[0]["state"] != "CANCELLED" || rows[1]["state"] != "COMPLETED" {
			t.Fatalf("expected obsolete and current workflows, got %v", rows)
		}
		thread := q.one("SELECT topic_summary_status,topic_summary_event_count FROM conversation_threads WHERE thread_external_id='synthetic-thread'")
		if thread["topic_summary_status"] != "READY" || num(thread, "topic_summary_event_count") != 4 || !lastMessageSeen.Load() {
			t.Fatal("latest thread summary was not saved", thread)
		}
	})
	// A workflow left over from an earlier version can become runnable after
	// the new summary is already saved. It must not change that summary.
	var obsolete string
	policyJob(t, s, func(q *request) {
		thread := q.one("SELECT * FROM conversation_threads WHERE thread_external_id='synthetic-thread'")
		thread["topic_summary_target_count"] = 3
		obsolete = q.workflowStartBackground("thread_topics.requested", "thread_topics", str(thread, "id"), thread)
	})
	priorRequests := requests.Load()
	s.drainWorkflow(ctx, obsolete)
	policyJob(t, s, func(q *request) {
		if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", obsolete)["state"] != "CANCELLED" || requests.Load() != priorRequests {
			t.Fatal("persisted obsolete workflow reached the model")
		}
		thread := q.one("SELECT topic_summary_status,topic_summary_event_count FROM conversation_threads WHERE thread_external_id='synthetic-thread'")
		if thread["topic_summary_status"] != "READY" || num(thread, "topic_summary_event_count") != 4 {
			t.Fatal("obsolete workflow invalidated the current summary", thread)
		}
	})
}
