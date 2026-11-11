package server

import (
	"strings"
	"testing"
)

func syntheticReviewProposal() []M {
	return []M{{"label": "Время", "value": "12 мая 2031, 14:00–15:00"}, {"label": "Часовой пояс", "value": "Europe/Moscow (UTC+3)"}, {"label": "Участники", "value": "Учебный Участник А, Учебный Участник Б"}}
}

func TestChatConfirmationProposalIsRequiredAndVisible(t *testing.T) {
	s := testServer(t)
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		observations := workflowRecords(input["observations"])
		for _, item := range observations {
			if item["tool_id"] == "core.review" && item["status"] == "COMPLETED" {
				result := obj(item, "result")
				if result["status"] != "APPROVED" || hash(result["proposal"]) != hash(syntheticReviewProposal()) {
					t.Error("decision was not bound to the visible proposal")
				}
				return M{"action": "answer", "answer": "Учебное предложение подтверждено."}
			}
		}
		args := M{"title": "Подтвердить учебный вариант", "description": "Найдено лучшее время.", "answer_mode": "confirmation"}
		if len(observations) > 0 {
			if observations[0]["status"] != "FAILED" && observations[0]["status"] != "invalid_call" || !strings.Contains(str(observations[0], "error"), "proposal") {
				t.Error("empty confirmation was not returned for correction")
			}
			args["proposal"] = syntheticReviewProposal()
		}
		return M{"action": "call", "tool_id": "core.review", "arguments": args}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Подготовь конкретное учебное предложение для согласования"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 20)
	var review M
	policyJob(t, s, func(q *request) {
		pending := q.wfRows(`SELECT * FROM wf_reviews WHERE state='PENDING'`)
		if len(pending) != 1 {
			t.Fatalf("expected one concrete review, got %d", len(pending))
		}
		review = pending[0]
		fields := workflowRecords(q.workflowReview(str(review, "id"))["fields"])
		if len(fields) != 3 {
			t.Fatalf("proposal fields missing: %d", len(fields))
		}
		for _, field := range fields {
			if boolean(field, "editable") {
				t.Error("shown proposal is unexpectedly editable")
			}
		}
	})
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	dialogue := string(workflowJSON(row["messages"]))
	for _, field := range syntheticReviewProposal() {
		if !strings.Contains(dialogue, str(field, "label")+": "+str(field, "value")) {
			t.Error("proposal not presented in chat", field["label"])
		}
	}
	if len(workflowRecords(row["suggestions"])) != 2 {
		t.Error("concrete confirmation buttons missing")
	}
	endpoint := "/api/v1/review/" + str(review, "id") + "/decision"
	call(t, s, "POST", endpoint, M{"status": "APPROVED", "revision": num(review, "revision") + 1}, 409)
	call(t, s, "POST", endpoint, M{"status": "APPROVED", "revision": review["revision"]}, 200)
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 20)
	row = M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" {
		t.Fatal("concrete confirmation did not resume", row["status"], row["error"])
	}
}

func TestChatOldEmptyConfirmationReturnsToPlanner(t *testing.T) {
	for _, reply := range []bool{false, true} {
		name := "background-recovery"
		if reply {
			name = "answer-to-old-question"
		}
		t.Run(name, func(t *testing.T) { testChatOldEmptyConfirmation(t, reply) })
	}
}

