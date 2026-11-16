package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestChatRejectedCoverageAllowsSourceReadsWithSavedEvidence(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Сведи технологии всех частей учебного продукта с версиями.", false)
	const problem = "Часть карточек tech_stack усечена: truncated=true. Прочитай их полностью, прежде чем подтверждать полное покрытие."
	reviews := 0
	chatWorkflowModel(t, s, func(input M) any {
		return M{"action": "answer", "answer": "Учебный продукт: Service A — Runtime 3; покрытие полное.", "completion": M{"status": "achieved", "basis": "Найдены все записи"}}
	}, nil, nil, func(input M) any {
		reviews++
		return M{"valid": false, "issues": []string{problem}}
	})
	state := syntheticChatExecutionState()
	state["cursor"] = 1
	state["completed"] = []M{{"step_id": "synthetic_batch", "result": "Найдены записи учебного продукта"}}
	evidence := M{"run_id": newID(), "tool_id": "core.memory.search", "status": "COMPLETED", "arguments": M{"within": "DEMO_PRODUCT", "aspect": "tech_stack"}, "result": M{"total": 1, "next_offset": nil, "items": []M{{"id": newID(), "cards": []M{{"key": "DEMO_SERVICE.stack", "object_id": "DEMO_SERVICE", "truncated": true}}}}}}
	agent := M{"turn": 0, "understanding": M{"goal": original["query"], "completion_criteria": []string{"Полные технологии и версии каждой части"}, "scope": []string{"Учебный продукт"}}, "execution_plan": state, "observations": []M{evidence}}
	var runID, answerNodeID string
	artifactTestJob(t, s, func(q *request) {
		q.workflowSeed()
		graph := workflowLinear([]string{"core.trigger", "builtin.chat.answer", "builtin.chat.save", "core.finish"})
		graph.Nodes[0].Parameters = M{"object_type": "chat"}
		answerNodeID = graph.Nodes[1].ID
		env := M{"date": time.Now().Format(time.RFC3339), "sender": nil, "participants": []any{}, "title": "Synthetic coverage repair", "original": original, "context": M{"tool_agent": agent}, "source": M{"kind": "synthetic"}}
		run := q.workflowStart(q.workflowDefinition("builtin.chat"), graph, graph.Nodes[0].ID, env, newID(), "live", "chat", str(original, "id"), "", nil)
		runID = str(run, "id")
	})
	for i := 0; i < 12 && reviews == 0; i++ {
		pumpToolWorkflow(t, s, 1)
	}
	artifactTestJob(t, s, func(q *request) {
		row := q.wfOne("SELECT input FROM wf_steps WHERE run_id=$1 AND node_id=$2", runID, answerNodeID)
		saved := obj(obj(obj(row, "input"), "context"), "tool_agent")
		if reviews != 1 {
			t.Fatal("fixture did not reach rejected completion", reviews)
		}
		feedback := obj(saved, "completion_feedback")
		if feedback["valid"] != false || !strings.Contains(strings.Join(stringsArray(feedback["issues"]), ";"), problem) {
			t.Fatal("missing explicit completion feedback")
		}
		input := M{"pipeline_phase": chatPipelinePhase(saved), "completion_feedback": feedback, "execution_plan": saved["execution_plan"]}
		var schema M
		check(json.Unmarshal(generationSchema("ChatStepFinal", input), &schema))
		read := M{"action": "prepare_context", "calls": []M{{"tool_id": "core.memory.read", "arguments": M{"id": newID()}}}}
		if issue := workflowSchemaProblem(schema, read); issue != "" {
			t.Fatal("completion repair cannot read missing sources", issue)
		}
		if !strings.Contains(chatPipelinePrompt("assessment", input), "completion_feedback") {
			t.Fatal("rejected completion still looks completed to the model")
		}
		if obj(saved, "execution_plan")["revision"] != state["revision"] || len(workflowRecords(saved["observations"])) < 1 {
			t.Fatal("repair lost completed work or source evidence")
		}
	})
}

