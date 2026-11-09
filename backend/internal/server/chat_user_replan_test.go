package server

import "testing"

func TestChatUserInputReplansBeforeResumingVM(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебная обработка данных", false)
	policyJob(t, s, func(q *request) {
		current := M{"user_updates": []M{}, "attachments": []M{}}
		ledger := M{"saved": M{"status": "COMPLETED"}, "pending": M{"status": "STARTED", "run_id": newID()}}
		program := M{"revision": "old-program", "updates": hash(current["user_updates"]), "ledger": ledger, "checkpoint": M{"pc": 2}, "plan": M{"program": "throw Error('Old program must not resume');", "execution_step_id": "synthetic_batch"}}
		agent := M{"program": program, "execution_plan": syntheticChatExecutionState(), "understanding": M{"goal": "Synthetic task"}, "permissions": M{"flags": M{"synthetic": true}}}
		if q.chatReplanForUserInput(agent, original, current) {
			t.Fatal("unchanged input interrupted execution")
		}
		current["user_updates"] = []M{{"text": "Используй новые учебные данные"}}
		if !q.chatReplanForUserInput(agent, original, current) || chatPipelinePhase(agent) != "planning" || len(obj(agent, "program")) != 0 || len(obj(agent, "execution_plan")) != 0 {
			t.Fatal("new chat input did not retire the old VM and plan")
		}
		if hash(obj(agent, "program_ledger")) != hash(ledger) || len(workflowRecords(agent["execution_plan_history"])) != 1 || agent["permissions"] != nil {
			t.Fatal("replan lost facts or kept old permissions")
		}
		if problem := q.chatProgramAccept(syntheticChatProgram(), M{}, agent, original, current, q.toolCatalog()); problem == "" {
			t.Fatal("program accepted before the new plan")
		}
		frame := M{"id": obj(ledger, "pending")["run_id"], "program_key": "pending", "tool_id": "synthetic:read", "output_schema": M{"type": "object"}}
		q.chatProgramObserve(agent, frame, M{"status": "COMPLETED", "result": M{"value": 1}}, original)
		if obj(obj(agent, "program_ledger"), "pending")["status"] != "COMPLETED" {
			t.Fatal("in-flight result lost after retiring the VM")
		}
		before := hash(agent["execution_plan_history"])
		q.chatReplanForUserInput(agent, original, current)
		if hash(agent["execution_plan_history"]) != before {
			t.Fatal("polling repeated replanning")
		}
		q.chatExecutionPlanCommit(syntheticChatExecutionState(), agent, original)
		if len(obj(agent, "replan_request")) != 0 || chatPipelinePhase(agent) != "execution" {
			t.Fatal("new plan did not release the replan gate")
		}
	})
}

func TestChatFilesAndReviewAnswersRequireNewPlan(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебное уточнение", false)
	policyJob(t, s, func(q *request) {
		for _, mode := range []string{"file", "review"} {
			current := M{"user_updates": []M{}, "attachments": []M{}}
			agent := M{"execution_plan": syntheticChatExecutionState(), "understanding": M{"goal": "Synthetic goal"}}
			q.chatReplanForUserInput(agent, original, current)
			if mode == "file" {
				current["attachments"] = []M{{"id": newID()}}
			} else {
				agent["chat_replan_reason"] = "Получен ответ пользователя в чате"
			}
			if !q.chatReplanForUserInput(agent, original, current) || chatPipelinePhase(agent) != "planning" {
				t.Fatal("new human data did not start replanning", mode)
			}
		}
	})
}
