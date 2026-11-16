package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestFocusedTaskCompletionUsesCurrentOutgoingEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, direction, author, quote, taskThread string
		confidence                                 float64
		want                                       string
	}{
		{"completed_review", "OUTGOING", "owner@example.test", "Учебную сводку проверил, результат принимаю.", "review-thread", .99, "POSSIBLY_COMPLETED"},
		{"invented_quote", "OUTGOING", "owner@example.test", "Цитата, которой нет в письме", "review-thread", .99, "NEW"},
		{"other_thread", "OUTGOING", "owner@example.test", "Учебную сводку проверил, результат принимаю.", "unrelated-thread", .99, "NEW"},
		{"uncertain_completion", "OUTGOING", "owner@example.test", "Учебную сводку проверил, результат принимаю.", "review-thread", .1, "NEW"},
		{"incoming_report", "INCOMING", "peer@example.test", "Учебную сводку проверил, результат принимаю.", "review-thread", .99, "NEW"},
		{"quoted_history", "OUTGOING", "owner@example.test", "Учебную сводку проверил, результат принимаю.", "review-thread", .99, "NEW"},
		{"manually_completed", "OUTGOING", "owner@example.test", "Учебную сводку проверил, результат принимаю.", "review-thread", .99, "COMPLETED"},
		{"manually_cancelled", "OUTGOING", "owner@example.test", "Учебную сводку проверил, результат принимаю.", "review-thread", .99, "CANCELLED"},
		{"foreign_author", "OUTGOING", "outsider@example.test", "Учебную сводку проверил, результат принимаю.", "review-thread", .99, "NEW"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t)
			call(t, s, "POST", "/api/v1/admin/sources", M{"id": "action_mail", "label": "Synthetic action mail", "source_type": "imap", "enabled": false, "settings": M{"username": "owner@example.test"}}, 201)
			at := time.Now().UTC().Add(-time.Hour)
			original := M(call(t, s, "POST", "/api/v1/events", M{"source_id": "action_mail", "source_type": "imap", "external_id": "original", "thread_external_id": tc.taskThread, "event_type": "email", "direction": "INCOMING", "author": "peer@example.test", "participants": []M{{"address": "owner@example.test", "role": "to"}}, "body": "Проверь и прими учебную сводку.", "occurred_at": at.Format(time.RFC3339)}, 202).(map[string]any))
			var task M
			policyJob(t, s, func(q *request) {
				task = q.createTask(M{"title": "Проверить и принять учебную сводку", "status": "NEW", "priority": "NORMAL", "source_event_id": original["id"], "evidence": original["body"]})
			})
			if tc.name == "manually_completed" || tc.name == "manually_cancelled" {
				policyJob(t, s, func(q *request) { q.updateTask(task["id"], M{"status": tc.want}) })
			}
			body := "Учебную сводку проверил, результат принимаю."
			if tc.name == "quoted_history" {
				body = "Спасибо.\n\nFrom: peer@example.test\n" + body
			}

			event := M(call(t, s, "POST", "/api/v1/events", M{"source_id": "action_mail", "source_type": "imap", "external_id": "reply", "thread_external_id": "review-thread", "event_type": "email", "direction": tc.direction, "author": tc.author, "participants": []M{{"address": tc.author, "role": "from"}, {"address": "peer@example.test", "role": "to"}}, "body": body, "occurred_at": at.Add(time.Minute).Format(time.RFC3339)}, 202).(map[string]any))
			model := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, 200, M{"message": M{"content": string(workflowJSON(M{"tasks": []M{}, "completion_candidates": []M{{"task_id": task["id"], "confidence": tc.confidence, "evidence": tc.quote}}}))}})
			}))
			t.Cleanup(model.Close)
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": model.URL, "model": "synthetic-mail-actions"}}}, 200)
			policyJob(t, s, func(q *request) {
				q.completeTaskExtraction(q.get("communication_events", event["id"]))
				if got := q.get("tasks", task["id"])["status"]; got != tc.want {
					t.Errorf("task status=%v, want %s", got, tc.want)
				}
			})
		})
	}
}

func TestFocusedOutgoingCommitmentPersistsPersonalTask(t *testing.T) {
	testFocusedPersonalTaskWithoutDeadline(t, "OUTGOING", "Никита, учебную сводку я подготовлю сам. Тебе ничего делать не нужно.")
}

func TestFocusedIncomingTaskKeepsAbsentDeadline(t *testing.T) {
	testFocusedPersonalTaskWithoutDeadline(t, "INCOMING", "Подготовь учебную сводку и пришли таблицу задержек и причин.")
}

func testFocusedPersonalTaskWithoutDeadline(t *testing.T, direction, body string) {
	t.Helper()
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "self_mail", "label": "Synthetic mail", "source_type": "imap", "enabled": false, "settings": M{"username": "owner@example.test"}}, 201)
	author := "owner@example.test"
	participants := []M{{"address": "owner@example.test", "role": "from"}, {"address": "peer@example.test", "role": "to"}}
	wantProperties := 2
	if direction == "INCOMING" {
		author, wantProperties = "peer@example.test", 1
		participants[0]["role"], participants[1]["role"] = "to", "from"
	}

	event := M(call(t, s, "POST", "/api/v1/events", M{"source_id": "self_mail", "source_type": "imap", "external_id": "promise", "thread_external_id": "promise-thread", "event_type": "email", "direction": direction, "author": author, "participants": participants, "body": body, "occurred_at": time.Now().UTC().Format(time.RFC3339)}, 202).(map[string]any))
	model := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input M
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
		}
		if len(obj(obj(input, "format"), "properties")) != wantProperties {
			t.Error("focused action contract was not selected")
		}
		writeJSON(w, 200, M{"message": M{"content": string(workflowJSON(M{"tasks": []M{{"title": "Подготовить учебную сводку", "assignee": "user", "assignee_address": "owner@example.test", "assignment_evidence": body, "evidence": body, "confidence": .99, "due_at": nil}}, "completion_candidates": []M{}}))}})
	}))
	t.Cleanup(model.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": model.URL, "model": "synthetic-commitment"}}}, 200)
	policyJob(t, s, func(q *request) {
		q.completeTaskExtraction(q.get("communication_events", event["id"]))
		tasks := q.rows("SELECT * FROM tasks")
		if len(tasks) != 1 {
			t.Fatalf("personal tasks=%d, want 1", len(tasks))
		}
		if tasks[0]["due_at"] != nil || tasks[0]["source_event_id"] != event["id"] {
			t.Fatal("invented deadline or lost provenance")
		}
		if len(q.rows("SELECT id FROM delegations")) != 0 {
			t.Fatal("personal promise became delegation")
		}
	})
}

func TestOutgoingTaskActionsConstrainCompletionReferences(t *testing.T) {
	for _, ids := range [][]M{nil, {{"id": "known-task"}}} {
		var schema M
		check(json.Unmarshal(generationSchema("OutgoingTaskActions", M{"active_tasks_in_thread": ids}), &schema))
		if len(ids) == 0 {
			if limit := obj(obj(schema, "properties"), "completion_candidates"); limit["maxItems"] == nil || num(limit, "maxItems") != 0 {
				t.Fatal("completion allowed without known tasks")
			}
		} else {
			allowed := stringsArray(obj(obj(obj(obj(schema, "$defs"), "CompletionCandidate"), "properties"), "task_id")["enum"])
			if len(allowed) != 1 || allowed[0] != "known-task" {
				t.Fatal("unknown completion IDs allowed", allowed)
			}
		}
	}
}
