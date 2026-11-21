package server

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDynamicChatChecksActionScopeWithoutOwnerRules(t *testing.T) {
	var sent, checks atomic.Int64
	s, _, _ := workflowMailTestSetup(t, "", []any{}, func(w http.ResponseWriter, r *http.Request) {
		sent.Add(1)
		w.WriteHeader(500)
	})
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if len(workflowRecords(input["observations"])) == 0 {
			return M{"understanding": M{"goal": "Explain the synthetic address", "completion_criteria": []string{"Explanation is provided"}, "scope": []string{"Explanation only"}}, "plan": []string{"Explain the address"}, "current_step": "Explain", "action": "call", "tool_id": "core.people.request", "arguments": M{"to": []string{"recipient@example.test"}, "subject": "Unrequested synthetic mail", "body": "Do not send", "deadline": time.Now().Add(time.Hour).Format(time.RFC3339)}}
		}
		return M{"action": "answer", "answer": "Это синтетический адрес. Сообщение не отправлено.", "completion": M{"status": "achieved", "basis": "Address explained without additional actions"}}
	}, nil, func(input M) any {
		checks.Add(1)
		if str(input, "owner_rules") != "" || !strings.Contains(str(input, "user_request"), "Объясни") {
			t.Error("scope check did not use the original request with empty owner rules")
		}
		// An explanation request grants no flag to send mail.
		return M{"faithful": true, "issues": []string{}, "permissions": []M{}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Объясни адрес recipient@example.test"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 20)
	s.dispatchWorkflowMail(context.Background())
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || checks.Load() < 1 || sent.Load() != 0 {
		t.Fatal("unrequested external action was not blocked", row["status"], checks.Load(), sent.Load())
	}
}
