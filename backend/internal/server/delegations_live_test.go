//go:build live_llm

package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// These tests use the real event worker, selected live LLM connection and
// disposable testServer schema. Every person, address and subject is fictional.
func liveDelegationServer(t *testing.T) *Server {
	t.Helper()
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"identity": M{"names": []string{"Роман Тестов"}}, "server": M{"timezone": "Europe/Moscow"}}}, 200)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "live_mail", "label": "Synthetic delegation mail", "source_type": "imap", "enabled": false, "settings": M{"username": "owner@example.test", "initial_assignment_days": 30}}, 201)
	call(t, s, "PUT", "/api/v1/relationships", M{"managers": []M{}, "reports": []M{{"name": "Никита Учебнов", "emails": []string{"nikita@example.test"}}, {"name": "Вера Примерова", "emails": []string{"vera@example.test"}}}}, 200)
	return s
}

func liveDelegationMail(t *testing.T, s *Server, thread, direction, kind, author, body string, at time.Time) M {
	t.Helper()
	people := []M{{"name": "Роман Тестов", "address": "owner@example.test", "role": "to"}, {"name": "Никита Учебнов", "address": "nikita@example.test", "role": "cc"}, {"name": "Вера Примерова", "address": "vera@example.test", "role": "cc"}}
	for _, person := range people {
		if strings.Contains(author, str(person, "address")) {
			person["role"] = "from"
		} else if direction == "OUTGOING" {
			person["role"] = "to"
		}
	}
	return M(call(t, s, "POST", "/api/v1/events", M{"source_id": "live_mail", "source_type": "imap", "external_id": newID(), "thread_external_id": thread, "event_type": kind, "direction": direction, "subject": "Учебный отчёт по поставкам", "author": author, "participants": people, "body": body, "occurred_at": at.Format(time.RFC3339)}, 202).(map[string]any))
}

