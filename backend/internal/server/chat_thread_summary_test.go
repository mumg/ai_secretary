package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestChatHistoryBackfillIsOneWholeConversationBeforeLiveArrivals(t *testing.T) {
	s := testServer(t)
	plugin := M(call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_chat_summary", "label": "Synthetic chat source", "permissions": []string{"conversations.write"}}, 201).(map[string]any))
	source := str(plugin, "source_id")
	secret := str(plugin, "secret")
	id := str(plugin, "id")
	added := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	policyJob(t, s, func(q *request) { q.exec("UPDATE communication_sources SET created_at=$2 WHERE id=$1", source, added) })
	var calls atomic.Int32
	var seen []M
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		check(json.NewDecoder(r.Body).Decode(&payload))
		messages := payload["messages"].([]any)
		var input M
		check(json.Unmarshal([]byte(messages[1].(map[string]any)["content"].(string)), &input))
		if strings.Contains(str(M(messages[0].(map[string]any)), "content"), "previous_topics") {
			t.Error("old incremental topic prompt used")
		}
		if input["previous_topics"] != nil || input["previous_overview"] != nil {
			t.Error("step-by-step topic state sent")
		}
		seen = append(seen, input)
		calls.Add(1)
		writeJSON(w, 200, M{"message": M{"content": string(workflowJSON(M{"summary": fmt.Sprintf("Whole conversation: %d messages", len(workflowRecords(input["messages"]))+len(workflowRecords(input["context_messages"]))), "tasks": []M{}}))}})
	}))
	defer up.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": up.URL, "model": "synthetic-summary"}}}, 200)
	status := func(nonce, state string) {
		signedPluginPathCall(t, s, id, secret, nonce, "status", M{"status": state}, 200)
	}
	status("synthetic_history_busy_01", "BUSY")
	records := make([]M, 160)
	for i := range records {
		records[i] = M{"external_id": fmt.Sprintf("synthetic-history-%03d", i), "thread_external_id": "synthetic-chat", "subject": "Synthetic discussion", "body": fmt.Sprintf("Neutral original message %03d. %s", i, strings.Repeat("fragment ", 20)), "occurred_at": added.Add(time.Duration(i-200) * time.Minute).Format(time.RFC3339)}
	}
	send := func(nonce string, records []M) {
		signedPluginCall(t, s, id, secret, nonce, M{"messages": records}, 202)
	}
	send("synthetic_history_messages_01", records[:100])
	if s.processEvent(t.Context()) || s.processThreadTopics(t.Context()) || calls.Load() != 0 {
		t.Fatal("partial initial history reached the model")
	}
	status("synthetic_history_failed_01", "ERROR")
	if s.processThreadTopics(t.Context()) {
		t.Fatal("failed incomplete backfill was analyzed")
	}
	status("synthetic_history_retry_01", "BUSY")
	send("synthetic_history_messages_02", records[100:])
	live := M{"external_id": "synthetic-live", "thread_external_id": "synthetic-chat", "subject": "Synthetic discussion", "body": "A new decision after source creation.", "occurred_at": added.Add(time.Minute).Format(time.RFC3339)}
	send("synthetic_history_live_01", []M{live})
	status("synthetic_history_complete_01", "OK")
	if !s.processThreadTopics(t.Context()) || calls.Load() != 1 {
		t.Fatal("history was not one model request", calls.Load())
	}
	first := seen[0]["messages"].([]any)
	if len(first) != 160 || !boolean(seen[0], "initial_history") {
		t.Fatal("incorrect backfill snapshot", len(first), seen[0]["initial_history"])
	}
	for i, value := range first {
		if str(M(value.(map[string]any)), "body") != str(records[i], "body") {
			t.Fatal("message lost, truncated or reordered", i)
		}
	}
	if s.processEvent(t.Context()) {
		t.Fatal("a live chat message entered per-message processing")
	}
	if !s.processThreadTopics(t.Context()) || calls.Load() != 2 {
		t.Fatal("live arrivals did not reconsider the conversation")
	}
	if len(workflowRecords(seen[1]["messages"])) != 1 || len(workflowRecords(seen[1]["context_messages"])) != 160 || boolean(seen[1], "initial_history") {
		t.Fatal("live update did not read the whole chat")
	}
	if s.processThreadTopics(t.Context()) || calls.Load() != 2 {
		t.Fatal("unchanged conversation analyzed again")
	}
	s.Version = "99.1.1"
	policyJob(t, s, func(q *request) {
		q.exec("UPDATE conversation_threads SET title='Renamed synthetic chat',updated_at=now() WHERE source_id=$1", source)
	})
	if s.processThreadTopics(t.Context()) {
		t.Fatal("release or title change reanalyzed the chat")
	}
	send("synthetic_history_replay_01", records[:100])
	send("synthetic_history_replay_02", append(records[100:], live))
	if s.processThreadTopics(t.Context()) {
		t.Fatal("duplicate import reanalyzed the chat")
	}
	policyJob(t, s, func(q *request) {
		thread := q.one("SELECT * FROM conversation_threads WHERE source_id=$1", source)
		if thread["summary"] != "Whole conversation: 161 messages" || thread["topic_summary_status"] != "READY" || len(thread["topic_changes"].([]any)) != 0 || len(thread["topics"].([]any)) != 0 {
			t.Fatal("not a single whole-chat summary", thread["summary"])
		}
		if len(q.rows("SELECT id FROM communication_events WHERE source_id=$1 AND analysis_state<>'COMPLETED'", source)) != 0 {
			t.Fatal("snapshot messages left pending")
		}
		if len(q.rows("SELECT id FROM wf_runs")) != 0 {
			t.Fatal("chat processing created workflows")
		}
		if len(q.rows("SELECT id FROM tasks")) != 0 {
			t.Fatal("summary created unsupported tasks")
		}
	})
}

