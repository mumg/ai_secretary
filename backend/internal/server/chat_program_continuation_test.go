package server

import (
	"fmt"
	"testing"
)

func TestChatProgramIncompleteFinalContinuesAfterRestart(t *testing.T) {
	for _, action := range []string{"program", "plan", "deterministic_hint", "false_achieved"} {
		t.Run(action, func(t *testing.T) {
			s, plugin, _, turn := previewFixture(t)
			toolID := str(plugin, "id") + ":preview"
			policySQL(t, s, `UPDATE chat_requests SET query=$2 WHERE id=$1`, turn["id"], "Prepare a synthetic diagram and show it using "+toolID)
			goal := M{"goal": "Prepare and show the synthetic diagram", "scope": []string{"Synthetic diagram"}, "completion_criteria": []string{"Source saved", "Preview shown"}}
			planning, finals, completionReviews := 0, 0, 0
			chatWorkflowProgramModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				if boolean(input, "program_verified") {
					finals++
					if action == "false_achieved" && finals == 1 {
						return M{"action": "answer", "answer": "Продолжаю работу. Данные сохранены, сейчас покажу схему.", "completion": M{"status": "achieved", "basis": "Source ready; proceeding to preview"}}
					}
					if finals == 1 || action == "false_achieved" && finals == 2 {
						if action == "false_achieved" && str(input, "final_error") == "" {
							t.Error("rejected completion was not supplied to the next assessment")
						}
						saved := obj(obj(input, "program_result"), "model_output")
						p := M{"action": "plan", "understanding": goal}
						if action != "plan" {
							p = syntheticChatProgram()
							p["understanding"], p["execution_step_id"] = goal, "preview"
							p["program"] = fmt.Sprintf(`const result=await tools.call(%q,{context_id:%q,context_revision:%v});return {model_output:{preview_id:result.preview_id}};`, toolID, str(saved, "id"), num(saved, "revision"))
							p["declarations"] = []M{{"step_id": "preview", "tool_id": toolID, "side_effects": true, "expected_result": "Preview shown", "max_calls": 1, "require_review": false}}
							p["assertions"] = []string{"typeof result.preview_id==='string'"}
						}
						p["execution_plan"] = []M{{"id": "preview", "title": "Show preview", "expected_result": "Preview shown"}}
						p["replan_reason"] = "Source saved, but required preview has not been shown"
						return p
					}
					return M{"action": "answer", "answer": "Учебная диаграмма показана.", "completion": M{"status": "achieved", "basis": "Source saved and preview shown"}}
				}
				planning++
				p := syntheticChatProgram()
				p["understanding"] = goal
				p["plan"] = []string{"Prepare source", "Show preview"}
				if planning == 1 {
					args := M{"title": "Synthetic diagram source", "summary": "Source for the preview", "value": previewSpec()}
					result := `return {model_output:{id:saved.id,revision:saved.revision}};`
					if action == "deterministic_hint" {
						p["deterministic_answer"] = true
						result = `return {model_output:{id:saved.id,revision:saved.revision},answer:"Source saved, preview pending",completion:{status:"blocked",basis:"Preview not executed"}};`
					}
					p["program"] = fmt.Sprintf(`const saved=await tools.call("core.chat_context.save",%s);%s`, workflowJSON(args), result)
					p["declarations"] = []M{{"step_id": "save", "tool_id": "core.chat_context.save", "side_effects": true, "expected_result": "Source saved", "max_calls": 1, "require_review": false}}
					p["assertions"] = []string{"typeof saved.id==='string'"}
					// Reproduce the actual omission: no continue_execution flag.
					return p
				}
				if hash(input["understanding"]) != hash(goal) || !boolean(input, "program_in_progress") {
					t.Error("continuation lost the goal or batch mode")
				}
				var saved M
				for _, o := range workflowRecords(input["observations"]) {
					if o["status"] == "program_stage_completed" {
						saved = obj(o, "model_output")
					}
				}
				if !validUUID(str(saved, "id")) {
					t.Fatal("next stage has no saved source reference")
				}
				p["execution_step_id"] = "preview"
				p["program"] = fmt.Sprintf(`const result=await tools.call(%q,{context_id:%q,context_revision:%v});return {model_output:{preview_id:result.preview_id}};`, toolID, str(saved, "id"), num(saved, "revision"))
				p["declarations"] = []M{{"step_id": "preview", "tool_id": toolID, "side_effects": true, "expected_result": "Preview shown", "max_calls": 1, "require_review": false}}
				p["assertions"] = []string{"typeof result.preview_id==='string'"}
				return p
			}, nil, nil, func(input M) any {
				completionReviews++
				if action == "false_achieved" && completionReviews == 1 {
					if !boolean(input, "program_verified") || hash(input["understanding"]) != hash(goal) {
						t.Error("review did not receive the completed script and whole goal")
					}
					for _, observation := range workflowRecords(input["observations"]) {
						if observation["tool_id"] == toolID && observation["status"] == "COMPLETED" {
							t.Error("fixture already showed the missing preview")
						}
					}
					return M{"valid": false, "issues": []string{"Preview has not been shown; a promise to show it is not completion"}}
				}
				return M{"valid": true, "issues": []string{}}
			})
			s.processChat(t.Context())
			continued := false
			for i := 0; i < 50 && !continued; i++ {
				pumpToolWorkflow(t, s, 1)
				policyJob(t, s, func(q *request) {
					continued = num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='execution_plan_revised'`, turn["id"]), "n") == 1
				})
			}
			if !continued {
				t.Fatal("incomplete batch was delivered as the final answer")
			}
			restarted := New(s.Pool, s.Config, s.Version)
			pumpToolWorkflow(t, restarted, 40)
			step := obj(ragReaderInvoke(t, restarted, plugin, "workflow:component-claim", M{}, 200), "step")
			if step["component"] != toolID {
				t.Fatal("saved source did not reach preview", step)
			}
			ragReaderInvoke(t, restarted, plugin, "workflow:component-complete", previewBody(step), 200)
			pumpToolWorkflow(t, restarted, 30)
			row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
			wantPlanning := 1
			if action == "plan" {
				wantPlanning = 2
			}
			wantFinals, wantReviews := 2, 1
			if action == "false_achieved" {
				wantFinals, wantReviews = 3, 2
			}
			if row["status"] != "COMPLETED" || planning != wantPlanning || finals != wantFinals || completionReviews != wantReviews {
				t.Fatal("whole task did not complete", row["status"], row["error"], planning, finals, completionReviews)
			}
			policyJob(t, restarted, func(q *request) {
				for _, id := range []string{"core.chat_context.save", toolID} {
					if num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='tool' AND details->>'tool_id'=$2`, turn["id"], id), "n") != 1 {
						t.Error("completed operation repeated", id)
					}
				}
			})
		})
	}
}

func TestChatProgramIncompleteFinalRecoveryIsBounded(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Покажи учебную диаграмму", false)
	policyJob(t, s, func(q *request) {
		ledger := M{"synthetic": M{"status": "COMPLETED", "result": M{"id": newID()}}}
		agent := M{}
		for i := 0; i < 4; i++ {
			agent["program"] = M{"verified": true, "ledger": ledger, "model_output": M{"summary": "Source saved"}}
			decision := q.chatProgramFinalDecision(M{"action": "answer", "answer": "Not finished", "completion": M{"status": "blocked", "basis": "Preview not executed"}}, agent, original)
			if decision != nil {
				t.Fatal("incomplete result became a terminal answer")
			}
		}
		if q.one(`SELECT control_state FROM chat_requests WHERE id=$1`, original["id"])["control_state"] != "PAUSED" {
			t.Fatal("recovery can loop without a bound")
		}
		if hash(agent["program_ledger"]) != hash(ledger) {
			t.Fatal("recovery lost completed calls")
		}
		if num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='program_continued'`, original["id"]), "n") != 3 {
			t.Fatal("unexpected recovery count")
		}
	})
}
