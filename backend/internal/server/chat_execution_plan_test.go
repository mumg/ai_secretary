package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func syntheticExecutionSteps() []M {
	return []M{
		{"id": "learn", "title": "Изучить учебные данные", "expected_result": "Учебный источник сохранён и проверен"},
		{"id": "deliver", "title": "Подготовить учебный результат", "expected_result": "Результат сохранён"},
	}
}

func syntheticStepBatch(step string, complete bool, calls ...M) M {
	if calls == nil {
		calls = []M{}
	}
	return M{"action": "batch", "execution_step_id": step, "calls": calls, "step_complete": complete, "step_result": "Учебный шаг " + step + " выполнен"}
}

func TestChatExecutionPlanEnrichmentAndOrdering(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-pipeline"), "references/guide.md": []byte("Synthetic guidance")}), "", 201)
	original := chatContextFixture(t, s, "", "Подготовь учебный результат", false)
	policyJob(t, s, func(q *request) {
		agent := M{"goal_reviewed": true, "decision_attempts": 1}
		decision := M{"action": "plan", "understanding": syntheticChatUnderstanding(), "execution_plan": syntheticExecutionSteps()}
		if problem := q.chatExecutionPlanAccept(decision, agent, original, original); problem != "" {
			t.Fatal(problem)
		}
		before := hash(pick(agent, "execution_plan", "current_step", "understanding", "decision_attempts", "goal_reviewed"))
		file := q.one(`SELECT id FROM skill_files WHERE skill_id='synthetic-pipeline' AND path='references/guide.md'`)
		q.chatPrepareSkills(M{"action": "prepare_skills", "calls": []M{{"tool_id": "core.skills.read", "arguments": M{"skill_id": "synthetic-pipeline"}}, {"tool_id": "core.skills.read_file", "arguments": M{"file_id": file["id"]}}}}, agent, original)
		if hash(pick(agent, "execution_plan", "current_step", "understanding", "decision_attempts", "goal_reviewed")) != before {
			t.Fatal("skill enrichment changed accepted execution state")
		}
		env := M{"original": original, "context": M{}}
		live := &chatLiveWriter{server: q.server, ctx: q.Context, id: original["id"]}
		if problem := q.chatStepBatchAccept(syntheticStepBatch("deliver", true), env, M{"id": newID()}, M{}, agent, original, q.toolCatalog(), live, "synthetic"); !strings.Contains(problem, "learn") {
			t.Fatal("out-of-order batch was accepted", problem)
		}
		changed := M{"execution_plan": []M{syntheticExecutionSteps()[1]}}
		if _, problem := chatExecutionPlanCandidate(changed, agent); problem == "" {
			t.Fatal("plan changed without a reason")
		}
		// A batch that only gathers data keeps both the plan revision and cursor.
		agent["step_batch"] = M{"step_id": "learn", "plan_revision": obj(agent, "execution_plan")["revision"], "complete": false, "run_ids": []string{}}
		q.chatStepBatchSettle(agent, original)
		if hash(pick(agent, "execution_plan", "current_step", "understanding", "decision_attempts", "goal_reviewed")) != before {
			t.Fatal("enrichment advanced or replaced the plan")
		}
	})
}