func TestNewChatMessageDuringSummaryRemainsPendingForNextWholePass(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_chat", "label": "Synthetic chat", "source_type": "imap", "enabled": false}, 201)
	add := func(external, body string) {
		policyJob(t, s, func(q *request) {
			event := q.createEvent(M{"source_id": "synthetic_chat", "source_type": "plugin", "event_type": "message", "external_id": external, "thread_external_id": "synthetic-thread", "body": body, "subject": "Synthetic conversation", "occurred_at": time.Now().Add(-time.Hour), "content_hash": external})
			q.rebuildThread(event, M{})
		})
	}
	add("first", "Initial neutral message.")
	var count atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if count.Add(1) == 1 {
			add("late", "A late neutral message.")
		}
		writeJSON(w, 200, M{"message": M{"content": `{"summary":"Synthetic full summary","tasks":[]}`}})
	}))
	defer up.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": up.URL, "model": "synthetic-summary"}}}, 200)
	if !s.processThreadTopics(context.Background()) {
		t.Fatal("first chat snapshot not processed")
	}
	policyJob(t, s, func(q *request) {
		if q.one("SELECT analysis_state FROM communication_events WHERE external_id='late'")["analysis_state"] != "PENDING" {
			t.Fatal("late message was falsely marked analyzed")
		}
	})
	if !s.processThreadTopics(context.Background()) || count.Load() != 2 || s.processThreadTopics(context.Background()) {
		t.Fatal("late arrival lost or summary repeated", count.Load())
	}
}

func TestSlowChatSummarySurvivesWatchdogRecovery(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_slow_summary", "label": "Synthetic slow conversation", "source_type": "imap", "enabled": false}, 201)
	var threadID string
	policyJob(t, s, func(q *request) {
		event := q.createEvent(M{"source_id": "synthetic_slow_summary", "source_type": "plugin", "event_type": "message", "external_id": "synthetic-slow-message", "thread_external_id": "synthetic-slow-thread", "body": "Neutral discussion with a long model response.", "subject": "Synthetic slow discussion", "occurred_at": time.Now().Add(-time.Hour), "content_hash": "synthetic-stable-body"})
		q.rebuildThread(event, M{})
		threadID = str(q.one(`SELECT id FROM conversation_threads WHERE source_id='synthetic_slow_summary'`), "id")
	})
	var calls atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		// Simulate the watchdog's real age threshold without a minute-long test.
		policySQL(t, s, `UPDATE conversation_threads SET updated_at=now()-interval '2 minutes' WHERE id=$1`, threadID)
		watchdogTestJob(t, s, func(q *request) {
			if n := q.recoverWatchdogClaims(); n != 0 {
				t.Error("watchdog reclaimed the live summary", n)
			}
			if q.one(`SELECT topic_summary_status FROM conversation_threads WHERE id=$1`, threadID)["topic_summary_status"] != "PROCESSING" {
				t.Error("active summary claim was reset")
			}
		})
		writeJSON(w, 200, M{"message": M{"content": `{"summary":"Synthetic completed summary","tasks":[]}`}})
	}))
	defer up.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": up.URL, "model": "synthetic-slow-model"}}}, 200)
	s.processThreadTopics(t.Context())
	policyJob(t, s, func(q *request) {
		thread := q.one(`SELECT * FROM conversation_threads WHERE id=$1`, threadID)
		if thread["topic_summary_status"] != "READY" || thread["summary"] != "Synthetic completed summary" {
			t.Error("successful model result was discarded", thread["topic_summary_status"])
		}
	})
	if s.processThreadTopics(t.Context()) || calls.Load() != 1 {
		t.Fatal("unchanged successful snapshot repeated", calls.Load())
	}
	// A crashed owner releases its advisory lock and must still be recoverable.
	policySQL(t, s, `UPDATE conversation_threads SET topic_summary_status='PROCESSING',topic_summary_attempts=2,updated_at=now()-interval '2 minutes' WHERE id=$1`, threadID)
	watchdogTestJob(t, s, func(q *request) {
		if n := q.recoverWatchdogClaims(); n != 1 {
			t.Error("abandoned summary not recovered", n)
		}
		thread := q.one(`SELECT * FROM conversation_threads WHERE id=$1`, threadID)
		if thread["topic_summary_status"] != "PENDING" || num(thread, "topic_summary_attempts") != 1 {
			t.Error("orphan recovery lost the retry budget")
		}
	})
}

