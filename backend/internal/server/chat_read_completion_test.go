package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestChatExecutionSchemaPinsCurrentStep(t *testing.T) {
	for _, tools := range [][]M{nil, {{"id": "core.memory.search"}}} {
		input := M{"pipeline_phase": "execution", "execution_step": M{"id": "read_reference"}, "tools": tools}
		var schema M
		check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
		batch := M{"action": "batch", "execution_step_id": "answer", "calls": []M{}, "finish": M{"action": "verify", "achievements": []string{"Reference is read"}}}
		if workflowValidateSchema(schema, batch) {
			t.Error("generation permits another step ID instead of the accepted cursor")
		}
		batch["execution_step_id"] = "read_reference"
		if problem := workflowSchemaProblem(schema, batch); problem != "" {
			t.Error("already satisfied step cannot close without another read", problem)
		}
	}
}

func TestChatVerifiedGoalCanFinishAfterSuccessfulPreview(t *testing.T) {
	for _, validReview := range []bool{true, false} {
		name := "verified"
		if !validReview {
			name = "review_rejects"
		}
		t.Run(name, func(t *testing.T) {
			s, plugin, session, turn := previewFixture(t)
			saved := contextSave(t, s, turn, M{"title": "Synthetic preview source", "value": previewSpec()})
			calls, reviews, batchReviews := 0, 0, 0
			chatWorkflowModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				if input["pipeline_phase"] == "planning" {
					return M{"action": "plan", "understanding": M{"goal": turn["query"], "scope": []string{"Only preview page two"}, "completion_criteria": []string{"Requested page displayed"}}, "execution_plan": []M{
						{"id": "render", "title": "Render requested page", "expected_result": "Preview is displayed"},
						{"id": "report", "title": "Report the result", "expected_result": "User received the final answer"},
					}}
				}
				calls++
				if calls == 1 {
					return M{"action": "batch", "execution_step_id": "render", "calls": []M{{"tool_id": str(plugin, "id") + ":preview", "arguments": M{"context_id": saved["id"], "context_revision": 1, "page": 2}}}, "finish": M{"action": "verify", "achievements": []string{"Only requested page two is displayed"}}}
				}
				// The planned verifier advances the cursor; no extra decision
				// needs to close the step or pretend success is blocked.
				answer := M{"action": "answer", "answer": "Показана вторая страница.", "completion": M{"status": "achieved", "basis": "Preview tool completed and displayed the requested page"}}
				if !validReview {
					obj(answer, "completion")["status"] = "blocked"
				}
				return answer
			}, nil, nil, func(input M) any {
				reviews++
				confirmed := false
				for _, observation := range workflowRecords(input["observations"]) {
					confirmed = confirmed || observation["tool_id"] == str(plugin, "id")+":preview" && observation["status"] == "COMPLETED"
				}
				valid := validReview && confirmed && input["review_mode"] == "achieved"
				issues := []string{}
				if !valid {
					issues = append(issues, "Claimed completion is not accepted; successful preview cannot be reported as blocked")
				}
				return M{"valid": valid, "issues": issues}
			}, nil, func(input M) any {
				batchReviews++
				achievements := workflowRecords(input["achievements_to_verify"])
				if len(achievements) != 2 || achievements[0]["achievement"] != "Only requested page two is displayed" || achievements[1]["achievement"] != "Preview is displayed" {
					t.Error("verifier lost the batch checklist or accepted step expectation", achievements)
				}
				status := "not_met"
				if validReview {
					status = "met"
				}
				checks := []M{}
				for _, achievement := range achievements {
					checks = append(checks, M{"achievement_id": achievement["achievement_id"], "status": status, "evidence": "The actual requested page was rendered"})
				}
				return M{"checks": checks}
			})
			s.processChat(t.Context())
			pumpToolWorkflow(t, s, 30)
			step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
			ragReaderInvoke(t, s, plugin, "workflow:component-complete", previewBody(step), 200)
			pumpToolWorkflow(t, s, 100)
			row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
			if validReview {
				if row["status"] != "COMPLETED" || row["control_state"] == "PAUSED" || calls != 2 || reviews != 1 || batchReviews != 1 {
					t.Error("successful preview is trapped by an unfinished plan cursor", row["status"], row["control_state"], calls, reviews, batchReviews)
				}
			} else if row["status"] == "COMPLETED" || reviews == 0 {
				t.Error("early answer bypassed independent completion review", row["status"], reviews)
			}
			view := previewGet(t, s, session)
			if len(workflowRecords(view["pages"])) != 1 || workflowRecords(view["pages"])[0]["page_key"] != "second" {
				t.Error("final-answer handling changed the actual preview")
			}
			policyJob(t, s, func(q *request) {
				if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool' AND details->>'tool_id'=$2`, turn["id"], str(plugin, "id")+":preview"), "n") != 1 {
					t.Error("completion repeated the successful preview")
				}
				if validReview {
					agent := obj(q.wfOne(`SELECT output#>'{context,tool_agent}' AS agent FROM wf_runs WHERE object_id=$1 AND output#>'{context,tool_agent}' IS NOT NULL ORDER BY updated_at DESC LIMIT 1`, turn["id"]), "agent")
					plan := obj(agent, "execution_plan")
					if num(plan, "cursor") != 1 || len(workflowRecords(plan["completed"])) != 1 {
						t.Error("goal completion fabricated execution of the remaining report step", plan)
					}
				}
			})
		})
	}
}

