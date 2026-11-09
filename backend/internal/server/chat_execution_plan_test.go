package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func syntheticExecutionSteps() []M {
	return []M{
		{"id": "learn", "title": "Изучить учебные данные", "expected_result": "Учебный источник сохранён и проверен"},
		{"id": "deliver", "title": "Подготовить учебный результат", "expected_result": "Результат сохранён"},
	}
}

func TestChatExecutionPlanEnrichmentAndOrdering(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-pipeline"), "references/guide.md": []byte("Synthetic guidance")}), "", 201)
	original := chatContextFixture(t, s, "", "Подготовь учебный результат", false)
	policyJob(t, s, func(q *request) {
		agent := M{"goal_reviewed": true, "program_static_attempts": 1}
		decision := M{"action": "plan", "understanding": syntheticChatProgram()["understanding"], "execution_plan": syntheticExecutionSteps()}
		if problem := q.chatExecutionPlanAccept(decision, agent, original, original); problem != "" {
			t.Fatal(problem)
		}
		before := hash(pick(agent, "execution_plan", "current_step", "understanding", "program_static_attempts", "goal_reviewed"))
		file := q.one(`SELECT id FROM skill_files WHERE skill_id='synthetic-pipeline' AND path='references/guide.md'`)
		q.chatPrepareSkills(M{"action": "prepare_skills", "calls": []M{{"tool_id": "core.skills.read", "arguments": M{"skill_id": "synthetic-pipeline"}}, {"tool_id": "core.skills.read_file", "arguments": M{"file_id": file["id"]}}}}, agent, original)
		if hash(pick(agent, "execution_plan", "current_step", "understanding", "program_static_attempts", "goal_reviewed")) != before {
			t.Fatal("skill enrichment changed accepted execution state")
		}
		plan := syntheticChatProgram()
		plan["execution_step_id"] = "deliver"
		if problem := q.chatProgramAccept(plan, M{}, agent, original, original, q.toolCatalog()); !strings.Contains(problem, "learn") {
			t.Fatal("out-of-order script was accepted", problem)
		}
		changed := M{"execution_plan": []M{syntheticExecutionSteps()[1]}}
		if _, problem := chatExecutionPlanCandidate(changed, agent); problem == "" {
			t.Fatal("plan changed without a reason")
		}
		// Replay of a successful enrichment keeps both the plan revision and cursor.
		plan["execution_step_id"], plan["step_complete"] = "learn", false
		agent["program"] = M{"plan": plan, "verified": true, "model_output": M{"summary": "New facts"}, "ledger": M{"saved": M{"status": "COMPLETED"}}}
		agent = workflowClone(agent)
		if !q.chatExecutionPlanAdvance(agent, original) || hash(pick(agent, "execution_plan", "current_step", "understanding", "program_static_attempts", "goal_reviewed")) != before {
			t.Fatal("enrichment advanced or replaced the plan")
		}
		if len(obj(agent, "program_ledger")) != 1 || num(agent, "program_completion_retries") != 0 {
			t.Fatal("enrichment lost execution evidence or consumed a replan retry")
		}
	})
}