func TestWholeChatSummaryTasksKeepVerifiedSourceAndFilters(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_task_chat", "label": "Synthetic tasks", "source_type": "imap", "enabled": false, "settings": M{"username": "owner@example.test", "initial_assignment_days": 30}}, 201)
	added := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	var event, filtered, completionEvent, task M
	policyJob(t, s, func(q *request) {
		q.exec("UPDATE communication_sources SET created_at=$1 WHERE id='synthetic_task_chat'", added)
		q.exec(`UPDATE system_settings SET payload=jsonb_set(payload::jsonb,'{identity}','{"names":["Вымышленный Пользователь"]}') WHERE id=1`)
		event = q.createEvent(M{"source_id": "synthetic_task_chat", "source_type": "plugin", "event_type": "message", "external_id": "synthetic-assignment", "thread_external_id": "synthetic-tasks", "direction": "INCOMING", "author": "colleague@example.test", "participants": []M{{"name": "Вымышленный Пользователь", "address": "owner@example.test", "role": "to"}}, "body": "Вымышленный Пользователь, подготовьте нейтральный отчёт.", "subject": "Synthetic tasks", "occurred_at": added.Add(-time.Hour), "content_hash": "synthetic-task"})
		q.rebuildThread(event, M{})
		task = q.createTask(M{"title": "Existing synthetic completion", "source_event_id": event["id"], "status": "IN_PROGRESS"})
		completionEvent = q.createEvent(M{"source_id": "synthetic_task_chat", "source_type": "plugin", "event_type": "message", "external_id": "synthetic-completion", "thread_external_id": "synthetic-tasks", "direction": "OUTGOING", "author": "owner@example.test", "body": "Готово.", "subject": "Synthetic tasks", "occurred_at": added.Add(-time.Minute), "content_hash": "synthetic-completion"})
		q.rebuildThread(completionEvent, M{})
		filtered = q.createEvent(M{"source_id": "synthetic_task_chat", "source_type": "plugin", "event_type": "message", "external_id": "synthetic-auto", "thread_external_id": "synthetic-tasks", "body": "EXCLUDED SYNTHETIC CONTENT", "subject": "Automatic reply: Synthetic", "occurred_at": added.Add(-time.Hour), "content_hash": "synthetic-auto"})
		q.rebuildThread(filtered, M{})
		q.createTask(M{"title": "Existing excluded task", "source_event_id": filtered["id"], "status": "IN_PROGRESS", "evidence": "EXCLUDED SYNTHETIC CONTENT"})
	})
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		check(json.NewDecoder(r.Body).Decode(&payload))
		if strings.Contains(string(workflowJSON(payload)), "EXCLUDED SYNTHETIC CONTENT") {
			t.Error("filtered message reached model")
		}
		if answerSyntheticTaskReview(w, payload) {
			return
		}
		candidate := M{"title": "Подготовить нейтральный отчёт", "description": "Подготовить нейтральный отчёт по явному поручению.", "assignee": "user", "assignee_address": "owner@example.test", "assignment_evidence": "Вымышленный Пользователь, подготовьте нейтральный отчёт.", "evidence": "подготовьте нейтральный отчёт.", "confidence": 0.99, "priority": "NORMAL"}
		writeJSON(w, 200, M{"message": M{"content": string(workflowJSON(M{"summary": "В переписке поручено подготовить нейтральный отчёт.", "tasks": []M{{"message_ids": []string{str(event, "external_id")}, "evidence": []M{{"message_id": event["external_id"], "quote": candidate["evidence"]}}, "task": candidate}, {"message_ids": []string{"unknown-message"}, "evidence": []M{{"message_id": "unknown-message", "quote": candidate["evidence"]}}, "task": candidate}, {"message_ids": []string{str(filtered, "external_id")}, "evidence": []M{{"message_id": filtered["external_id"], "quote": candidate["evidence"]}}, "task": candidate}}, "completion_candidates": []M{{"task_id": task["id"], "message_id": completionEvent["external_id"], "evidence": "Готово.", "confidence": 0.99}}}))}})
	}))
	defer up.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": up.URL, "model": "synthetic-task-summary"}}}, 200)
	if !s.processThreadTopics(t.Context()) {
		t.Fatal("chat not summarized")
	}
	policyJob(t, s, func(q *request) {
		tasks := q.rows("SELECT * FROM tasks WHERE source_event_id=$1 AND id<>$2", event["id"], task["id"])
		if len(tasks) != 1 || tasks[0]["source_event_id"] != event["id"] || tasks[0]["evidence"] != "подготовьте нейтральный отчёт." {
			t.Fatal("task source not preserved", len(tasks))
		}
		if q.get("tasks", task["id"])["status"] != "POSSIBLY_COMPLETED" {
			t.Fatal("whole-chat analysis lost completion handling", q.get("tasks", task["id"])["status"])
		}
		if q.get("communication_events", filtered["id"])["analysis_state"] != "IGNORED" {
			t.Fatal("source filter ignored")
		}
	})
}

