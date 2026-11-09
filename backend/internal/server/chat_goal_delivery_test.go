package server

import "testing"

// Exercise the real executor boundary between saving a model and rendering it.
// The remaining delivery step must not replace the whole task goal.
func TestChatDeliveryKeepsWholeGoalAcrossRestart(t *testing.T) {
	s, plugin, _, turn := previewFixture(t)
	policySQL(t, s, `UPDATE chat_requests SET query=$2 WHERE id=$1`, turn["id"], "Analyze the synthetic inventory source, propose its architecture, show the diagram and explain assumptions using "+str(plugin, "id")+":preview")
	goal := M{"goal": "Analyze the synthetic material, propose a design and show its diagram", "completion_criteria": []string{"Source analyzed", "Model saved", "Preview shown", "Decisions and assumptions explained"}, "scope": []string{"Synthetic inventory integration"}}
	planning, reviews, final := 0, 0, 0
	chatWorkflowStepModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if (input["pipeline_phase"] == "assessment") || planning >= 2 {
			final++
			if hash(input["understanding"]) != hash(goal) {
				t.Error("delivery lost the overall goal and explanation criteria")
			}
			return M{"action": "answer", "answer": "Synthetic diagram shown. Decision: separate the adapter. Assumption: one source.", "completion": M{"status": "achieved", "basis": "Model saved, preview returned, decisions and assumptions explained"}}
		}
		planning++
		if planning == 1 {
			args := M{"title": "Synthetic diagram model", "summary": "Synthetic source analyzed", "value": previewSpec()}
			return M{"action": "batch", "understanding": goal, "calls": []M{{"tool_id": "core.chat_context.save", "arguments": args}}, "step_complete": false}
		}

		var saved M
		for _, observation := range workflowRecords(input["observations"]) {
			if observation["tool_id"] == "core.chat_context.save" && observation["status"] == "COMPLETED" {
				saved = obj(observation, "result")
			}
		}
		if len(saved) == 0 {
			t.Fatal("fixture has no saved model before delivery")
		}
		toolID := str(plugin, "id") + ":preview"
		args := M{"context_id": saved["id"], "context_revision": saved["revision"]}
		if chatCatalogTool(workflowRecords(input["tools"]), toolID) == nil {
			t.Fatal("fixture preview contract was not available")
		}
		if hash(input["understanding"]) != hash(goal) {
			t.Error("execution narrowed the accepted goal to its remaining step")
		}
		return M{"action": "batch", "current_step": "Show the saved preview", "calls": []M{{"tool_id": toolID, "arguments": args}}, "step_complete": true, "step_result": "Model saved and its preview requested"}
	}, nil, func(input M) any {
		reviews++
		faithful := hash(input["proposed_understanding"]) == hash(goal)
		issues := []string{}
		if !faithful {
			issues = append(issues, "The remaining preview step replaced the overall goal")
		}
		return M{"faithful": faithful, "issues": issues}
	}, func(input M) any {
		if hash(input["understanding"]) != hash(goal) {
			t.Error("completion review no longer sees analysis and explanations")
		}
		return M{"valid": true, "issues": []string{}}
	})
	s.processChat(t.Context())
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 40)
	step := obj(ragReaderInvoke(t, restarted, plugin, "workflow:component-claim", M{}, 200), "step")
	if step["component"] != str(plugin, "id")+":preview" {
		t.Fatal("goal review blocked rendering the saved model", step)
	}
	ragReaderInvoke(t, restarted, plugin, "workflow:component-complete", previewBody(step), 200)
	pumpToolWorkflow(t, restarted, 20)
	row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || final != 1 || planning != 2 || reviews != 1 {
		t.Fatal("delivery repeated planning/review or failed", row["status"], planning, final, reviews)
	}
	policyJob(t, restarted, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool' AND details->>'tool_id'='core.chat_context.save'`, turn["id"]), "n") != 1 {
			t.Error("saved model was regenerated")
		}
	})
}
