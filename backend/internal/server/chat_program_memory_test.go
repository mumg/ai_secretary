package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestChatProgramArtifactLockAllowsPlanStatePersistence(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Прочитай учебный каталог", false)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	// The live executor saves artifacts in its transaction, but publishes task
	// understanding through a separate connection before that transaction ends.
	_, err := s.job(ctx, func(q *request) bool {
		q.workflowRun = M{"id": newID(), "object_type": "chat", "object_id": original["id"], "mode": "live"}
		plan := syntheticChatProgram()
		agent := M{"observations": []M{}, "execution_plan": syntheticChatExecutionState()}
		plan["execution_step_id"] = "synthetic_batch"
		if problem := q.chatProgramAccept(plan, M{}, agent, original, original, q.toolCatalog()); problem != "" {
			t.Error(problem)
		}
		return true
	})
	if err != nil {
		t.Fatal("artifact transaction blocked publication of accepted plan", err)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='program_started'`, original["id"]), "n") != 1 {
			t.Fatal("accepted script never reached execution state")
		}
	})
}

func TestChatProgramWireRequiresBatchAndAllowsDiscovery(t *testing.T) {
	plan := syntheticDiscoveredProgram(false)
	plan["execution_step_id"] = "synthetic_batch"
	var schema M
	if err := json.Unmarshal(generationSchema("ChatProgramPlan", M{"pipeline_phase": "execution", "execution_plan": syntheticChatExecutionState(), "tools": []M{{"id": "core.tools.search"}}}), &schema); err != nil {
		t.Fatal(err)
	}
	if problem := workflowSchemaProblem(schema, plan); problem != "" {
		t.Fatal("wire schema rejects dynamic discovery", problem)
	}
	for _, branch := range workflowRecords(schema["anyOf"]) {
		action := str(obj(obj(branch, "properties"), "action"), "const")
		if action != "program" && action != "answer" && action != "prepare_skills" && action != "prepare_context" && action != "plan" {
			t.Fatal("full mode permits stepwise tools", action)
		}
	}
	plan["continue_execution"] = true
	if problem := workflowSchemaProblem(schema, plan); problem != "" {
		t.Fatal("cannot plan another batch after analysis", problem)
	}
	check(json.Unmarshal(generationSchema("ChatProgramPlan", M{"pipeline_phase": "execution", "execution_plan": syntheticChatExecutionState(), "tools": []M{{"id": "core.tools.search"}}, "program_in_progress": true}), &schema))
	for _, branch := range workflowRecords(schema["anyOf"]) {
		action := str(obj(obj(branch, "properties"), "action"), "const")
		if action != "program" && action != "prepare_skills" && action != "prepare_context" && action != "plan" {
			t.Fatal("unfinished plan allows premature final or stepwise execution")
		}
	}
}

func TestChatProgramErrorReplansWithoutStepwiseFallback(t *testing.T) {
	s := testServer(t)
	planning, final := 0, 0
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			final++
			return M{"action": "answer", "answer": "Каталог прочитан.", "completion": M{"status": "achieved", "basis": "Script read completed"}}
		}
		planning++
		p := syntheticChatProgram()
		if planning == 1 {
			p["assertions"] = []string{"false"}
		} else if !boolean(input, "program_in_progress") || len(obj(input, "program_error")) == 0 {
			t.Error("error did not produce a new plan with execution state")
		}
		return p
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай каталог установленных плагинов через core.application.capabilities."}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 80)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || planning != 2 || final != 1 {
		t.Fatal("failed plan was not replaced before final verification", row["status"], row["error"], planning, final)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 1 {
			t.Fatal("new plan repeated a completed tool")
		}
		if num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='program_fallback'`, turn["id"]), "n") != 0 {
			t.Fatal("error enabled persistent stepwise mode")
		}
	})
}