func TestWholeChatMigrationRetiresOldGraphsWithoutChangingTasksOrMail(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_legacy_chats", "label": "Synthetic history", "source_type": "imap", "enabled": false}, 201)
	var chatRun, mailRun, threadRun string
	var before string
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		q.createEvent(M{"source_id": "synthetic_legacy_chats", "source_type": "plugin", "event_type": "message", "external_id": "synthetic-orphan", "body": "Orphan synthetic content", "content_hash": "synthetic-orphan", "occurred_at": time.Now().Add(-time.Hour)})
		for _, kind := range []string{"message", "email"} {
			event := q.createEvent(M{"source_id": "synthetic_legacy_chats", "source_type": "plugin", "event_type": kind, "external_id": "synthetic-" + kind, "thread_external_id": "synthetic-" + kind, "body": "Original synthetic content", "subject": "Synthetic old history", "content_hash": "synthetic-" + kind, "occurred_at": time.Now().Add(-time.Hour), "analysis_state": "PROCESSING"})
			q.rebuildThread(event, M{})
			def := q.workflowDefinition("builtin.events")
			run := q.workflowStart(def, workflowDecode(def["graph"]), "step-0", workflowEventEnvelope(event), "synthetic-legacy-"+kind, "live", "event", str(event, "id"), "", nil)
			if kind == "message" {
				chatRun = str(run, "id")
				q.createTask(M{"title": "Existing synthetic user work", "source_event_id": event["id"], "status": "IN_PROGRESS"})
			} else {
				mailRun = str(run, "id")
			}
		}
		thread := q.one("SELECT * FROM conversation_threads WHERE thread_external_id='synthetic-message'")
		threadRun = q.workflowStartBackground("thread_topics.requested", "thread_topics", str(thread, "id"), thread)
		before = hash(q.rows("SELECT id,title,status,source_event_id FROM tasks ORDER BY id"))
	})
	migration := must(os.ReadFile(filepath.Join("..", "store", "migrations", "0094.sql")))
	policyJob(t, s, func(q *request) {
		q.exec(string(migration))
		if len(q.rows("SELECT id FROM conversation_threads WHERE thread_external_id='synthetic-orphan'")) != 1 {
			t.Fatal("orphan chat was not recovered")
		}
		if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", chatRun)["state"] != "CANCELLED" || q.wfOne("SELECT state FROM wf_runs WHERE id=$1", threadRun)["state"] != "CANCELLED" {
			t.Fatal("legacy chat graphs remain active")
		}
		if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", mailRun)["state"] != "PENDING" {
			t.Fatal("migration retired mail processing")
		}
		if hash(q.rows("SELECT id,title,status,source_event_id FROM tasks ORDER BY id")) != before {
			t.Fatal("migration changed existing tasks")
		}
		if len(q.rows("SELECT id FROM communication_events WHERE body='Original synthetic content'")) != 2 {
			t.Fatal("migration changed source messages")
		}
	})
}

func TestRawAPIChatMessageGetsConversationWithoutIndividualWorkflow(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_legacy_api", "label": "Synthetic API source", "source_type": "imap", "enabled": false}, 201)
	var calls atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		writeJSON(w, 200, M{"message": M{"content": `{"summary":"Synthetic API conversation","tasks":[]}`}})
	}))
	defer up.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": up.URL, "model": "synthetic-api-summary"}}}, 200)
	event := M(call(t, s, "POST", "/api/v1/events", M{"source_id": "synthetic_legacy_api", "source_type": "plugin", "external_id": "synthetic-api-message", "body": "Synthetic content from the event API.", "occurred_at": time.Now().Add(-time.Minute).Format(time.RFC3339)}, 202).(map[string]any))
	if event["thread_external_id"] != "synthetic-api-message" {
		t.Fatal("API chat not assigned to a conversation")
	}
	if s.processEvent(t.Context()) || !s.processThreadTopics(t.Context()) || calls.Load() != 1 {
		t.Fatal("API chat did not use whole-conversation processing", calls.Load())
	}
}
