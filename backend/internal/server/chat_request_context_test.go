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
		accepted = accepted || activity["kind"] == "interpretation" && obj(activity, "details")["goal"] == goal
	}
	if reviews.Load() != 1 || row["control_state"] != "RUNNING" || !accepted {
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
