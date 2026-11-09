package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func prepareSkillDecision(id string, args M) M {
	return M{"action": "prepare_skills", "calls": []M{{"tool_id": id, "arguments": args}}}
}

func TestChatSkillPreparationCoreContractsAlwaysKnown(t *testing.T) {
	for _, phase := range []string{"planning", "execution", "assessment"} {
		for _, tools := range [][]M{nil, {{"id": "synthetic.unrelated"}}} {
			input := M{"pipeline_phase": phase, "tools": tools}
			prompt := chatPipelinePrompt(phase, input)
			for _, required := range []string{"Ядерные функции чтения навыков известны всегда", "core.skills.read", "core.skills.read_file", "file_id", "offset", "limit", "Не ищи их через core.tools.search"} {
				if !strings.Contains(prompt, required) {
					t.Error("core skill function instructions depend on scenario or catalog", phase, required)
				}
			}
			var schema M
			check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
			for _, call := range []M{
				prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-method"}),
				prepareSkillDecision("core.skills.read_file", M{"file_id": "00000000-0000-4000-8000-000000000001", "offset": 0, "limit": 16000}),
			} {
				if problem := workflowSchemaProblem(schema, call); problem != "" {
					t.Error("core function unavailable without discovery", phase, problem)
				}
			}
			for _, call := range []M{
				prepareSkillDecision("core.skills.read", M{"file_id": "00000000-0000-4000-8000-000000000001"}),
				prepareSkillDecision("core.skills.read_file", M{"skill_id": "synthetic-method"}),
				prepareSkillDecision("core.tools.search", M{"skill_id": "synthetic-method"}),
			} {
				if workflowValidateSchema(schema, call) {
					t.Error("core function schema accepts another function's arguments", phase, call)
				}
			}
		}
	}
}

func TestChatSkillPreparationWireAndBatchGuards(t *testing.T) {
	tools := []M{{"id": "core.skills.read"}, {"id": "core.application.capabilities"}}
	for _, phase := range []string{"planning", "execution"} {
		var schema M
		check(json.Unmarshal(generationSchema("ChatStepPlan", M{"pipeline_phase": phase, "tools": tools}), &schema))
		decision := prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-method"})
		if problem := workflowSchemaProblem(schema, decision); problem != "" {
			t.Fatal("preparation unavailable", phase, problem)
		}
		if _, err := parseLLMContent(string(workflowJSON(decision)), "ChatStepPlan"); err != nil {
			t.Fatal("preparation rejected by response validator", err)
		}
		if workflowValidateSchema(schema, prepareSkillDecision("core.create_task", M{"title": "Unexpected task"})) {
			t.Fatal("preparation allows unrelated writes")
		}
	}
	var schema M
	check(json.Unmarshal(generationSchema("ChatStepPlan", M{"pipeline_phase": "execution", "tools": tools}), &schema))
	batch := M{"action": "batch", "execution_step_id": "synthetic_batch", "calls": []M{{"tool_id": "core.skills.read", "arguments": M{"skill_id": "synthetic-method"}}}, "step_complete": false}
	if workflowValidateSchema(schema, batch) {
		t.Fatal("batch schema offers skill reading instead of prepare_skills")
	}
}