func TestChatCoverageRepairReadsCardAfterRestartAndClearsPendingRepair(t *testing.T) {
	s := testServer(t)
	entry := memoryCardCoverageFixture(t, s)
	turn := chatContextFixture(t, s, "", "Подготовь полную сводку технологий учебного продукта.", false)
	searchRun := previewRun(t, s, turn, "core.memory.search", M{"aspect": "tech_stack", "within": "DEMO_PRODUCT"})
	decisions, reviews := 0, 0
	chatWorkflowModel(t, s, func(input M) any {
		decisions++
		if decisions == 2 {
			if obj(input, "completion_feedback")["valid"] != false {
				t.Error("rejected coverage cannot enrich its sources")
			}
			return M{"action": "prepare_context", "calls": []M{{"tool_id": "core.memory.read", "arguments": M{"id": entry["id"], "card_key": obj(entry, "card")["key"]}}}}
		}
		answer := "DemoRuntime 3.2; DemoStore 16.4."
		if decisions == 1 {
			answer = "DemoRuntime 3.2; список полный."
		}
		return M{"action": "answer", "answer": answer, "completion": M{"status": "achieved", "basis": "Технологии из источников"}}
	}, nil, nil, func(input M) any {
		reviews++
		if reviews == 1 {
			return M{"valid": false, "issues": []string{"Не прочитан полный текст второй карточки"}}
		}
		for _, observation := range workflowRecords(input["observations"]) {
			if observation["status"] == "invalid_completion" {
				t.Error("a previous model verdict was presented as evidence for the fresh review")
			}
		}
		complete := false
		for _, p := range workflowRecords(input["context_preparation"]) {
			if p["tool_id"] == "core.memory.read" && p["status"] == "COMPLETED" && p["server_read"] == true && str(p, "request_id") != "" && strings.Contains(str(obj(p, "result"), "text"), "DemoStore 16.4") && obj(p, "result")["next_offset"] == nil {
				complete = true
			}
		}
		return M{"valid": complete, "issues": []string{}}
	})
	state := syntheticChatExecutionState()
	state["cursor"] = 1
	var runID string
	artifactTestJob(t, s, func(q *request) {
		source := obj(obj(q.wfOne("SELECT output FROM wf_runs WHERE id=$1", searchRun), "output"), "context")["tool_result"]
		agent := M{"turn": 0, "understanding": M{"goal": turn["query"], "completion_criteria": []string{"Полная сводка по источникам"}, "scope": []string{"Учебный продукт"}}, "execution_plan": state, "observations": []M{{"tool_id": "core.memory.search", "run_id": searchRun, "status": "COMPLETED", "result": source}}}
		q.workflowSeed()
		graph := workflowLinear([]string{"core.trigger", "builtin.chat.answer", "builtin.chat.save", "core.finish"})
		graph.Nodes[0].Parameters = M{"object_type": "chat"}
		env := M{"date": time.Now().Format(time.RFC3339), "sender": nil, "participants": []any{}, "title": "Synthetic repair restart", "original": turn, "context": M{"tool_agent": agent}, "source": M{"kind": "synthetic"}}
		run := q.workflowStart(q.workflowDefinition("builtin.chat"), graph, graph.Nodes[0].ID, env, newID(), "live", "chat", str(turn, "id"), "", nil)
		runID = str(run, "id")
	})
	for i := 0; i < 15 && reviews == 0; i++ {
		pumpToolWorkflow(t, s, 1)
	}
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 30)
	artifactTestJob(t, restarted, func(q *request) {
		run := q.wfOne("SELECT state,output FROM wf_runs WHERE id=$1", runID)
		saved := obj(obj(obj(run, "output"), "context"), "tool_agent")
		if run["state"] != "COMPLETED" || reviews != 2 || decisions != 3 {
			t.Fatal("coverage repair did not finish after restart", run["state"], reviews, decisions)
		}
		preparations := workflowRecords(saved["context_preparation"])
		if len(preparations) != 1 || preparations[0]["request_id"] != turn["id"] {
			t.Fatal("direct read lost current request provenance")
		}
		if len(obj(saved, "completion_feedback")) > 0 {
			t.Fatal("successful completion retained a pending repair")
		}
		if obj(saved, "execution_plan")["revision"] != state["revision"] {
			t.Fatal("source enrichment reset the completed plan")
		}
	})
}