func TestChatProgramMemoryPipelineAfterRestart(t *testing.T) {
	s := testServer(t)
	seedID, seedBody := newID(), "SYNTHETIC_PRIVATE_ARTIFACT_"+strings.Repeat("данные", 30000)
	planning, final := 0, 0
	var processedID string
	chatWorkflowProgramModel(t, s, func(input M) any {
		if strings.Contains(string(workflowJSON(input)), "SYNTHETIC_PRIVATE_ARTIFACT_") {
			t.Error("artifact body reached model input")
		}
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			final++
			return M{"action": "answer", "answer": "Учебные данные обработаны и проверены.", "completion": M{"status": "achieved", "basis": "Two artifact stages completed"}}
		}
		planning++
		if input["program_error"] != nil {
			t.Errorf("unexpected program correction: %v", input["program_error"])
		}
		id, path, field := seedID, "/result", "processed"
		if planning > 1 {
			for _, o := range workflowRecords(input["observations"]) {
				if o["status"] == "program_stage_completed" {
					processedID = str(obj(o, "model_output"), "id")
				}
			}
			if processedID == "" {
				t.Fatal("stage result reference not delivered")
			}
			id, path, field = processedID, "", "verified"
		}
		plan := syntheticChatProgram()
		plan["understanding"] = M{"goal": "Process and verify synthetic data", "completion_criteria": []string{"Processed artifact saved", "Verified artifact saved"}, "scope": []string{"Current session"}}
		plan["continue_execution"] = planning == 1
		plan["program"] = fmt.Sprintf(`const data=await tools.call("core.chat_context.read",{id:%q,revision:1,path:%q,full:true},{step_id:"read",purpose:"transform"}); assert(data.value.payload.length>100000,"complete source"); const saved=await tools.call("core.chat_context.save",{title:%q,summary:"Synthetic processed artifact",value:{...data.value,%s:true}},{step_id:"save"}); return {model_output:{id:saved.id,revision:saved.revision,summary:"Stage completed"}};`, id, path, "Synthetic "+field, field)
		plan["declarations"] = []M{
			{"step_id": "read", "tool_id": "core.chat_context.read", "side_effects": false, "expected_result": "Complete artifact", "max_calls": 1, "require_review": false},
			{"step_id": "save", "tool_id": "core.chat_context.save", "side_effects": true, "expected_result": "New artifact", "max_calls": 1, "require_review": false},
		}
		plan["assertions"], plan["call_budget"] = []string{"typeof saved.id==='string'"}, 2
		return plan
	}, func(input M) any {
		if strings.Contains(string(workflowJSON(input)), "SYNTHETIC_PRIVATE_ARTIFACT_") {
			t.Error("artifact body reached policy input")
		}
		return M{"allowed": true, "require_review": false, "reason": "Requested synthetic transformation"}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Обработай учебные данные текущей сессии и сохрани проверенный результат."}, 202).(map[string]any))
	policyJob(t, s, func(q *request) {
		q.chatProgramStoreArtifact(turn, seedID, "Synthetic input", M{"kind": chatProgramArtifactKind, "result": M{"payload": seedBody}})
	})
	s.processChat(context.Background())
	readCompleted := false
	for i := 0; i < 40 && !readCompleted; i++ {
		pumpToolWorkflow(t, s, 1)
		policyJob(t, s, func(q *request) {
			readCompleted = num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='result'`, turn["id"]), "n") > 0
		})
	}
	if !readCompleted {
		t.Fatal("initial script read never completed")
	}
	chatProgramVMs.Lock()
	clear(chatProgramVMs.items)
	chatProgramVMs.Unlock()
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 100)
	row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || planning != 2 || final != 1 {
		t.Fatal("batch pipeline did not complete", row["status"], row["error"], planning, final)
	}
	policyJob(t, restarted, func(q *request) {
		session := q.previewSession(turn)
		if str(obj(obj(q.chatContextRecord(seedID, session, false), "value"), "result"), "payload") != seedBody {
			t.Fatal("source artifact was changed")
		}
		rows := q.rows(`SELECT value FROM chat_context_items WHERE session_id=$1 AND title='Synthetic verified'`, session)
		if len(rows) != 1 || str(obj(rows[0], "value"), "payload") != seedBody || !boolean(obj(rows[0], "value"), "processed") || !boolean(obj(rows[0], "value"), "verified") {
			t.Fatal("processed data was lost or repeated")
		}
		if num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 4 {
			t.Fatal("tools repeated across stages/restart")
		}
	})
}

func TestChatProgramFullRejectsStepwiseExecution(t *testing.T) {
	s := testServer(t)
	chatWorkflowRejectLegacy(s)
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		return M{"action": "call", "tool_id": "core.application.capabilities", "arguments": M{"section": "plugins"}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Покажи установленные плагины."}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 25)
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 0 {
			t.Fatal("stepwise call executed in full mode")
		}
	})
}

func TestChatProgramMemoryProjectionDoesNotCarryArtifacts(t *testing.T) {
	secretBody := "SYNTHETIC_ARTIFACT_BODY_" + strings.Repeat("x", 16000)
	rows := []M{{"run_id": newID(), "tool_id": "synthetic.create", "status": "COMPLETED",
		"arguments": M{"xml": secretBody}, "result": M{"file_id": newID(), "text": secretBody},
		"artifact": M{"id": newID(), "revision": 1}}}
	projected := chatModelObservations(rows)
	if strings.Contains(string(workflowJSON(projected)), "SYNTHETIC_ARTIFACT_BODY") || obj(projected[0], "artifact")["id"] == nil {
		t.Fatal("artifact body leaked or its reference was lost", projected)
	}
	if str(obj(rows[0], "arguments"), "xml") != secretBody {
		t.Fatal("projection changed durable data")
	}
}