func TestChatSkillPreparationBeforeCodeAndBetweenBatches(t *testing.T) {
	s := testServer(t)
	guide := strings.Repeat("a", 8000) + "GUIDE_COMPLETE"
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-method"), "references/guide.md": []byte(guide)}), "", 201)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-second")}), "", 201)
	stage, final := 0, 0
	fileID := ""
	chatWorkflowStepModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["pipeline_phase"] == "assessment" {
			final++
			return M{"action": "answer", "answer": "Методика применена.", "completion": M{"status": "achieved", "basis": "Prepared references applied"}}
		}
		stage++
		switch stage {
		case 1:
			return prepareSkillDecision("core.skills.search", M{"query": "synthetic-method"})
		case 2:
			if len(workflowRecords(obj(workflowRecords(input["skill_preparation"])[0], "result")["items"])) == 0 {
				t.Error("search result not delivered directly to planner")
			}
			return prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-method"})
		case 3:
			for _, skill := range workflowRecords(input["active_skills"]) {
				if skill["id"] == "synthetic-method" {
					if !strings.Contains(str(skill, "instructions"), "Synthetic style") {
						t.Error("full instructions absent before program generation")
					}
					for _, file := range workflowRecords(skill["files"]) {
						if file["path"] == "references/guide.md" {
							fileID = str(file, "id")
						}
					}
				}
			}
			return prepareSkillDecision("core.skills.read_file", M{"file_id": fileID, "limit": 8000})
		case 4:
			resources := workflowRecords(input["skill_resources"])
			if len(resources) != 1 || len(str(obj(resources[0], "result"), "text")) != 8000 || num(obj(resources[0], "result"), "next_offset") != 8000 {
				t.Error("first resource page absent or truncated")
			}
			return prepareSkillDecision("core.skills.read_file", M{"file_id": fileID, "offset": 8000, "limit": 8000})
		case 6:
			if input["pipeline_phase"] != "execution" {
				t.Error("batch execution state lost")
			}
			return prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-second"})
		case 5, 7:
			resources := workflowRecords(input["skill_resources"])
			text := ""
			for _, resource := range resources {
				text += str(obj(resource, "result"), "text")
			}
			if len(text) != len(guide) || !strings.Contains(text, "GUIDE_COMPLETE") {
				t.Error("planner lost full paginated reference before calling tools")
			}
			if stage == 5 {
				return M{"action": "batch", "calls": []M{{"tool_id": "core.chat_context.save", "arguments": M{"title": "Prepared model", "value": M{"guide": "GUIDE_COMPLETE"}}}}, "step_complete": false}
			}
			return M{"action": "batch", "calls": []M{}, "step_complete": true, "step_result": "Методика применена к сохранённой модели"}
		default:
			t.Errorf("unexpected extra planning step %d", stage)
			return syntheticChatBatch()
		}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Примени учебную методику и сохрани модель."}, 202).(map[string]any))
	s.processChat(t.Context())
	for i := 0; i < 60 && stage < 4; i++ {
		pumpToolWorkflow(t, s, 1)
	}
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 100)
	row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || stage != 7 || final != 1 {
		t.Fatal("preparation disrupted execution", row["status"], row["error"], stage, final)
	}
	policyJob(t, restarted, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 1 {
			t.Error("skill reading entered a batch or saved model repeated")
		}
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='skill_preparation'`, turn["id"]), "n") != 5 {
			t.Error("preparation activity missing")
		}
	})
}

func TestChatSkillPreparationRejectsWritesAndInvalidatesResources(t *testing.T) {
	s := testServer(t)
	installed := installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-method"), "references/guide.md": []byte("OLD_PRIVATE_GUIDE")}), "", 201)
	original := chatContextFixture(t, s, "", "Учебная методика", false)
	agent := M{}
	policyJob(t, s, func(q *request) {
		q.chatPrepareSkills(prepareSkillDecision("core.create_task", M{"title": "Forbidden write"}), agent, original)
		if num(q.one(`SELECT count(*) n FROM tasks WHERE title='Forbidden write'`), "n") != 0 || len(workflowRecords(agent["skill_preparation"])) != 1 {
			t.Fatal("preparation dispatched unrelated tool")
		}
		q.chatPrepareSkills(prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-method"}), agent, original)
		id := q.one(`SELECT id FROM skill_files WHERE skill_id='synthetic-method' AND path='references/guide.md'`)["id"]
		q.chatPrepareSkills(prepareSkillDecision("core.skills.read_file", M{"file_id": id}), agent, original)
		if !strings.Contains(string(workflowJSON(q.chatSkillResourceContext(agent["skill_resource_refs"], q.chatActiveSkills(agent)))), "OLD_PRIVATE_GUIDE") {
			t.Fatal("fixture reference not loaded")
		}
		q.exec(`UPDATE installed_skills SET enabled=false WHERE id='synthetic-method'`)
		if strings.Contains(string(workflowJSON(q.chatSkillResourceContext(agent["skill_resource_refs"], q.chatActiveSkills(agent)))), "OLD_PRIVATE_GUIDE") {
			t.Fatal("disabled instructions still exposed")
		}
		q.exec(`UPDATE installed_skills SET enabled=true WHERE id='synthetic-method'`)
	})
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-method"), "references/guide.md": []byte("NEW_GUIDE")}), "?replace_digest="+str(installed, "digest"), 200)
	policyJob(t, s, func(q *request) {
		if strings.Contains(string(workflowJSON(q.chatSkillResourceContext(agent["skill_resource_refs"], q.chatActiveSkills(agent)))), "OLD_PRIVATE_GUIDE") {
			t.Fatal("stale reference survived package update")
		}
	})
}

func TestChatSkillPreparationAfterRejectedSkillCall(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-method")}), "", 201)
	stage, final := 0, 0
	chatWorkflowStepModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["pipeline_phase"] == "assessment" {
			final++
			return M{"action": "answer", "answer": "Готово.", "completion": M{"status": "achieved", "basis": "Corrected batch completed"}}
		}
		stage++
		switch stage {
		case 1:
			return M{"action": "batch", "calls": []M{{"tool_id": "core.skills.read", "arguments": M{"skill_id": "synthetic-method"}}}, "step_complete": false}
		case 2:
			if !strings.Contains(str(obj(input, "decision_error"), "message"), "prepare_skills") {
				t.Error("rejected call did not explain the preparation route", input["decision_error"])
			}
			return prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-method"})
		case 3:
			if len(workflowRecords(input["active_skills"])) == 0 {
				t.Error("new batch generated without prepared instructions")
			}
			return M{"action": "batch", "calls": []M{{"tool_id": "core.chat_context.save", "arguments": M{"title": "Retained model", "value": M{"count": 1}}}}, "step_complete": true, "step_result": "Модель сохранена"}
		}
		t.Errorf("unexpected replanning stage %d", stage)
		return syntheticChatBatch()
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Сохрани учебную модель и примени методику."}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 100)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || stage != 3 || final != 1 {
		t.Fatal("rejected call did not lead through preparation to a new batch", row["status"], row["error"], stage, final)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 1 {
			t.Error("completed write repeated or forbidden skill call dispatched")
		}
	})
}

func TestChatSkillPreparationAfterMistakenToolSearch(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-method")}), "", 201)
	stage, final := 0, 0
	var revision string
	chatWorkflowStepModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["pipeline_phase"] == "assessment" {
			final++
			return M{"action": "answer", "answer": "Методика прочитана.", "completion": M{"status": "achieved", "basis": "Instructions were loaded into active_skills"}}
		}
		stage++
		switch stage {
		case 1:
			return M{"action": "batch", "calls": []M{{"tool_id": "core.tools.search", "arguments": M{"skill_id": "synthetic-method"}}}, "step_complete": false,
				"step_result": "Ошибка вызова: использован неверный инструмент core.tools.search вместо core.skills.read. Исправляю вызов на следующий батч."}
		case 2:
			state := obj(input, "execution_plan")
			revision = str(state, "revision")
			if num(state, "cursor") != 0 || len(workflowRecords(state["completed"])) != 0 || len(obj(input, "artifacts")) != 0 {
				t.Error("claimed correction completed the step or created evidence")
			}
			if len(obj(input, "execution_step_problem")) == 0 {
				t.Error("an incomplete failed batch was reported as successful enrichment")
			}
			found := false
			for _, observation := range workflowRecords(input["observations"]) {
				if observation["tool_id"] == "core.tools.search" && observation["status"] == "invalid_call" {
					found = true
					for _, required := range []string{"query", "prepare_skills", "core.skills.read"} {
						if !strings.Contains(str(observation, "error"), required) {
							t.Error("argument error did not explain how to correct the actual call", required)
						}
					}
				}
			}
			if !found {
				t.Error("wrong discovery arguments were not rejected")
			}
			return prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-method"})
		case 3:
			state := obj(input, "execution_plan")
			if str(state, "revision") != revision || num(state, "cursor") != 0 {
				t.Error("preparing the skill changed the accepted plan or cursor")
			}
			if len(workflowRecords(input["active_skills"])) != 1 {
				t.Error("corrected decision did not load the method instructions")
			}
			return M{"action": "batch", "calls": []M{}, "step_complete": true, "step_result": "Методика доступна в active_skills"}
		default:
			t.Errorf("unexpected extra decision %d", stage)
			return syntheticChatBatch()
		}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай учебную методику."}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 100)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || stage != 3 || final != 1 {
		t.Fatal("wrong tool search did not recover through skill preparation", row["status"], row["error"], stage, final)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 0 {
			t.Error("wrong discovery call was dispatched as a tool")
		}
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='skill_preparation'`, turn["id"]), "n") != 1 {
			t.Error("corrected skill read was skipped or repeated")
		}
	})
}
