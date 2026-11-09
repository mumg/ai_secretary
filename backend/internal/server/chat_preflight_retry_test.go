package server

import (
	"context"
	"sync/atomic"
	"testing"
)

// A flag granted with require_review gates the concrete call; after approval
// the action runs exactly once and is never repeated.
func TestDynamicChatDeniedActionCanRetryAfterApprovalButExecutedActionCannot(t *testing.T) {
	s := testServer(t)
	var reviews atomic.Int32
	args := M{"title": "Synthetic explicitly approved task"}
	query := "Создай синтетическую задачу после моего согласия"
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		for _, ob := range workflowRecords(input["observations"]) {
			if ob["tool_id"] == "core.create_task" && ob["status"] == "COMPLETED" {
				return M{"action": "answer", "answer": "Создана одна синтетическая задача."}
			}
		}
		return M{"action": "call", "tool_id": "core.create_task", "arguments": args}
	}, nil, func(input M) any {
		reviews.Add(1)
		return M{"faithful": true, "issues": []string{}, "permissions": []M{{"flag": "task_write", "quote": query, "require_review": true}}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": query}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 15)
	var review M
	policyJob(t, s, func(q *request) {
		review = q.wfOne(`SELECT * FROM wf_reviews WHERE state='PENDING'`)
		if num(q.one(`SELECT count(*) AS n FROM tasks`), "n") != 0 {
			t.Error("gated action executed before approval")
		}
	})
	if len(review) == 0 {
		t.Fatal("flag with require_review did not gate the concrete call")
	}
	call(t, s, "POST", "/api/v1/review/"+str(review, "id")+"/decision", M{"status": "APPROVED", "revision": review["revision"]}, 200)
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 30)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || row["control_state"] == "PAUSED" || reviews.Load() < 1 {
		t.Fatal("approved gated action did not complete", row["status"], row["error"], reviews.Load())
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS n FROM tasks WHERE title=$1`, args["title"]), "n") != 1 {
			t.Error("authorized action was lost or duplicated")
		}
	})
}