func TestChatExecutionPipelineReplansInFinalResponseAfterRestart(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-pipeline"), "references/guide.md": []byte(strings.Repeat("Synthetic guidance. ", 20))}), "", 201)
	var fileID string
	policyJob(t, s, func(q *request) {
		fileID = str(q.one(`SELECT id FROM skill_files WHERE skill_id='synthetic-pipeline' AND path='references/guide.md'`), "id")
	})
	stage, finals := 0, 0
	var revision string
	goal := M{"goal": "Prepare and verify a synthetic result", "scope": []string{"Synthetic data"}, "completion_criteria": []string{"Source checked", "Result saved and verified"}}
	saved := func(input M, title string) M {
		for _, o := range workflowRecords(input["observations"]) {
			if o["tool_id"] == "core.chat_context.save" && obj(o, "arguments")["title"] == title && o["status"] == "COMPLETED" {
				return obj(o, "result")
			}
		}
		return nil
	}
	read := func(input M, title string) M {
		result := saved(input, title)
		return M{"tool_id": "core.chat_context.read", "arguments": M{"id": result["id"], "revision": result["revision"], "full": true}}
	}
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["pipeline_phase"] == "assessment" {
			finals++
			if stage < 7 {
				t.Error("goal assessment ran before the last planned step")
			}
			if finals == 1 {
				return M{"action": "plan", "understanding": goal, "execution_plan": []M{{"id": "verify", "title": "Проверить результат", "expected_result": "Проверено содержимое сохранённого результата"}}, "replan_reason": "The saved result has not yet been read back and checked"}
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
			return syntheticStepBatch("learn", false, M{"tool_id": "core.chat_context.save", "arguments": M{"title": "Synthetic pipeline source", "value": M{"marker": "source"}}})
		case 5:
			if saved(input, "Synthetic pipeline source") == nil {
				t.Error("batch result is not visible to the next step decision")
			}
			return prepareSkillDecision("core.skills.read_file", M{"file_id": fileID, "offset": 100, "limit": 1000})
		case 6:
			if len(workflowRecords(input["skill_resources"])) != 2 {
				t.Error("restart or enrichment lost skill pages")
			}
			return syntheticStepBatch("learn", true, read(input, "Synthetic pipeline source"))
		case 7:
			if len(obj(obj(input, "artifacts"), "learn")) == 0 {
				t.Error("completed step result is not referenced for the next step")
			}
			return syntheticStepBatch("deliver", true, M{"tool_id": "core.chat_context.save", "arguments": M{"title": "Synthetic pipeline result", "value": M{"marker": "result"}}})
		case 8:
			if str(obj(input, "execution_step"), "id") != "verify" {
				t.Error("final assessment caused a redundant planning call")
			}
			return syntheticStepBatch("verify", true, read(input, "Synthetic pipeline result"))
		}
		t.Errorf("unexpected model turn %d", stage)
		return syntheticChatBatch()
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
	if row["status"] != "COMPLETED" || stage != 8 || finals != 2 {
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
}

func TestChatExecutionPlanFinalWire(t *testing.T) {
	input := M{"tools": []M{{"id": "core.application.capabilities"}}, "execution_plan": syntheticChatExecutionState()}
	for _, name := range []string{"ChatStepPlan", "ChatStepFinal"} {
		var schema M
		check(json.Unmarshal(generationSchema(name, input), &schema))
		decision := M{"action": "plan", "understanding": syntheticChatUnderstanding(), "execution_plan": syntheticExecutionSteps(), "replan_reason": "Synthetic missing criterion"}
		if problem := workflowSchemaProblem(schema, decision); problem != "" {
			t.Fatal(name, problem)
		}
		delete(decision, "replan_reason")
		if workflowSchemaProblem(schema, decision) == "" {
			t.Fatal("an accepted plan can be replaced without a reason", name)
		}
		if problem := workflowSchemaProblem(schema, prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-pipeline"})); problem != "" {
			t.Fatal("enrichment must be available without replanning", name, problem)
		}
		if name == "ChatStepFinal" && workflowSchemaProblem(schema, M{"action": "continue", "remaining": "Make another LLM call for a plan"}) == "" {
			t.Fatal("final schema permits an empty replanning round")
		}
	}
}

func TestChatExecutionPlanFailedCallKeepsPriorWrites(t *testing.T) {
	s := testServer(t)
	decisions, finals := 0, 0
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["pipeline_phase"] == "assessment" {
			finals++
			return M{"action": "answer", "answer": "Учебные данные сохранены.", "completion": M{"status": "achieved", "basis": "Saved record confirmed"}}
		}
		if input["pipeline_phase"] == "planning" {
			return M{"action": "plan", "understanding": syntheticChatUnderstanding(), "execution_plan": []M{{"id": "save", "title": "Сохранить и проверить данные", "expected_result": "Идентификатор сохранённой записи подтверждён"}}}
		}
		decisions++
		switch decisions {
		case 1:
			// A valid save and a call that violates its contract in one batch.
			return syntheticStepBatch("save", true,
				M{"tool_id": "core.chat_context.save", "arguments": M{"title": "Synthetic failure source", "value": M{"marker": "saved"}}},
				M{"tool_id": "core.chat_context.read", "arguments": M{"unexpected": true}})
		case 2:
			if num(obj(input, "execution_plan"), "cursor") != 0 {
				t.Error("failed batch advanced the plan")
			}
			rejected := false
			for _, o := range workflowRecords(input["observations"]) {
				rejected = rejected || o["status"] == "invalid_call"
			}
			if !rejected || len(obj(input, "execution_step_problem")) == 0 {
				t.Error("failure is not visible to the repair decision")
			}
			return syntheticStepBatch("save", true)
		}
		t.Errorf("unexpected step decision %d", decisions)
		return syntheticStepBatch("save", true)
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Сохрани учебные данные"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 100)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || decisions != 2 || finals != 1 {
		t.Fatal("failed call did not recover through the next batch", row["status"], row["error"], decisions, finals)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_context_items WHERE session_id=$1 AND title='Synthetic failure source'`, row["session_id"]), "n") != 1 {
			t.Fatal("repair repeated the completed save")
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
	batches, finals := 0, 0
	var revision string
	chatWorkflowStepModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["pipeline_phase"] == "assessment" {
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
		batches++
		return syntheticChatBatch()
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай учебный каталог"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 100)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || batches != 1 || finals != 6 {
		t.Fatal("skill enrichment consumed final retries or caused replanning", row["status"], row["error"], batches, finals)
	}
}

func TestChatUnchangedPlanKeepsVerifiedAssessment(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Подготовь учебную таблицу.", false)
	policyJob(t, s, func(q *request) {
		state := M{"steps": syntheticExecutionSteps(), "cursor": 1, "revision": "synthetic-plan", "generation": 1}
		agent := M{"execution_plan": state, "batch_assessment_ready": true, "batch_verification": M{"verified": true}, "verified_batch_checkpoint": M{"verified": true}}
		q.chatExecutionPlanCommit(workflowClone(state), agent, turn)
		if !boolean(agent, "batch_assessment_ready") || obj(agent, "batch_verification")["verified"] != true {
			t.Fatal("re-accepting an identical plan reset its verified assessment")
		}
		agent["replan_request"] = M{"reason": "Изменились требования пользователя"}
		q.chatExecutionPlanCommit(workflowClone(state), agent, turn)
		if agent["batch_assessment_ready"] != nil || agent["replan_request"] != nil {
			t.Fatal("a real user revision did not reset old assessment")
		}
	})
}

func TestChatLegacyMarkdownReplyIsAssessment(t *testing.T) {
	steps := []M{{"id": "collect", "title": "Прочитать учебные данные", "expected_result": "Источники прочитаны"}, {"id": "table", "title": "Составить и показать таблицу технологий", "expected_result": "В чате показана Markdown-таблица с колонками: Продукт, Технологии, Источник"}}
	base := M{"execution_plan": M{"steps": steps, "cursor": 1, "completed": []M{{"step_id": "collect"}}, "revision": "synthetic-plan"}, "verified_batch_checkpoint": M{"verified": true, "execution_step_id": "collect"}}
	if chatPipelinePhase(base) != "assessment" {
		t.Fatal("a legacy chat-text step required publishing the answer before assessment")
	}
	for _, variant := range []string{"file", "pending", "called", "mandatory", "more_steps", "unverified"} {
		agent := workflowClone(base)
		switch variant {
		case "file":
			items := workflowRecords(obj(agent, "execution_plan")["steps"])
			items[1]["expected_result"] = "Создан файл PPTX и в чате показана Markdown-таблица"
			obj(agent, "execution_plan")["steps"] = items
		case "pending":
			agent["step_batch"] = M{"step_id": "table"}
		case "called":
			agent["observations"] = []M{{"tool_id": "synthetic:write", "execution_step_id": "table", "status": "COMPLETED"}}
		case "mandatory":
			agent["batch_checkpoint"] = M{"step_id": "table", "plan_revision": "synthetic-plan", "continuations": chatBatchContinuationLimit}
		case "more_steps":
			obj(agent, "execution_plan")["steps"] = append(steps, M{"id": "send", "title": "Отправить файл", "expected_result": "Файл отправлен"})
		case "unverified":
			delete(agent, "verified_batch_checkpoint")
		}
		if chatPipelinePhase(agent) != "execution" {
			t.Fatalf("legacy reply classification skipped required work: %s", variant)
		}
	}
}

func TestChatLegacyEmptyReplyBatchRetiresWithoutVerificationClaim(t *testing.T) {
	base := M{"execution_plan": M{"steps": []M{{"id": "collect", "title": "Прочитать данные", "expected_result": "Данные прочитаны"}, {"id": "table", "title": "Показать таблицу", "expected_result": "В чате показана Markdown-таблица"}}, "cursor": 1, "completed": []M{{"step_id": "collect"}}, "revision": "synthetic-plan"}, "verified_batch_checkpoint": M{"verified": true, "execution_step_id": "collect"}, "step_batch": M{"step_id": "table", "plan_revision": "synthetic-plan", "finish": M{"action": "verify"}, "run_ids": []string{}, "result": "Непроверенный черновик таблицы"}}
	agent := workflowClone(base)
	if !chatRetireLegacyReplyBatch(agent) || chatPipelinePhase(agent) != "assessment" || agent["batch_assessment_ready"] != nil || obj(agent, "verified_batch_checkpoint")["execution_step_id"] != "collect" {
		t.Fatal("an empty reply envelope was executed or falsely marked verified")
	}
	if str(workflowRecords(agent["retired_reply_batches"])[0], "result") != "Непроверенный черновик таблицы" || chatRetireLegacyReplyBatch(agent) {
		t.Fatal("the old draft was lost or retired twice")
	}
	for _, kind := range []string{"run", "reused", "invalid", "revision"} {
		candidate := workflowClone(base)
		batch := obj(candidate, "step_batch")
		switch kind {
		case "run":
			batch["run_ids"] = []string{newID()}
		case "reused":
			batch["reused_reads"] = []M{{"tool_id": "synthetic:read"}}
		case "invalid":
			batch["invalid_calls"] = 1
		case "revision":
			batch["plan_revision"] = "different-plan"
		}
		before := hash(candidate)
		if chatRetireLegacyReplyBatch(candidate) || hash(candidate) != before {
			t.Fatalf("retired real work or a mismatched envelope: %s", kind)
		}
	}
}