func TestChatReadOnlyPlanFinishesAfterRejectedBlockedAnswer(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-read-method"), "references/guide.md": []byte("Synthetic reference already read.")}), "", 201)
	stage, reviews := 0, 0
	var fileID string
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["pipeline_phase"] == "planning" {
			return M{"action": "plan", "understanding": M{"goal": "Read a synthetic method and reference", "scope": []string{"Read only"}, "completion_criteria": []string{"Instructions and reference are read"}}, "execution_plan": []M{
				{"id": "read_reference", "title": "Read the method and reference", "expected_result": "Reference instructions are available"},
				{"id": "report", "title": "Summarize the reads", "expected_result": "Facts for the final answer are ready"},
			}}
		}
		if input["pipeline_phase"] == "assessment" {
			return M{"action": "answer", "answer": "Методика и справочник прочитаны.", "completion": M{"status": "achieved", "basis": "Prepared instructions and resource are available"}}
		}
		stage++
		switch stage {
		case 1:
			return prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-read-method"})
		case 2:
			for _, skill := range workflowRecords(input["active_skills"]) {
				for _, file := range workflowRecords(skill["files"]) {
					if file["path"] == "references/guide.md" {
						fileID = str(file, "id")
					}
				}
			}
			return prepareSkillDecision("core.skills.read_file", M{"file_id": fileID})
		case 3:
			return M{"action": "answer", "answer": "Все чтения выполнены, препятствий нет.", "completion": M{"status": "blocked", "basis": "The reads are already done"}}
		case 4:
			problem := obj(input, "execution_step_problem")
			if problem["execution_step_id"] != "read_reference" || !strings.Contains(str(problem, "error"), "finish:") || !strings.Contains(str(problem, "error"), "не перечитывай") {
				t.Error("rejected blocked answer provides no executable way out of rereading", problem)
			}
			resources := workflowRecords(input["skill_resources"])
			if len(resources) != 1 || obj(resources[0], "result")["next_offset"] != nil {
				t.Error("completed reference evidence was lost")
			}
			return syntheticStepBatch("read_reference", true)
		case 5:
			return syntheticStepBatch("report", true)
		default:
			t.Errorf("read-only plan entered another preparation loop: %d", stage)
			return syntheticStepBatch(str(obj(input, "execution_step"), "id"), true)
		}
	}, nil, nil, func(input M) any {
		reviews++
		if input["review_mode"] == "blocked" {
			return M{"valid": false, "issues": []string{"All reads are already done; blocked is not an actual obstacle"}}
		}
		return M{"valid": true, "issues": []string{}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай учебную методику и справочник; никаких изменений."}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 100)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || row["control_state"] == "PAUSED" || stage != 5 || reviews != 2 {
		t.Fatal("read-only task did not reach a reviewed final answer", row["status"], row["error"], stage, reviews)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='skill_preparation'`, turn["id"]), "n") != 2 {
			t.Error("completed skill or resource was read again")
		}
	})
}