func liveDelegationProcess(t *testing.T, s *Server, event M, label string) M {
	t.Helper()
	started := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	for ctx.Err() == nil {
		// Focused extraction of an earlier message intentionally blocks the next
		// message. Exercise both normal workers, like the app supervisor does.
		worked := s.processTaskExtraction(ctx)
		if s.processEvent(ctx) {
			worked = true
		}
		if s.processTaskExtraction(ctx) {
			worked = true
		}
		var state M
		artifactTestJob(t, s, func(q *request) { state = q.get("communication_events", event["id"]) })
		focused := str(obj(obj(state, "analysis_result"), "task_extraction"), "status")
		if state["analysis_state"] == "FAILED" || state["analysis_state"] == "COMPLETED" && focused != "PENDING" {
			break
		}
		if !worked {
			select {
			case <-ctx.Done():
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	var result M
	artifactTestJob(t, s, func(q *request) {
		row := q.get("communication_events", event["id"])
		result = M{"event": pick(row, "id", "analysis_state", "analysis_error", "analysis_result"), "delegations": q.rows("SELECT id,title,description,expected_result,assignee_name,assignee_email,status,due_at,evidence,source_event_id FROM delegations ORDER BY created_at"), "tasks": q.rows("SELECT id,title,description,status,due_at,evidence,source_event_id FROM tasks ORDER BY created_at")}
	})
	result["seconds"] = time.Since(started).Seconds()
	journeyArtifact(t, label, result)
	if state := obj(result, "event"); state["analysis_state"] != "COMPLETED" {
		t.Fatalf("event was not completed: state=%v error=%v", state["analysis_state"], state["analysis_error"])
	}
	if focused := obj(obj(obj(result, "event"), "analysis_result"), "task_extraction"); str(focused, "status") != "" && focused["status"] != "COMPLETED" {
		t.Fatal("focused extraction was not completed", focused)
	}
	t.Logf("%s: completed in %.1fs, delegations=%d tasks=%d", label, num(result, "seconds"), len(workflowRecords(result["delegations"])), len(workflowRecords(result["tasks"])))
	return result
}

func TestLiveDelegationExtraction(t *testing.T) {
	zone := must(time.LoadLocation("Europe/Moscow"))
	due := time.Now().In(zone).AddDate(0, 0, 1)
	due = time.Date(due.Year(), due.Month(), due.Day(), 16, 0, 0, 0, zone)
	type scenario struct {
		id, direction, kind, author, body string
		assignees                         []string
		tasks                             int
		due                               *time.Time
	}
	cases := []scenario{
		{id: "direct_request_deadline", body: fmt.Sprintf("Никита, подготовь учебный отчёт по поставкам к %s в 16:00 по Москве. Результат пришли таблицей с задержками и причинами.", due.Format("02.01.2006")), assignees: []string{"nikita@example.test"}, due: &due},
		{id: "polite_request_no_deadline", body: "Никита, можешь, пожалуйста, подготовить учебный отчёт по поставкам? Нужна таблица задержек и причин.", assignees: []string{"nikita@example.test"}},
		{id: "two_assignees", body: "Никита, подготовь учебный отчёт по поставкам. Вера, проверь причины задержек и пришли отдельную сводку.", assignees: []string{"nikita@example.test", "vera@example.test"}},
		{id: "mention_only", body: "Учебный отчёт по поставкам подготовлен по требованиям, которые прислал Никита. Для информации, новых действий не требуется."},
		{id: "completion_notice", body: "Никита, спасибо, учебный отчёт по поставкам уже готов. Данные направлены в архив."},
		{id: "old_quote_only", body: "Спасибо, вопрос закрыт.\n\nFrom: owner@example.test\nНикита, подготовь учебный отчёт по поставкам."},
		{id: "self_promise", body: "Никита, учебный отчёт по поставкам я подготовлю сам. Тебе ничего делать не нужно.", tasks: 1},
		{id: "incoming_for_owner", direction: "INCOMING", author: "Вера Примерова <vera@example.test>", body: "Роман, подготовь учебный отчёт по поставкам и пришли таблицу задержек и причин.", tasks: 1},
		{id: "incoming_for_other", direction: "INCOMING", author: "Вера Примерова <vera@example.test>", body: "Никита, подготовь учебный отчёт по поставкам. Роман, тебе только для информации, действий не требуется."},
		{id: "meeting_user_assigner", direction: "INCOMING", kind: "meeting_transcript", author: "organizer@example.test", body: "00:00:01 · Роман Тестов\nНикита Учебнов, подготовь учебный отчёт по поставкам и пришли таблицу задержек.\n00:00:15 · Никита Учебнов\nХорошо, беру в работу.", assignees: []string{"nikita@example.test"}},
		{id: "meeting_other_assigner", direction: "INCOMING", kind: "meeting_transcript", author: "organizer@example.test", body: "00:00:01 · Вера Примерова\nНикита Учебнов, подготовь учебный отчёт по поставкам.\n00:00:15 · Никита Учебнов\nХорошо, беру в работу.\n00:00:22 · Роман Тестов\nСпасибо за информацию, у меня новых поручений нет."},
		{id: "minutes_other_assigner", direction: "INCOMING", author: "organizer@example.test", body: "Итоги учебной встречи. Вера Примерова поручила Никите Учебнову подготовить учебный отчёт по поставкам. Роман Тестов присутствовал как наблюдатель, поручений не давал и задач не получал."},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			s := liveDelegationServer(t)
			if tc.direction == "" {
				tc.direction = "OUTGOING"
			}
			if tc.kind == "" {
				tc.kind = "email"
			}
			if tc.author == "" {
				tc.author = "Роман Тестов <owner@example.test>"
			}
			event := liveDelegationMail(t, s, tc.id, tc.direction, tc.kind, tc.author, tc.body, time.Now().UTC().Add(-time.Minute))
			result := liveDelegationProcess(t, s, event, "delegation-"+tc.id)
			rows := workflowRecords(result["delegations"])
			if len(rows) != len(tc.assignees) || len(workflowRecords(result["tasks"])) != tc.tasks {
				t.Errorf("incorrect result counts: delegations=%d want=%d tasks=%d want=%d", len(rows), len(tc.assignees), len(workflowRecords(result["tasks"])), tc.tasks)
			}
			found := stringSet{}
			for _, row := range rows {
				found[str(row, "assignee_email")] = true
				action := strings.ReplaceAll(strings.ToLower(str(row, "title")+" "+str(row, "description")+" "+str(row, "expected_result")), "ё", "е")
				terms := []string{"отчет", "постав"}
				if row["assignee_email"] == "vera@example.test" {
					terms = []string{"причин", "задерж"}
				}
				for _, term := range terms {
					if !strings.Contains(action, term) {
						t.Errorf("assignee %v lost the assigned action or result: missing %q", row["assignee_email"], term)
					}
				}
				if row["source_event_id"] != event["id"] || str(row, "evidence") == "" || !strings.Contains(clean(tc.body), clean(str(row, "evidence"))) || str(row, "expected_result") == "" {
					t.Error("delegation lost its source, exact evidence or expected result", row)
				}
				actual := timestamp(row["due_at"])
				if tc.due == nil && actual != nil || tc.due != nil && (actual == nil || !actual.Equal(*tc.due)) {
					t.Errorf("deadline differs from the source: got=%v want=%v", actual, tc.due)
				}
			}
			for _, email := range tc.assignees {
				if !found[email] {
					t.Error("missing or wrong assignee", email)
				}
			}
			for _, task := range workflowRecords(result["tasks"]) {
				if task["source_event_id"] != event["id"] || str(task, "evidence") == "" || !strings.Contains(clean(tc.body), clean(str(task, "evidence"))) || task["due_at"] != nil {
					t.Error("personal task lost its source or invented a deadline", task)
				}
			}
		})
	}
}

func TestLiveDelegationLifecycle(t *testing.T) {
	s := liveDelegationServer(t)
	base := time.Now().UTC().Add(-time.Hour)
	first := liveDelegationMail(t, s, "lifecycle", "OUTGOING", "email", "Роман Тестов <owner@example.test>", "Никита, подготовь учебный отчёт по поставкам. Результат пришли таблицей задержек и причин.", base)
	result := liveDelegationProcess(t, s, first, "lifecycle-1-assigned")
	rows := workflowRecords(result["delegations"])
	if len(rows) != 1 || rows[0]["assignee_email"] != "nikita@example.test" {
		t.Fatal("initial delegation missing or assigned incorrectly", rows)
	}
	if len(workflowRecords(result["tasks"])) != 0 {
		t.Error("outgoing delegation created a personal task")
	}
	id := str(rows[0], "id")
	// Replay the same real domain stages; normal checkpoint rules still apply.
	artifactTestJob(t, s, func(q *request) { q.analyzeEvent(q.get("communication_events", first["id"])) })
	artifactTestJob(t, s, func(q *request) {
		if len(q.rows("SELECT id FROM delegations")) != 1 || len(q.rows("SELECT id FROM delegation_history WHERE delegation_id=$1", id)) != 1 {
			t.Error("replaying the original event duplicated the record or its history")
		}
	})
	for i, step := range []struct{ label, direction, author, body, email, status string }{
		{"mention", "INCOMING", "Никита Учебнов <nikita@example.test>", "Обсудил учебный отчёт по поставкам с Верой Примеровой. Сам продолжаю подготовку таблицы.", "nikita@example.test", ""},
		{"transfer", "INCOMING", "Никита Учебнов <nikita@example.test>", "Передал подготовку учебного отчёта по поставкам Вере Примеровой, она теперь отвечает за результат.", "vera@example.test", ""},
		{"submitted", "INCOMING", "Вера Примерова <vera@example.test>", "Учебный отчёт по поставкам готов, таблицу задержек и причин направила. Прошу принять результат.", "vera@example.test", "IN_REVIEW"},
		{"accepted", "OUTGOING", "Роман Тестов <owner@example.test>", "Результат проверил и принимаю. Поручение по подготовке учебного отчёта по поставкам выполнено.", "vera@example.test", "COMPLETED"},
	} {
		event := liveDelegationMail(t, s, "lifecycle", step.direction, "email", step.author, step.body, base.Add(time.Duration(i+1)*time.Minute))
		result := liveDelegationProcess(t, s, event, "lifecycle-"+step.label)
		rows := workflowRecords(result["delegations"])
		tasks := workflowRecords(result["tasks"])
		wantTasks := 0
		if step.label == "submitted" || step.label == "accepted" {
			// An explicit request to accept the result is a real review task.
			wantTasks = 1
		}
		if len(tasks) != wantTasks {
			t.Errorf("%s: personal tasks=%d want=%d", step.label, len(tasks), wantTasks)
		}
		if step.label == "accepted" && len(tasks) == 1 && tasks[0]["status"] != "POSSIBLY_COMPLETED" {
			t.Errorf("explicit acceptance left the personal review task at %v; want POSSIBLY_COMPLETED", tasks[0]["status"])
		}
		if len(rows) != 1 || rows[0]["id"] != id {
			t.Fatalf("%s created or lost an existing delegation", step.label)
		}
		if step.status == "" && rows[0]["status"] != "ASSIGNED" && rows[0]["status"] != "IN_PROGRESS" {
			t.Errorf("%s prematurely submitted or closed the delegation: %v", step.label, rows[0]["status"])
		}
		if rows[0]["assignee_email"] != step.email || step.status != "" && rows[0]["status"] != step.status {
			t.Errorf("%s: assignee=%v status=%v; want assignee=%s status=%s", step.label, rows[0]["assignee_email"], rows[0]["status"], step.email, step.status)
		}
	}
}
