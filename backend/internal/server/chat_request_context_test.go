package server

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDynamicChatNewRequestDoesNotInheritPriorParticipants(t *testing.T) {
	s := testServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	policyJob(t, s, func(q *request) {
		q.insert("chat_requests", M{"session_id": session["id"], "query": "Подбери слот с Денисом Учебным и Лидией Примерной", "answer": "Предыдущее поручение завершено.", "status": "COMPLETED", "context_valid": true})
	})
	query := "Подбери ближайший слот с Никитой Образцовым"
	goal := "Подобрать ближайший слот для пользователя и Никиты Образцова"
	var reviews atomic.Int32
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if !strings.Contains(string(workflowJSON(input["history"])), "Денисом Учебным") {
			t.Error("fixture did not preserve ordinary conversation history")
		}
		return M{"understanding": M{"goal": goal, "completion_criteria": []string{"Найден подходящий слот для двух участников"}, "scope": []string{"Проверка календарей пользователя и Никиты Образцова"}}, "plan": []string{"Найти доступные инструменты"}, "current_step": "Найти инструмент календаря", "action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "календари и поиск контакта"}}
	}, nil, func(input M) any {
		reviews.Add(1)
		if input["user_request"] != query || len(workflowRecords(input["referenced_context"])) != 0 || strings.Contains(string(workflowJSON(input)), "Денисом Учебным") || strings.Contains(string(workflowJSON(input)), "Лидией Примерной") {
			t.Error("obsolete participants were supplied as current goal constraints")
		}
		return M{"faithful": true, "issues": []string{}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": query}, 202).(map[string]any))
	s.processChat(context.Background())
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	execution := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id")+"/execution", nil, 200).(map[string]any))
	accepted := false
	for _, activity := range workflowRecords(execution["activity"]) {
		accepted = accepted || activity["kind"] == "execution_plan_created"
	}
	policyJob(t, s, func(q *request) {
		if str(q.chatTaskSnapshot(q.get("chat_requests", turn["id"])), "goal") != goal {
			t.Error("accepted task state lost the model-derived goal")
		}
	})
	// A read-only start of a standalone request defers the separate goal review
	// until the first external action; the obsolete participants never enter it.
	if reviews.Load() != 0 || row["control_state"] != "RUNNING" || !accepted {
		t.Fatal("independent new request was rejected as a change to the old task", reviews.Load(), row["control_state"])
	}
}

func TestDynamicChatHistoryReferencesAreExplicitAndBounded(t *testing.T) {
	history := []M{{"role": "user", "content": "Ранее названные участники"}, {"role": "assistant", "content": "Два варианта ответа"}}
	context, problem := chatReferencedContext(history, M{})
	if problem != "" || len(context) != 0 {
		t.Fatal("independent request automatically inherited old messages")
	}
	context, problem = chatReferencedContext(history, M{"context_message_indexes": []int{1}})
	if problem != "" || len(context) != 1 || context[0]["content"] != "Два варианта ответа" || context[0]["history_index"] != 1 {
		t.Fatal("explicit follow-up reference was lost", context, problem)
	}
	for _, indexes := range [][]int{{2}, {0, 0}} {
		if _, problem := chatReferencedContext(history, M{"context_message_indexes": indexes}); problem == "" {
			t.Fatal("nonexistent or duplicate history reference accepted", indexes)
		}
	}
}

func TestDynamicChatOldGoalReviewFeedbackIsRetiredOnce(t *testing.T) {
	agent := M{"observations": []M{{"status": "COMPLETED", "tool_id": "core.tools.search"}, {"status": "invalid_understanding", "error": "Wrong obsolete participant constraint"}}, "stalled_turns": 2, "last_problem": "Wrong obsolete participant constraint", "progress_warning": "Old warning"}
	chatRefreshGoalReview(agent)
	if len(workflowRecords(agent["observations"])) != 1 || agent["last_problem"] != nil || num(agent, "stalled_turns") != 0 {
		t.Fatal("old invalid review feedback still poisons resumed execution", agent)
	}
	agent["observations"] = append(workflowRecords(agent["observations"]), M{"status": "invalid_understanding", "error": "New review issue"})
	chatRefreshGoalReview(agent)
	if len(workflowRecords(agent["observations"])) != 2 {
		t.Fatal("current review feedback is being discarded on every turn")
	}
}

func TestChatFollowupKeepsLongUserRequestWithCapabilityRefusal(t *testing.T) {
	source := "Создай презентацию по синтетическому плану.\n" + strings.Repeat("Описание раздела и условия оформления.\n", 170) + "\nПоследний раздел: вымышленный итог."
	history := []M{{"role": "user", "content": source}, {"role": "assistant", "content": "Инструмент презентаций отсутствует; попробуйте после его подключения."}}
	if len(fitHistory(history, 8000)) != 1 {
		t.Fatal("fixture must reproduce the old orphaned refusal")
	}
	fitted := fitChatHistory(history)
	if len(fitted) != 2 || fitted[0]["content"] != source || fitted[1]["role"] != "assistant" {
		t.Fatal("retry lost the original Cyrillic material")
	}
	context, problem := chatReferencedContext(history, M{"context_message_indexes": []int{0}})
	if problem != "" || len(context) != 1 || context[0]["content"] != source {
		t.Fatal("tool goal review uses a different history window")
	}
	users := chatUserMessages(history)
	if len(users) != 1 || users[0]["content"] != source {
		t.Fatal("user request disappeared from tool context")
	}
}

func TestChatHistoryNeverRetainsAnOrphanedAssistantReply(t *testing.T) {
	history := []M{{"role": "user", "content": "Сохрани синтетический документ"}, {"role": "assistant", "content": strings.Repeat("Ответ ", 10000)}}
	fitted := fitChatHistory(history)
	packed, err := packChatInput(M{"history": fitted}, "Служебная инструкция", nil, 4096, 512)
	if err != nil {
		t.Fatal(err)
	}
	messages := workflowRecords(packed["history"])
	if len(messages) != 2 || messages[0]["content"] != history[0]["content"] || !boolean(messages[1], "content_truncated") {
		t.Fatal("assistant displaced source rather than becoming an explicit excerpt")
	}
	history = []M{{"role": "assistant", "content": "Ответ без исходного поручения"}, {"role": "user", "content": strings.Repeat("Материал ", 10000)}}
	fitted = fitChatHistory(history)
	if len(fitted) != 1 || fitted[0]["content"] != history[1]["content"] {
		t.Fatal("source records were clipped before model selection")
	}
}

func TestChatRetryRoutesWithLongSavedSourceInsteadOfArchiveSearch(t *testing.T) {
	s := testServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	source := "Создай презентацию по синтетическому материалу.\n" + strings.Repeat("Раздел: нейтральное описание демонстрационного проекта.\n", 125) + "\nИтог: проверка оформления."
	policyJob(t, s, func(q *request) {
		q.insert("chat_requests", M{"session_id": session["id"], "query": source, "answer": "Инструмент генерации файла отсутствует.", "status": "COMPLETED", "context_valid": true})
	})
	var classifications atomic.Int32
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			classifications.Add(1)
			history := workflowRecords(input["history"])
			if len(history) != 2 || !strings.Contains(str(history[0], "content"), "Создай презентацию") || !strings.HasPrefix(str(obj(history[0], "source"), "request_id"), "ref_") {
				t.Error("classification lost the prior user source")
				return M{"category": "search"}
			}
			return M{"category": "tools", "continuation_request_id": str(history[0], "request_id")}
		}
		if input["candidates"] != nil {
			t.Error("retry incorrectly searched the archive")
		}
		return M{"understanding": M{"goal": "Повторить создание презентации по ранее переданному материалу", "context_message_indexes": []int{0}, "completion_criteria": []string{"Создан файл по исходному плану"}, "scope": []string{"Исходный синтетический материал"}}, "plan": []string{"Проверить текущие инструменты создания файлов"}, "current_step": "Найти актуальные инструменты", "action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "создание презентации"}}
	}, nil, func(input M) any {
		history := workflowRecords(input["referenced_context"])
		if len(history) != 1 || !strings.Contains(str(history[0], "content"), "Создай презентацию") {
			t.Error("goal review cannot see the explicitly referenced original source")
		}
		return M{"faithful": true, "issues": []string{}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Повтори, теперь добавлены навыки и инструменты"}, 202).(map[string]any))
	s.processChat(context.Background())
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if classifications.Load() != 1 || row["control_state"] != "RUNNING" {
		t.Fatal("retry did not enter the dynamic tool workflow", row["status"], row["error"])
	}
}
