package server

import (
	"context"
	"sync/atomic"
	"testing"
)

func TestObjectChatResetIsScopedAndCancelsPendingWork(t *testing.T) {
	s := testServer(t)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic reset object"}, 201).(map[string]any))
	otherTask := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic other object"}, 201).(map[string]any))
	create := func(body M) M { return M(call(t, s, "POST", "/api/v1/chat/sessions", body, 201).(map[string]any)) }
	first := create(M{"context_type": "task", "context_id": task["id"]})
	second := create(M{"context_type": "task", "context_id": task["id"]})
	other := create(M{"context_type": "task", "context_id": otherTask["id"]})
	general := create(M{})
	send := func(session M) M {
		return M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Synthetic reset question"}, 202).(map[string]any))
	}
	old := send(first)
	policySQL(t, s, `UPDATE chat_requests SET status='COMPLETED',answer='Synthetic old answer' WHERE id=$1`, old["id"])
	active := send(second)
	var modelCalls atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		modelCalls.Add(1)
		return M{"action": "call", "tool_id": "core.review", "arguments": M{"title": "Synthetic pending confirmation", "proposal": []M{{"label": "Действие", "value": "Подтвердить учебный вариант"}}}}
	})
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 10)
	var runID, reviewID string
	policyJob(t, s, func(q *request) {
		review := q.wfOne(`SELECT w.id,w.run_id FROM wf_reviews w JOIN wf_runs r ON r.id=w.run_id WHERE r.object_id=$1 AND w.state='PENDING'`, active["id"])
		runID, reviewID = str(review, "run_id"), str(review, "id")
	})
	otherTurn := send(other)
	before := modelCalls.Load()
	reset := M(call(t, s, "POST", "/api/v1/chat/sessions/reset", M{"context_type": "task", "context_id": task["id"]}, 200).(map[string]any))
	if reset["id"] == first["id"] || reset["id"] == second["id"] || reset["context_type"] != "task" || reset["context_id"] != task["id"] {
		t.Fatal("reset did not create an independent object session", reset)
	}
	for _, id := range []any{old["id"], active["id"]} {
		call(t, s, "GET", "/api/v1/chat/requests/"+toString(id), nil, 404)
	}
	for _, session := range []M{other, general, reset} {
		call(t, s, "GET", "/api/v1/chat/sessions/"+str(session, "id"), nil, 200)
	}
	call(t, s, "GET", "/api/v1/chat/requests/"+str(otherTurn, "id"), nil, 200)
	rows := call(t, s, "GET", "/api/v1/chat/sessions?context_type=task&context_id="+str(task, "id"), nil, 200).([]any)
	if len(rows) != 1 {
		t.Fatal("older object sessions can reappear", rows)
	}
	call(t, s, "GET", "/api/v1/tasks/"+str(task, "id"), nil, 200)
	policyJob(t, s, func(q *request) {
		if len(q.wfRows(`SELECT id FROM wf_runs WHERE id=$1`, runID)) != 0 || len(q.wfRows(`SELECT id FROM wf_reviews WHERE id=$1`, reviewID)) != 0 {
			t.Error("reset retained private execution or confirmation snapshots")
		}
	})
	if modelCalls.Load() != before {
		t.Fatal("reset called the model")
	}
	fresh := send(reset)
	policyJob(t, s, func(q *request) {
		if len(q.chatSessionHistory(q.get("chat_requests", str(fresh, "id")))) != 0 {
			t.Error("reset retained prior conversation context")
		}
	})
	call(t, s, "POST", "/api/v1/chat/sessions/reset", M{"context_type": "task", "context_id": newID()}, 404)
	call(t, s, "POST", "/api/v1/chat/sessions/reset", M{"context_type": "", "context_id": task["id"]}, 422)
	call(t, s, "GET", "/api/v1/chat/sessions/"+str(reset, "id"), nil, 200)
}