func TestChatExecutionPipelineReplansInFinalResponseAfterRestart(t *testing.T) {
	for _, replacement := range []string{"program", "plan"} {
		t.Run(replacement, func(t *testing.T) {
			s := testServer(t)
			installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-pipeline"), "references/guide.md": []byte(strings.Repeat("Synthetic guidance. ", 20))}), "", 201)
			var fileID string
			policyJob(t, s, func(q *request) {
				fileID = str(q.one(`SELECT id FROM skill_files WHERE skill_id='synthetic-pipeline' AND path='references/guide.md'`), "id")
			})
			stage, finals := 0, 0
			var revision, sourceID, resultID string
			goal := M{"goal": "Prepare and verify a synthetic result", "scope": []string{"Synthetic data"}, "completion_criteria": []string{"Source checked", "Result saved and verified"}}
			program := func(step, tool, code string, assertions []string, complete bool) M {
				p := syntheticChatProgram()
				p["understanding"], p["execution_step_id"], p["step_complete"] = goal, step, complete
				p["program"], p["assertions"] = code, assertions
				p["declarations"] = []M{{"step_id": "call", "tool_id": tool, "side_effects": tool == "core.chat_context.save", "expected_result": "Synthetic result", "max_calls": 1, "require_review": false}}
				return p
			}
			verify := func() M {
				return program("verify", "core.chat_context.read", fmt.Sprintf(`const r=await tools.call("core.chat_context.read",{id:%q,revision:1,full:true});return {model_output:{checked:r.value.marker}};`, resultID), []string{`r.value.marker==="result"`}, true)
			}
			chatWorkflowProgramModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				if boolean(input, "program_verified") {
					finals++
					if stage < 7 {
						t.Error("goal assessment ran before the last planned step")
					}
					if finals == 1 {
						resultID = str(obj(obj(input, "program_result"), "model_output"), "id")
						p := M{"action": "plan", "understanding": goal}
						if replacement == "program" {
							p = verify()
						}
						p["execution_plan"] = []M{{"id": "verify", "title": "Проверить результат", "expected_result": "Проверено содержимое сохранённого результата"}}
						p["replan_reason"] = "The saved result has not yet been read back and checked"
						return p
					}
					return M{"action": "answer", "answer": "Учебный результат подготовлен и проверен.", "completion": M{"status": "achieved", "basis": "All synthetic criteria verified"}}
				}
				stage++
				if stage == 1 {
					return M{"action": "plan", "understanding": goal, "execution_plan": syntheticExecutionSteps()}
				}
				state := obj(input, "execution_plan")
				if stage == 2 {
					revision = str(state, "revision")
				}
				if stage <= 7 && (str(state, "revision") != revision || num(state, "generation") != 1) {
					t.Error("execution or enrichment regenerated the accepted plan")
				}
				if stage < 7 && str(obj(input, "execution_step"), "id") != "learn" {
					t.Error("enrichment skipped the current step")
				}
				switch stage {
				case 2:
					return prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-pipeline"})
				case 3:
					return prepareSkillDecision("core.skills.read_file", M{"file_id": fileID, "limit": 100})
				case 4:
					return program("learn", "core.chat_context.save", `const r=await tools.call("core.chat_context.save",{title:"Synthetic pipeline source",value:{marker:"source"}});return {model_output:{id:r.id}};`, []string{`typeof r.id==="string"`}, false)
				case 5:
					for _, o := range workflowRecords(input["observations"]) {
						if o["status"] == "program_stage_completed" {
							sourceID = str(obj(o, "model_output"), "id")
						}
					}
					return prepareSkillDecision("core.skills.read_file", M{"file_id": fileID, "offset": 100, "limit": 1000})
				case 6:
					if !validUUID(sourceID) || len(workflowRecords(input["skill_resources"])) != 2 {
						t.Error("restart or enrichment lost source or skill pages")
					}
					return program("learn", "core.chat_context.read", fmt.Sprintf(`const r=await tools.call("core.chat_context.read",{id:%q,revision:1,full:true});return {model_output:{source_checked:true}};`, sourceID), []string{`r.value.marker==="source"`}, true)
				case 7:
					return program("deliver", "core.chat_context.save", `const r=await tools.call("core.chat_context.save",{title:"Synthetic pipeline result",value:{marker:"result"}});return {model_output:{id:r.id}};`, []string{`typeof r.id==="string"`}, true)
				case 8:
					if replacement != "plan" || str(obj(input, "execution_step"), "id") != "verify" {
						t.Error("final assessment caused a redundant planning call")
					}
					return verify()
				}
				t.Errorf("unexpected model turn %d", stage)
				return syntheticChatProgram()
			})
			session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
			turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Prepare and verify a synthetic result"}, 202).(map[string]any))
			s.processChat(t.Context())
			enriched := false
			for i := 0; i < 80 && !enriched; i++ {
				pumpToolWorkflow(t, s, 1)
				policyJob(t, s, func(q *request) {
					enriched = num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='execution_step_enriched'`, turn["id"]), "n") == 1
				})
			}
			if !enriched {
				t.Fatal("did not reach enrichment checkpoint")
			}
			restarted := New(s.Pool, s.Config, s.Version)
			pumpToolWorkflow(t, restarted, 140)
			row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
			wantStages := 7
			if replacement == "plan" {
				wantStages++
			}
			if row["status"] != "COMPLETED" || stage != wantStages || finals != 2 {
				t.Fatal("pipeline did not finish with one final response per assessment", row["status"], row["error"], stage, finals)
			}
			policyJob(t, restarted, func(q *request) {
				for kind, want := range map[string]int{"execution_plan_created": 1, "execution_plan_revised": 1, "execution_step_completed": 3, "execution_step_enriched": 1, "skill_preparation": 3} {
					if got := int(num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind=$2`, turn["id"], kind), "n")); got != want {
						t.Error(kind, got, want)
					}
				}
				for _, title := range []string{"Synthetic pipeline source", "Synthetic pipeline result"} {
					if num(q.one(`SELECT count(*) n FROM chat_context_items WHERE session_id=$1 AND title=$2`, row["session_id"], title), "n") != 1 {
						t.Error("replanning or restart repeated a completed write", title)
					}
				}
			})
		})
	}
}

func TestChatExecutionPlanFinalWire(t *testing.T) {
	input := M{"program_in_progress": true, "tools": []M{{"id": "core.application.capabilities"}}}
	for _, name := range []string{"ChatProgramPlan", "ChatProgramFinal"} {
		var schema M
		check(json.Unmarshal(generationSchema(name, input), &schema))
		decision := M{"action": "plan", "understanding": syntheticChatProgram()["understanding"], "execution_plan": syntheticExecutionSteps(), "replan_reason": "Synthetic missing criterion"}
		if problem := workflowSchemaProblem(schema, decision); problem != "" {
			t.Fatal(name, problem)
		}
		if problem := workflowSchemaProblem(schema, prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-pipeline"})); problem != "" {
			t.Fatal("enrichment must be available without replanning", name, problem)
		}
		if name == "ChatProgramFinal" {
			p := syntheticChatProgram()
			p["execution_plan"], p["execution_step_id"], p["replan_reason"] = syntheticExecutionSteps(), "learn", "Synthetic missing criterion"
			if problem := workflowSchemaProblem(schema, p); problem != "" {
				t.Fatal("final assessment cannot directly supply executable replan", problem)
			}
			if workflowSchemaProblem(schema, M{"action": "continue", "remaining": "Make another LLM call for a plan"}) == "" {
				t.Fatal("final schema permits an empty replanning round")
			}
		}
	}
}