func testChatOldEmptyConfirmation(t *testing.T, reply bool) {
	s := testServer(t)
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "execution_control") {
			review := workflowRecords(input["reviews"])[0]
			return M{"action": "review", "review_id": review["id"], "revision": review["revision"], "status": "APPROVED", "reply": "Подтверждено."}
		}
		for _, observation := range workflowRecords(input["observations"]) {
			if observation["tool_id"] == "core.review" && observation["status"] == "FAILED" {
				if obj(observation, "result")["status"] == "APPROVED" || obj(observation, "result")["status"] == "REJECTED" {
					t.Error("an unanswered review was turned into a user decision")
				}
			}
		}
		return M{"action": "call", "tool_id": "core.review", "arguments": M{"title": "Подтвердить учебный вариант", "proposal": syntheticReviewProposal()}}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Подготовь учебный вариант для подтверждения"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 10)
	var oldID string
	policyJob(t, s, func(q *request) {
		review := q.wfOne(`SELECT * FROM wf_reviews WHERE state='PENDING'`)
		oldID = str(review, "id")
		parent := q.wfOne(`SELECT s.* FROM wf_steps s WHERE s.run_id=(SELECT parent_id FROM wf_runs WHERE id=$1) AND s.input->'context' ? 'tool_agent'`, review["run_id"])
		env := obj(parent, "input")
		agent := obj(obj(env, "context"), "tool_agent")
		children := workflowRecords(agent["children"])
		for _, frame := range children {
			delete(obj(frame, "arguments"), "proposal")
			delete(frame, "program_key")
		}
		// Seed the old direct-tool worker format, without an accepted plan
		// claiming that the missing proposal was already supplied.
		for _, key := range []string{"step_batch", "execution_plan"} {
			delete(agent, key)
		}
		agent["children"] = children
		q.wfExec(`UPDATE wf_steps SET input=$2,next_at=now() WHERE id=$1`, parent["id"], workflowJSON(env))
		q.wfExec(`UPDATE wf_reviews SET envelope=envelope #- '{context,review_proposal}' WHERE id=$1`, oldID)
		q.wfExec(`UPDATE wf_runs SET graph=graph #- '{nodes,1,parameters,proposal}',event_key=$2 WHERE id=$1`, review["run_id"], "legacy-empty:"+oldID)
	})
	call(t, s, "POST", "/api/v1/review/"+oldID+"/decision", M{"status": "APPROVED", "revision": 1}, 409)
	if reply {
		call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Подтверждаю"}, 202)
		if !s.processChatControls(t.Context()) {
			t.Fatal("reply to the old question was not handled")
		}
	}
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 20)
	policyJob(t, restarted, func(q *request) {
		old := q.wfOne(`SELECT * FROM wf_reviews WHERE id=$1`, oldID)
		if old["state"] != "CANCELLED" || len(obj(old, "answer")) != 0 {
			t.Fatal("old empty question did not retire without a decision", old["state"])
		}
		pending := q.wfRows(`SELECT * FROM wf_reviews WHERE state='PENDING'`)
		if len(pending) != 1 || pending[0]["id"] == oldID || len(workflowRecords(q.workflowReview(str(pending[0], "id"))["fields"])) != 3 {
			t.Log(q.rows(`SELECT kind,details->>'error' AS message FROM chat_activity WHERE request_id=$1 AND kind IN ('decision_rejected','decision_response_rejected') ORDER BY id`, turn["id"]))
			t.Fatal("planner did not replace the empty question with a visible proposal")
		}
	})
	row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] == "FAILED" || row["control_state"] == "PAUSED" || row["control_state"] == "INPUT_PENDING" {
		t.Fatal("repair of an empty question stalled the chat")
	}
}

func TestReviewProposalDoesNotLeakAcrossQuestions(t *testing.T) {
	s := testServer(t)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Учебная задача"}, 201).(map[string]any))
	g := workflowLinear([]string{"core.trigger", "core.review", "core.review", "core.finish"})
	g.Nodes[1].Parameters = M{"title": "Первый учебный вопрос", "proposal": syntheticReviewProposal()}
	g.Nodes[2].Parameters = M{"title": "Второй учебный вопрос", "description": "Самостоятельное подтверждение старого процесса"}
	id := workflowTestDefinition(t, s, g)
	run := M(call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"]}, 202).(map[string]any))
	s.drainWorkflow(t.Context(), str(run, "id"))
	var first M
	policyJob(t, s, func(q *request) { first = q.wfOne(`SELECT * FROM wf_reviews WHERE state='PENDING'`) })
	call(t, s, "POST", "/api/v1/review/"+str(first, "id")+"/decision", M{"status": "APPROVED", "revision": first["revision"]}, 200)
	s.drainWorkflow(t.Context(), str(run, "id"))
	policyJob(t, s, func(q *request) {
		second := q.wfOne(`SELECT * FROM wf_reviews WHERE state='PENDING'`)
		if strings.Contains(string(workflowJSON(q.workflowReview(str(second, "id"))["fields"])), "14:00") {
			t.Fatal("the next question displayed the preceding proposal")
		}
	})
}

// A bare titled core.review, issued instead of saving a working layout, must
// tell the model which tool saves data rather than only describing meetings.
func TestBareReviewPointsToContextSave(t *testing.T) {
	problem := chatReviewProposalProblem(M{"title": "Макет презентации: 10 слайдов"})
	if problem == "" || !strings.Contains(problem, "core.chat_context.save") || !strings.Contains(problem, "ничего не сохраняет") {
		t.Fatalf("unexpected problem: %q", problem)
	}
	if chatReviewProposalProblem(M{"answer_mode": "confirmation", "proposal": []any{M{"label": "Файл", "value": "deck.pptx"}}}) != "" {
		t.Fatal("a concrete confirmation was rejected")
	}
}
