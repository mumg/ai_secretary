package server

import (
	"fmt"
	"testing"
)

// Exercise the real executor boundary between saving a model and rendering it.
// The model mistakenly reports the remaining step as the whole task goal.
func TestChatDeliveryKeepsWholeGoalAcrossRestart(t *testing.T) {
	s, plugin, _, turn := previewFixture(t)
	policySQL(t, s, `UPDATE chat_requests SET query=$2 WHERE id=$1`, turn["id"], "Analyze the synthetic inventory source, propose its architecture, show the diagram and explain assumptions using "+str(plugin, "id")+":preview")
	goal := M{"goal": "Analyze the synthetic material, propose a design and show its diagram", "completion_criteria": []string{"Source analyzed", "Model saved", "Preview shown", "Decisions and assumptions explained"}, "scope": []string{"Synthetic inventory integration"}}
	narrow := M{"goal": "Show the saved preview", "completion_criteria": []string{"Preview shown"}, "scope": []string{"One saved file"}}
	planning, reviews, final := 0, 0, 0
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") || planning >= 2 {
			final++
			if hash(input["understanding"]) != hash(goal) {
				t.Error("delivery lost the overall goal and explanation criteria")
			}
			return M{"action": "answer", "answer": "Synthetic diagram shown. Decision: separate the adapter. Assumption: one source.", "completion": M{"status": "achieved", "basis": "Model saved, preview returned, decisions and assumptions explained"}}
		}
		planning++
		if planning == 1 {
			args := M{"title": "Synthetic diagram model", "summary": "Synthetic source analyzed", "value": previewSpec()}
			p := syntheticChatProgram()
			p["understanding"], p["continue_execution"] = goal, true
			p["program"] = fmt.Sprintf(`const result=await tools.call("core.chat_context.save",%s);return {model_output:{id:result.id,revision:result.revision}};`, workflowJSON(args))
			p["assertions"] = []string{"typeof result.id==='string'"}
			p["declarations"] = []M{{"step_id": "save", "tool_id": "core.chat_context.save", "side_effects": true, "expected_result": "Model saved", "max_calls": 1, "require_review": false}}
			return p
		}

		observations := workflowRecords(input["observations"])
		if len(observations) == 0 || observations[0]["status"] != "COMPLETED" {
			t.Fatal("fixture has no saved model before delivery")
		}
		saved := obj(observations[0], "result")
		toolID := str(plugin, "id") + ":preview"
		args := M{"context_id": saved["id"], "context_revision": saved["revision"]}
		if chatProgramTool(workflowRecords(input["tools"]), toolID) == nil {
			t.Fatal("fixture preview contract was not available")
		}
		p := syntheticChatProgram()
		p["understanding"], p["current_step"] = narrow, "Show the saved preview"
		p["program"] = fmt.Sprintf(`const result=await tools.call(%q,%s);return result;`, toolID, workflowJSON(args))
		p["assertions"] = []string{"typeof result==='object'"}
		p["declarations"] = []M{{"step_id": "preview", "tool_id": toolID, "side_effects": true, "expected_result": "Preview shown", "max_calls": 1, "require_review": false}}
		return p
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
	if row["status"] != "COMPLETED" || final != 1 || planning != 2 || reviews != 0 {
		t.Fatal("delivery repeated planning/review or failed", row["status"], planning, final, reviews)
	}
	policyJob(t, restarted, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool' AND details->>'tool_id'='core.chat_context.save'`, turn["id"]), "n") != 1 {
			t.Error("saved model was regenerated")
		}
	})
}