func TestChatExecutionPlanScriptFailureKeepsPriorWrites(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-repair")}), "", 201)
	plans, finals := 0, 0
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			finals++
			return M{"action": "answer", "answer": "Учебные данные сохранены.", "completion": M{"status": "achieved", "basis": "Corrected assertion verified"}}
		}
		plans++
		if plans > 1 && (len(obj(input, "program_error")) == 0 || num(obj(input, "execution_plan"), "cursor") != 0) {
			t.Error("failed step advanced or lost the failure report")
		}
		if plans == 2 {
			return prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-repair"})
		}
		p := syntheticChatProgram()
		id := "save"
		if plans > 1 {
			id = "repair"
			p["replan_reason"] = "The synthetic assertion was wrong; reuse the completed save and verify its ID"
		}
		p["execution_plan"] = []M{{"id": id, "title": "Сохранить и проверить данные", "expected_result": "Идентификатор сохранённой записи подтверждён"}}
		p["execution_step_id"] = id
		p["program"] = `const r=await tools.call("core.chat_context.save",{title:"Synthetic failure source",value:{marker:"saved"}});return {model_output:{id:r.id}};`
		p["declarations"] = []M{{"step_id": "save", "tool_id": "core.chat_context.save", "side_effects": true, "expected_result": "Saved", "max_calls": 1, "require_review": false}}
		p["assertions"] = []string{"false"}
		if plans > 1 {
			p["assertions"] = []string{`typeof r.id==="string"`}
		}
		return p
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Сохрани учебные данные"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 100)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || plans != 3 || finals != 1 {
		t.Fatal("script failure did not recover through enrichment and replanning", row["status"], row["error"], plans, finals)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_context_items WHERE session_id=$1 AND title='Synthetic failure source'`, row["session_id"]), "n") != 1 {
			t.Fatal("replanning repeated the completed save")
		}
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='execution_plan_revised'`, turn["id"]), "n") != 1 {
			t.Fatal("skill read triggered another plan revision")
		}
	})
}

func TestChatExecutionPlanFinalEnrichmentDoesNotConsumeRetries(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-final"), "references/guide.md": []byte(strings.Repeat("Synthetic final guidance. ", 100))}), "", 201)
	var fileID string
	policyJob(t, s, func(q *request) {
		fileID = str(q.one(`SELECT id FROM skill_files WHERE skill_id='synthetic-final' AND path='references/guide.md'`), "id")
	})
	plans, finals := 0, 0
	var revision string
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			finals++
			state := obj(input, "execution_plan")
			if finals == 1 {
				revision = str(state, "revision")
			}
			if str(state, "revision") != revision || num(state, "cursor") != 1 || len(workflowRecords(state["completed"])) != 1 {
				t.Error("final enrichment revised or advanced the completed plan")
			}
			if finals == 1 {
				return prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-final"})
			}
			if finals <= 5 {
				return prepareSkillDecision("core.skills.read_file", M{"file_id": fileID, "offset": (finals - 2) * 100, "limit": 100})
			}
			return M{"action": "answer", "answer": "Каталог прочитан.", "completion": M{"status": "achieved", "basis": "Result verified with enriched guidance"}}
		}
		plans++
		p := syntheticChatProgram()
		p["execution_plan"] = []M{{"id": "read", "title": "Прочитать каталог", "expected_result": "Каталог доступен"}}
		p["execution_step_id"] = "read"
		return p
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай учебный каталог"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 100)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || plans != 1 || finals != 6 {
		t.Fatal("skill enrichment consumed final retries or caused replanning", row["status"], row["error"], plans, finals)
	}
}

func TestChatExecutionWireDoesNotInvitePlanReplacement(t *testing.T) {
	p := syntheticChatProgram()
	p["execution_step_id"] = "synthetic_batch"
	p["execution_plan"] = syntheticExecutionSteps()
	p["replan_reason"] = "Synthetic corrected result"
	var schema M
	check(json.Unmarshal(generationSchema("ChatProgramPlan", M{"pipeline_phase": "execution", "execution_plan": syntheticChatExecutionState()}), &schema))
	if workflowSchemaProblem(schema, p) == "" {
		t.Fatal("ordinary step may replace the accepted plan")
	}
	check(json.Unmarshal(generationSchema("ChatProgramPlan", M{"pipeline_phase": "correction", "execution_plan": syntheticChatExecutionState()}), &schema))
	if problem := workflowSchemaProblem(schema, p); problem != "" {
		t.Fatal("correction cannot replace the remaining plan", problem)
	}
}
