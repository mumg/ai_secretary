package server

import (
	"context"
	"strings"
	"testing"
)

func TestDynamicChatBlockedShowsBasis(t *testing.T) {
	s := testServer(t)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic blocked task"}, 201).(map[string]any))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	reason := "Тестовый источник отклонил доступ к необходимым данным."
	// An unmet goal is planned first; the blocker is reported by the final
	// assessment of the executed step.
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			return M{"action": "answer", "answer": "Не могу продолжить выполнение.", "completion": M{"status": "blocked", "basis": reason}}
		}
		return syntheticChatProgram()
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Проверь данные задачи"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 10)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || !strings.Contains(str(row, "answer"), reason) || strings.Contains(str(row, "answer"), "повторяет шаги") {
		t.Fatal("blocked completion hides the model's explanation", row["status"], row["answer"])
	}
	policyJob(t, s, func(q *request) {
		answer := q.chatDecisionAnswer(M{"answer": reason, "completion": M{"status": "blocked", "basis": reason}})
		if strings.Count(answer, reason) != 1 {
			t.Error("blocked reason is duplicated")
		}
	})
}
