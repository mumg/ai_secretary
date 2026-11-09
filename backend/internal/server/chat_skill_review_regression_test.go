package server

import (
	"context"
	"strings"
	"testing"
)

func TestChatReviewsReceiveTheActiveMethod(t *testing.T) {
	s := testServer(t)
	const name = "my-synthetic-delivery"
	const rule = "Для передачи результата нужны два артефакта, назначение инициатора и точный статус «На проверке»; команда завершить запускает этот сценарий."
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": append(skillMarkdown(name), []byte("\n"+rule)...)}), "", 201)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic delivery", "description": "Synthetic source"}, 201).(map[string]any))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	call(t, s, "PUT", "/api/v1/chat/sessions/"+str(session, "id")+"/skills/"+name, M{"active": true}, 200)
	goalSeen, policySeen, completionSeen := false, false, false
	assertMethod := func(input M) {
		t.Helper()
		methods := workflowRecords(input["active_skills"])
		if len(methods) != 1 || methods[0]["id"] != name || !strings.Contains(str(methods[0], "instructions"), rule) {
			t.Fatal("review lost the planner's active method", input)
		}
	}
	chatWorkflowModel(t, s, func(input M) any {
		assertMethod(input)
		return M{"understanding": M{"goal": "Передать результат на проверку по текущей методике", "completion_criteria": []string{"Два артефакта переданы", "Назначен инициатор", "Статус На проверке"}, "scope": []string{"Текущая синтетическая задача"}}, "plan": []string{"Проверить исходные данные", "Передать результат"}, "current_step": "Прочитать объект", "action": "call", "tool_id": "core.context.refresh", "arguments": M{}}
	}, func(input M) any {
		policySeen = true
		assertMethod(input)
		return M{"allowed": false, "require_review": false, "reason": "Другое целевое состояние не соответствует методике"}
	}, func(input M) any {
		goalSeen = true
		assertMethod(input)
		return M{"faithful": true, "issues": []string{}}
	}, func(input M) any {
		completionSeen = true
		assertMethod(input)
		return M{"valid": false, "issues": []string{"Обязательные артефакты и назначение не подтверждены"}}
	})
	call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Заверши текущую задачу"}, 202)
	s.processChat(context.Background())
	for i := 0; i < 10 && !goalSeen; i++ {
		pumpToolWorkflow(t, s, 1)
	}
	if !goalSeen {
		t.Fatal("actual planning path bypassed the goal review")
	}
	policyJob(t, s, func(q *request) {
		agent := M{}
		chatRememberSkill(agent, q.skillRead(name))
		original := M{"query": "Заверши текущую задачу"}
		policy := q.chatToolPolicy(original, M{}, M{"id": "synthetic.transition"}, M{"status": "Закрыто"}, nil, agent)
		if boolean(policy, "allowed") {
			t.Fatal("policy rejection was ignored")
		}
		review := q.chatCompletionReview(original, M{}, agent, M{"answer": "Готово, файлы сохранены только локально", "completion": M{"status": "achieved"}}, nil, nil)
		if boolean(review, "valid") {
			t.Fatal("partial work incorrectly passed completion")
		}
	})
	if !policySeen || !completionSeen {
		t.Fatal("one of the later review boundaries was not exercised")
	}
}
