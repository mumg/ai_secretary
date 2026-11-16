package server

import "testing"

func TestChatExhaustiveSourceIntentCannotUseSnippetOnlyAnswer(t *testing.T) {
	for _, full := range []bool{true, false} {
		t.Run(map[bool]string{true: "complete_inventory", false: "point_fact"}[full], func(t *testing.T) {
			s := testServer(t)
			query := "Какая версия хранилища указана для учебного сервиса?"
			if full {
				query = "Подготовь для руководителя полный список технологий и версий по всем сервисам учебного продукта."
			}
			turn := chatContextFixture(t, s, "", query, false)
			chatWorkflowModel(t, s, func(input M) any {
				if !boolean(input, "classification_only") {
					t.Error("intent routing invoked archive answer generation")
				}
				return M{"category": "search", "requires_complete_sources": full}
			})
			artifactTestJob(t, s, func(q *request) {
				q.workflowRun = M{"mode": "live", "object_type": "chat", "object_id": turn["id"]}
				result := q.chatManageWorkflow(turn, func(chatUpdate) {})
				if full && !boolean(result, "tool_agent") {
					t.Fatal("complete source inventory was routed to snippet-only answering")
				}
				if !full && result != nil {
					t.Fatal("point fact unnecessarily entered the full execution pipeline")
				}
			})
		})
	}
}

func TestChatSelectedSkillRouteKeepsCompleteSourceScope(t *testing.T) {
	chatSkillRouteScopeFixture(t, false)
}
func TestChatAutomaticSkillRouteKeepsCompleteSourceScope(t *testing.T) {
	chatSkillRouteScopeFixture(t, true)
}
func chatSkillRouteScopeFixture(t *testing.T, automatic bool) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("inventory-method")}), "", 201)
	turn := chatContextFixture(t, s, "", "дай список технологий в виде таблицы", false)
	contextSave(t, s, turn, M{"title": "Учебная запись", "value": M{"text": "Нейтральные сведения"}})
	planned := false
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "skill_selection") {
			return M{"skill_ids": []string{}}
		}
		if boolean(input, "classification_only") {
			return M{"category": "tools", "requires_complete_sources": true, "continuation_request_id": nil}
		}
		planned = true
		if !boolean(input, "requires_complete_sources") {
			t.Error("the selected-method route lost the source scope before planning")
		}
		return M{"action": "plan", "understanding": syntheticChatUnderstanding(), "execution_plan": syntheticExecutionSteps()}
	}, nil, nil, nil, nil, nil, func(M) any {
		if automatic {
			return M{"skill_ids": []string{"inventory-method"}}
		}
		return M{"skill_ids": []string{}}
	})
	artifactTestJob(t, s, func(q *request) {
		parent := q.wfOne("SELECT * FROM wf_runs ORDER BY created_at DESC LIMIT 1")
		step := q.wfOne("SELECT * FROM wf_steps WHERE run_id=$1 ORDER BY created_at DESC LIMIT 1", parent["id"])
		env := workflowClone(obj(parent, "input"))
		env["original"] = turn
		c := M{}
		if !automatic {
			chatRememberSkill(c, q.skillRead("inventory-method"))
		}
		env["context"] = c
		q.workflowRun = parent
		q.workflowChatAnswer(workflowNode{}, env, step, parent)
		if !planned || !boolean(c, "requires_complete_sources") || !boolean(obj(c, "tool_agent"), "requires_complete_sources") {
			t.Fatal("selected-method classification did not reach the executor's scope")
		}
	})
}
