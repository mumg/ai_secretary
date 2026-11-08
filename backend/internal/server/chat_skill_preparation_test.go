package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func prepareSkillDecision(id string, args M) M {
	return M{"action": "prepare_skills", "calls": []M{{"tool_id": id, "arguments": args}}}
}

func TestChatSkillPreparationWireAndProgramGuards(t *testing.T) {
	for _, inProgress := range []bool{false, true} {
		var schema M
		check(json.Unmarshal(generationSchema("ChatProgramPlan", M{"program_in_progress": inProgress, "tools": []M{{"id": "core.skills.read"}, {"id": "core.application.capabilities"}}}), &schema))
		decision := prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-method"})
		if problem := workflowSchemaProblem(schema, decision); problem != "" {
			t.Fatal("preparation unavailable", problem)
		}
		if _, err := parseLLMContent(string(workflowJSON(decision)), "ChatProgramPlan"); err != nil {
			t.Fatal("preparation rejected by response validator", err)
		}
		if workflowValidateSchema(schema, prepareSkillDecision("core.create_task", M{"title": "Unexpected task"})) {
			t.Fatal("preparation allows unrelated writes")
		}
	}
	for _, id := range []string{"core.skills.search", "core.skills.read", "core.skills.read_file"} {
		if _, err := chatProgramCompile(fmt.Sprintf(`return await tools.call(%q,{});`, id)); err == nil || !strings.Contains(err.Error(), "prepare_skills") {
			t.Fatal("literal reading was not rejected before execution", id, err)
		}
		plan := syntheticChatProgram()
		plan["declarations"] = []M{{"step_id": "read", "tool_id": id, "max_calls": 1}}
		if problem := chatProgramValidation(plan, []M{{"id": id}}); !strings.Contains(problem, "prepare_skills") {
			t.Fatal("forbidden declaration accepted", problem)
		}
		if problem := chatProgramCallProblem(M{}, M{"tool_id": id}, M{"id": id}); !strings.Contains(problem, "prepare_skills") {
			t.Fatal("computed or discovered call bypassed prohibition", problem)
		}
	}
}

func TestChatSkillPreparationBeforeCodeAndBetweenBatches(t *testing.T) {
	s := testServer(t)
	guide := strings.Repeat("a", 8000) + "GUIDE_COMPLETE"
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-method"), "references/guide.md": []byte(guide)}), "", 201)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-second")}), "", 201)
	stage, final := 0, 0
	fileID := ""
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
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
			if !boolean(input, "program_in_progress") {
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
				t.Error("planner lost full paginated reference before writing code")
			}
			plan := syntheticChatProgram()
			plan["program"] = `const saved=await tools.call("core.chat_context.save",{title:"Prepared model",value:{guide:"GUIDE_COMPLETE"}});return {model_output:{id:saved.id}};`
			plan["declarations"] = []M{{"step_id": "save", "tool_id": "core.chat_context.save", "side_effects": true, "max_calls": 1, "expected_result": "Prepared model saved", "require_review": false}}
			plan["assertions"], plan["continue_execution"] = []string{"typeof saved.id==='string'"}, stage == 5
			return plan
		default:
			t.Errorf("unexpected extra planning step %d", stage)
			return syntheticChatProgram()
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
			t.Error("skill reading entered the program or saved model repeated")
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

func TestChatSkillPreparationAfterForbiddenDynamicCall(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-method")}), "", 201)
	stage, final := 0, 0
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			final++
			return M{"action": "answer", "answer": "Готово.", "completion": M{"status": "achieved", "basis": "Corrected program completed"}}
		}
		stage++
		if stage == 2 {
			if !strings.Contains(str(obj(input, "program_error"), "message"), "prepare_skills") {
				t.Error("forbidden call did not explain the preparation route", input["program_error"])
			}
			return prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-method"})
		}
		if stage > 3 {
			t.Errorf("unexpected replanning stage %d", stage)
		}
		p := syntheticChatProgram()
		p["program"] = `const saved=await tools.call("core.chat_context.save",{title:"Retained model",value:{count:1}},{step_id:"save"});`
		p["declarations"] = []M{{"step_id": "save", "tool_id": "core.chat_context.save", "side_effects": true, "max_calls": 1, "expected_result": "Model saved", "require_review": false}}
		if stage == 1 {
			p["program"] = str(p, "program") + ` const id=["core","skills","read"].join("."); await tools.call(id,{skill_id:"synthetic-method"},{step_id:"method"});`
			p["declarations"] = append(p["declarations"].([]M), M{"step_id": "method", "tool_id": "", "tool_query": "synthetic method", "max_calls": 1, "side_effects": false, "expected_result": "Method", "require_review": false})
			p["call_budget"] = 2
		} else {
			if len(workflowRecords(input["active_skills"])) == 0 {
				t.Error("new program generated without prepared instructions")
			}
		}
		p["program"] = str(p, "program") + ` return {model_output:{id:saved.id}};`
		p["assertions"] = []string{"typeof saved.id==='string'"}
		return p
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Сохрани учебную модель и примени методику."}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 100)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || stage != 3 || final != 1 {
		t.Fatal("blocked call did not lead through preparation to a new program", row["status"], row["error"], stage, final)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 1 {
			t.Error("completed write repeated or forbidden skill call dispatched")
		}
		if q.one(`SELECT details->>'corrections' AS n FROM chat_activity WHERE request_id=$1 AND kind='program_corrected' ORDER BY created_at DESC LIMIT 1`, turn["id"])["n"] != "1" {
			t.Error("preparation consumed a program correction")
		}
	})
}
