package server

import "testing"

func TestChatUserInputReplansBeforeResumingBatch(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебная обработка данных", false)
	policyJob(t, s, func(q *request) {
		current := M{"user_updates": []M{}, "attachments": []M{}}
		agent := M{"execution_plan": syntheticChatExecutionState(), "understanding": M{"goal": "Synthetic task"}, "permissions": M{"flags": M{"synthetic": true}}, "step_batch": M{"step_id": "synthetic_batch", "complete": true}}
		if q.chatReplanForUserInput(agent, original, current) {
			t.Fatal("unchanged input interrupted execution")
		}
		current["user_updates"] = []M{{"text": "Используй новые учебные данные"}}
		if !q.chatReplanForUserInput(agent, original, current) || chatPipelinePhase(agent) != "planning" || len(obj(agent, "step_batch")) != 0 || len(obj(agent, "execution_plan")) != 0 {
			t.Fatal("new chat input did not retire the old batch and plan")
		}
		if len(workflowRecords(agent["execution_plan_history"])) != 1 || agent["permissions"] != nil {
			t.Fatal("replan lost plan history or kept old permissions")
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
