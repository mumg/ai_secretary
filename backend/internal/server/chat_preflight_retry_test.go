package server

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDynamicChatDeniedActionCanRetryAfterApprovalButExecutedActionCannot(t *testing.T) {
	s := testServer(t)
	var policies atomic.Int32
	args := M{"title": "Synthetic explicitly approved task"}
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		obs := workflowRecords(input["observations"])
		approved, created, repeated := false, false, false
		for _, ob := range obs {
			approved = approved || ob["tool_id"] == "core.review" && obj(ob, "result")["status"] == "APPROVED"
			created = created || ob["tool_id"] == "core.create_task" && ob["status"] == "COMPLETED"
			repeated = repeated || strings.Contains(str(ob, "error"), "Повтор идентичного действия запрещён")
		}
		if created && repeated {
			return M{"action": "answer", "answer": "Создана одна синтетическая задача."}
		}
		if len(obs) > 0 && !approved {
			return M{"action": "call", "tool_id": "core.review", "arguments": M{"title": "Разрешить создание синтетической задачи?", "answer_mode": "confirmation", "proposal": []M{{"label": "Действие", "value": "Создать синтетическую задачу"}}}}
		}
		return M{"action": "call", "tool_id": "core.create_task", "arguments": args}
	}, func(input M) any {
		policies.Add(1)
		for _, ob := range workflowRecords(input["observations"]) {
			if ob["tool_id"] == "core.review" && obj(ob, "result")["status"] == "APPROVED" {
				return M{"allowed": true, "require_review": false, "reason": "Synthetic explicit approval received"}
			}
		}
		return M{"allowed": false, "require_review": false, "reason": "Synthetic explicit approval required"}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Создай синтетическую задачу после моего согласия"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 15)
	var review M
	policyJob(t, s, func(q *request) {
		review = q.wfOne(`SELECT * FROM wf_reviews WHERE state='PENDING'`)
		if num(q.one(`SELECT count(*) AS n FROM tasks`), "n") != 0 {
			t.Error("preflight denial executed an action")
		}
	})
	call(t, s, "POST", "/api/v1/review/"+str(review, "id")+"/decision", M{"status": "APPROVED", "revision": review["revision"]}, 200)
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 30)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || row["control_state"] == "PAUSED" || policies.Load() != 2 {
		t.Fatal("rejected preflight blocked an authorized retry", row["status"], row["error"], policies.Load())
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS n FROM tasks WHERE title=$1`, args["title"]), "n") != 1 {
			t.Error("authorized action was lost or duplicated")
		}
	})
}
