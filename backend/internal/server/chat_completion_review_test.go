package server

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDynamicChatBlockedCompletionChecksBlockerInsteadOfAchievement(t *testing.T) {
	s := testServer(t)
	var decisions, reviews atomic.Int32
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		decisions.Add(1)
		if len(workflowRecords(input["observations"])) == 0 {
			return M{"action": "call", "tool_id": "core.create_task", "arguments": M{"title": "Synthetic forbidden task"}}
		}
		return M{"action": "answer", "answer": "Задача не создана: действие запрещено действующими правилами.", "completion": M{"status": "blocked", "basis": "Создание задачи запрещено действующими правилами."}}
	}, nil, func(M) any {
		// No permission flag: the request text grants none for task creation.
		return M{"faithful": true, "issues": []string{}, "permissions": []M{}}
	}, func(input M) any {
		reviews.Add(1)
		valid := input["review_mode"] == "blocked" && input["achievement_required"] == false && obj(obj(input, "proposed_decision"), "completion")["status"] == "blocked"
		obs := workflowRecords(input["observations"])
		denied := false
		for _, row := range obs {
			denied = denied || (row["status"] == "invalid_call" || row["status"] == "program_error") && strings.Contains(string(workflowJSON(row["error"])), "task_write")
		}
		valid = valid && denied
		return M{"valid": valid, "issues": []string{}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Создай синтетическую задачу"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 15)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || row["control_state"] == "PAUSED" || !strings.Contains(str(row, "answer"), "не создана") || decisions.Load() != 2 || reviews.Load() != 1 {
		t.Fatal("truthful blocked result was treated as failed achievement", row["status"], row["answer"], decisions.Load(), reviews.Load())
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS n FROM tasks`), "n") != 0 {
			t.Error("blocked action was executed")
		}
	})
}

func TestChatCompletionFeedbackRevisionRetiresOldIssuesOnce(t *testing.T) {
	agent := M{"stalled_turns": 2, "last_problem": "Synthetic old completion issue", "progress_warning": "Synthetic warning", "observations": []M{{"tool_id": "core.create_task", "status": "invalid_call", "error": "Synthetic preflight denial"}, {"status": "invalid_completion", "error": "Blocked must achieve the goal"}}}
	chatRefreshCompletionReview(agent)
	if len(workflowRecords(agent["observations"])) != 1 || agent["last_problem"] != nil || num(agent, "stalled_turns") != 0 {
		t.Fatal("old reviewer feedback survived its contract revision", agent)
	}
	agent["observations"] = append(workflowRecords(agent["observations"]), M{"status": "invalid_completion", "error": "Synthetic current evidence failure"})
	agent["stalled_turns"] = 2
	chatRefreshCompletionReview(agent)
	if len(workflowRecords(agent["observations"])) != 2 || num(agent, "stalled_turns") != 2 {
		t.Fatal("unchanged reviewer revision bypassed the no-progress guard")
	}
}

func TestChatCompletionRevisionRetiresOnlyUnstartedDuplicateErrors(t *testing.T) {
	args := M{"title": "Synthetic retry"}
	agent := M{"observations": []M{
		{"tool_id": "core.create_task", "arguments": args, "status": "invalid_call", "error": "Synthetic approval required"},
		{"tool_id": "core.create_task", "arguments": args, "status": "invalid_call", "error": "Повтор идентичного действия запрещён; используйте результат"},
		{"tool_id": "core.create_task", "arguments": args, "status": "COMPLETED", "result": M{"id": "synthetic-created-task"}},
		{"tool_id": "core.create_task", "arguments": args, "status": "invalid_call", "error": "Повтор идентичного действия запрещён; используйте результат"},
	}}
	chatRefreshCompletionReview(agent)
	obs := workflowRecords(agent["observations"])
	if len(obs) != 3 || obs[0]["error"] != "Synthetic approval required" || obs[1]["status"] != "COMPLETED" || obs[2]["status"] != "invalid_call" {
		t.Fatal("retirement lost actual attempts or retained a false duplicate error", obs)
	}
}

func TestDynamicChatRejectsHistoryAnswerWithoutCurrentEvidence(t *testing.T) {
	s := testServer(t)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Current synthetic title"}, 201).(map[string]any))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	policyJob(t, s, func(q *request) {
		q.insert("chat_requests", M{"session_id": session["id"], "query": "Прочитай название задачи", "answer": "Old synthetic title", "status": "COMPLETED", "context_valid": true})
	})
	var calls, reviews atomic.Int32
	chatWorkflowModel(t, s, func(input M) any {
		switch calls.Add(1) {
		case 1:
			if !strings.Contains(string(workflowJSON(input["history"])), "Old synthetic title") {
				t.Error("fixture did not reproduce the assistant-history contamination")
			}
			return M{"action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "core.context.refresh"}}
		case 2:
			return M{"action": "answer", "answer": "Old synthetic title"}
		case 3:
			obs := workflowRecords(input["observations"])
			if obs[len(obs)-1]["status"] != "invalid_completion" {
				t.Error("unsupported completion feedback was not persisted")
			}
			return M{"action": "call", "tool_id": "core.context.refresh", "arguments": M{}}
		default:
			return M{"action": "answer", "answer": "Current synthetic title"}
		}
	}, nil, nil, func(input M) any {
		reviews.Add(1)
		if input["history"] != nil {
			t.Error("old assistant prose was presented as completion evidence")
		}
		for _, message := range workflowRecords(input["user_messages"]) {
			if message["role"] != "user" {
				t.Error("assistant claims contaminated user authority")
			}
		}
		for _, obs := range workflowRecords(input["observations"]) {
			if obs["status"] == "COMPLETED" && obs["tool_id"] == "core.context.refresh" && strings.Contains(string(workflowJSON(obs["result"])), "Current synthetic title") {
				return M{"valid": true, "issues": []string{}}
			}
		}
		return M{"valid": false, "issues": []string{"Поиск каталога не прочитал актуальный объект. Прежний ответ не подтверждает новое выполнение."}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Заново прочитай актуальное название этой задачи инструментом"}, 202).(map[string]any))
	s.processChat(context.Background())
	for i := 0; reviews.Load() == 0 && i < 15; i++ {
		pumpToolWorkflow(t, s, 1)
	}
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 25)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || row["answer"] != "Current synthetic title" || reviews.Load() != 2 || calls.Load() != 4 {
		t.Fatal("old assistant answer escaped current-run verification", row["status"], row["answer"], calls.Load(), reviews.Load())
	}
}

func TestDynamicChatCompletionReviewChecksCurrentSlotFacts(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"server": M{"timezone": "Europe/Moscow"}}}, 200)
	id := newID()
	policyJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "synthetic_slot_calendar", "label": "Synthetic calendar", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": "https://calendar.example.test/ews", "primary_smtp_address": "synthetic@example.test"}})
		person := syntheticWorkingPerson("synthetic@example.test", syntheticWorkingHours(-180, "Weekday", 540, 1080))
		person["intervals"] = []M{{"start": "2026-10-30T12:30:00Z", "end": "2026-10-30T13:30:00Z", "status": "tentative"}}
		availability := M{"start": "2026-10-30T12:30:00Z", "end": "2026-10-30T13:30:00Z", "checked_at": time.Now().Format(time.RFC3339), "complete": true, "participants": []M{person}}
		q.wfExec(`INSERT INTO wf_sessions(id,view) VALUES($1,$2)`, "calendar-availability:"+id, workflowJSON(availability))
	})
	var calls, reviews atomic.Int32
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		switch calls.Add(1) {
		case 1:
			return M{"action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "core.calendar.common_slots"}}
		case 2:
			return M{"action": "call", "tool_id": "core.calendar.common_slots", "arguments": M{"availability_id": id, "duration_minutes": 60, "statuses": []string{"free", "tentative"}}}
		case 3:
			return M{"action": "answer", "answer": "Четверг, 30 октября 2026, 12:30–13:30 UTC. Полностью свободно."}
		default:
			return M{"action": "answer", "answer": "Пятница, 30 октября 2026, 15:30–16:30 (Europe/Moscow). Предварительная занятость."}
		}
	}, nil, nil, func(input M) any {
		reviews.Add(1)
		var slot M
		labelFound := false
		for _, obs := range workflowRecords(input["observations"]) {
			if obs["tool_id"] == "core.calendar.common_slots" && obs["status"] == "COMPLETED" {
				slot = workflowRecords(obj(obs, "result")["slots"])[0]
				for _, label := range workflowRecords(obs["calendar_dates"]) {
					labelFound = labelFound || label["date"] == "2026-10-30" && label["weekday"] == "пятница"
				}
			}
		}
		if !labelFound || slot["start"] != "2026-10-30T15:30:00+03:00" || slot["status"] != "tentative" {
			for _, row := range workflowRecords(input["observations"]) {
				if row["status"] == "program_error" {
					t.Log(row["error"])
				}
			}
			t.Errorf("reviewer has no server-computed date, local time or status: slot=%v labels_found=%t", slot, labelFound)
		}
		if strings.Contains(str(obj(input, "proposed_decision"), "answer"), "UTC") {
			return M{"valid": false, "issues": []string{"Сервер вернул пятницу и 15:30–16:30 Europe/Moscow, а не четверг и UTC. Статус tentative не означает полностью свободно."}}
		}
		return M{"valid": true, "issues": []string{}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай окна проверки " + id + " с фильтром free | tentative и сообщи дату, время и статус"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 30)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || !strings.Contains(str(row, "answer"), "Пятница") || strings.Contains(str(row, "answer"), "UTC") || reviews.Load() != 2 {
		t.Fatal("wrong calendar facts escaped completion verification", row["status"], row["answer"], reviews.Load())
	}
}

func TestDynamicChatUnverifiedCompletionHasBoundedRetries(t *testing.T) {
	s := testServer(t)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic object"}, 201).(map[string]any))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	var reviews atomic.Int32
	chatWorkflowModel(t, s, func(M) any {
		return M{"action": "answer", "answer": "Инструмент выполнен."}
	}, nil, nil, func(M) any {
		reviews.Add(1)
		return M{"valid": false, "issues": []string{"Нет результата требуемого вызова инструмента."}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Выполни инструмент чтения этой задачи"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 15)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	// Program mode may stop the unverified answer before or at the completion
	// review; either way it is paused with a bounded number of checks.
	if row["status"] != "PROCESSING" || row["control_state"] != "PAUSED" || reviews.Load() > 3 || str(row, "answer") != "" {
		t.Fatal("unverified completion bypassed the bounded guard", row["status"], row["control_state"], reviews.Load())
	}
}

func TestToolCalendarDatesAreComputedWithoutModelArithmetic(t *testing.T) {
	location := must(time.LoadLocation("Europe/Moscow"))
	labels := toolCalendarDates(M{"slots": []M{{"start": "2026-10-30T12:30:00Z", "end": "2026-10-30T13:30:00Z"}}, "body": "2026-10-29", "external_id": "2026-10-28", "created_at": "2026-10-30T22:30:00Z"}, location, "ru")
	if len(labels) != 2 || labels[0]["date"] != "2026-10-30" || labels[0]["weekday"] != "пятница" || labels[1]["date"] != "2026-10-31" || labels[1]["weekday"] != "суббота" {
		t.Fatal("weekday, local date, deduplication or source preservation is wrong", labels)
	}
}

func TestDynamicChatCatalogLookupCanCompleteWithSearchEvidence(t *testing.T) {
	s := testServer(t)
	var calls, reviews atomic.Int32
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if calls.Add(1) == 1 {
			return M{"action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "core.tools.search"}}
		}
		items := workflowRecords(obj(workflowRecords(input["observations"])[0], "result")["items"])
		return M{"action": "answer", "answer": str(items[0], "name")}
	}, nil, nil, func(input M) any {
		reviews.Add(1)
		obs := workflowRecords(input["observations"])
		valid := len(obs) == 1 && obs[0]["status"] == "COMPLETED" && obs[0]["tool_id"] == "core.tools.search"
		return M{"valid": valid, "issues": []string{}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Вызови core.tools.search с query=core.tools.search и сообщи название первого инструмента. Только чтение каталога."}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 15)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || str(row, "answer") == "" || calls.Load() != 2 || reviews.Load() != 1 {
		t.Fatal("generic verification imposed an unrelated data-reading workflow", row["status"], calls.Load(), reviews.Load())
	}
}

func TestChatCompletionReviewUsesSourcesInsteadOfPriorBatchVerdicts(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Покажи учебные технологии таблицей.", false)
	reviews := 0
	chatWorkflowModel(t, s, func(M) any { return M{"action": "answer", "answer": "Учебный ответ"} }, nil, nil, func(input M) any {
		reviews++
		if input["batch_verification"] != nil || input["verified_batch_checkpoint"] != nil {
			t.Error("an independent final review received a prior model verdict as evidence")
		}
		if !strings.Contains(string(workflowJSON(input["observations"])), "DemoRuntime 3.2") || (!strings.Contains(str(obj(input, "proposed_decision"), "answer"), "DemoRuntime") || !strings.Contains(str(obj(input, "proposed_decision"), "answer"), "3.2")) {
			t.Error("the fresh source or proposed table disappeared")
		}
		return M{"valid": true, "issues": []string{}}
	})
	artifactTestJob(t, s, func(q *request) {
		agent := M{"batch_verification": M{"verified": false, "checks": []M{{"evidence": "Прежняя таблица ещё не показана"}}}, "verified_batch_checkpoint": M{"verified": true, "checks": []M{{"evidence": "Прежний пересказ значений"}}}}
		before := hash(agent)
		result := q.chatCompletionReview(turn, turn, agent, M{"answer": "| Технология | Версия |\n|---|---|\n| DemoRuntime | 3.2 |", "completion": M{"status": "achieved"}}, []M{{"tool_id": "core.context.refresh", "status": "COMPLETED", "result": M{"text": "DemoRuntime 3.2"}}}, q.toolCatalog())
		if !boolean(result, "valid") || reviews != 1 || hash(agent) != before {
			t.Fatal("fresh verification changed durable batch history")
		}
	})
}
