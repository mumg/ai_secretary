package server

import (
	"strings"
	"testing"
)

func TestChatRejectedReadBatchCannotRestartIdenticalCalls(t *testing.T) {
	s := testServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Собери технологии учебных продуктов в таблицу"}, 202).(map[string]any))
	contextSave(t, s, turn, M{"title": "Учебный результат", "value": M{"text": "Перечень объектов"}})
	priorID := newID()
	policyJob(t, s, func(q *request) {
		parent := q.wfOne("SELECT * FROM wf_runs ORDER BY created_at DESC LIMIT 1")
		parentStep := q.wfOne("SELECT * FROM wf_steps WHERE run_id=$1 ORDER BY created_at DESC LIMIT 1", parent["id"])
		state := syntheticChatExecutionState()
		stepID := chatExecutionPlanCurrent(state)["id"]
		call := M{"tool_id": "core.knowledge.objects", "arguments": M{"within": "DEMO-A"}}
		agent := M{"execution_plan": state, "understanding": syntheticChatUnderstanding(),
			"batch_verification": M{"execution_step_id": stepID, "verified": false, "checks": []M{{"status": "not_met", "evidence": "Получен перечень объектов, но не значения технологий"}}},
			"observations":       []M{{"tool_id": call["tool_id"], "arguments": call["arguments"], "run_id": priorID, "status": "COMPLETED", "execution_step_id": stepID}},
		}
		decision := M{"action": "batch", "execution_step_id": stepID, "calls": []M{call}, "finish": M{"action": "verify", "achievements": []string{"Получены значения технологий"}}}
		env := workflowClone(obj(parent, "input"))
		env["original"] = turn
		before := num(q.wfOne("SELECT count(*) AS n FROM wf_runs"), "n")
		problem := q.chatStepBatchAccept(decision, env, parentStep, parent, agent, turn, q.toolCatalog(), &chatLiveWriter{server: s, ctx: q.Context, id: turn["id"]}, "rejected_read_replay")
		if problem == "" || !strings.Contains(strings.ToLower(problem), "провер") || !strings.Contains(problem, "prepare_context") {
			t.Fatal("rejected verification allowed the same successful reads to start again", problem)
		}
		if before != num(q.wfOne("SELECT count(*) AS n FROM wf_runs"), "n") || len(workflowRecords(agent["children"])) != 0 {
			t.Fatal("unchanged rejected batch started another execution")
		}
		agent["last_problem"], agent["current_step"] = problem, "Собрать сведения для таблицы"
		progress := q.chatDecisionProgress(turn, agent, "execute")
		for _, internal := range []string{"batch_verification", "observations", "prepare_context"} {
			if strings.Contains(progress, internal) {
				t.Fatal("internal retry instructions leaked into ordinary progress", internal)
			}
		}
		if !strings.Contains(progress, "Собрать сведения для таблицы") {
			t.Fatal("retry progress lost the business step")
		}
	})
}

func TestChatRejectedReadBatchAllowsCorrectionsAndFreshReads(t *testing.T) {
	catalog := []M{{"id": "core.knowledge.objects", "idempotent": true}, {"id": "core.memory.read", "idempotent": true}, {"id": "synthetic:write", "idempotent": true, "side_effects": true}}
	call := M{"tool_id": "core.knowledge.objects", "arguments": M{"within": "DEMO-A"}}
	decision := M{"execution_step_id": "collect", "calls": []M{call}}
	agent := M{"batch_verification": M{"execution_step_id": "collect", "verified": false}, "observations": []M{{"tool_id": call["tool_id"], "arguments": call["arguments"], "run_id": newID(), "status": "COMPLETED"}}}
	for _, tc := range []struct {
		name    string
		change  func(M, M)
		blocked bool
	}{
		{"unchanged", func(M, M) {}, true},
		{"aspect", func(d, a M) {
			rows := workflowRecords(d["calls"])
			obj(rows[0], "arguments")["aspect"] = "tech_stack"
			d["calls"] = rows
		}, false},
		{"page", func(d, a M) {
			rows := workflowRecords(d["calls"])
			obj(rows[0], "arguments")["offset"] = 50
			d["calls"] = rows
		}, false},
		{"new_read_in_batch", func(d, a M) {
			d["calls"] = append(workflowRecords(d["calls"]), M{"tool_id": "core.knowledge.objects", "arguments": M{"within": "DEMO-B"}})
		}, false},
		{"passed_check", func(d, a M) { obj(a, "batch_verification")["verified"] = true }, false},
		{"different_step", func(d, a M) { d["execution_step_id"] = "other" }, false},
		{"failed_read", func(d, a M) {
			rows := workflowRecords(a["observations"])
			rows[0]["status"] = "FAILED"
			a["observations"] = rows
		}, false},
		{"intervening_effect", func(d, a M) {
			a["observations"] = append(workflowRecords(a["observations"]), M{"tool_id": "synthetic:write", "status": "COMPLETED"})
		}, false},
		{"unknown_intervening_tool", func(d, a M) {
			a["observations"] = append(workflowRecords(a["observations"]), M{"tool_id": "unloaded:write", "status": "COMPLETED"})
		}, false},
		{"scoped_context_reread", func(d, a M) {
			calls, observations := workflowRecords(d["calls"]), workflowRecords(a["observations"])
			calls[0]["tool_id"], observations[0]["tool_id"] = "core.memory.read", "core.memory.read"
			d["calls"], a["observations"] = calls, observations
		}, false},
		{"verify_available_facts", func(d, a M) { d["calls"] = []M{} }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, a := workflowClone(decision), workflowClone(agent)
			tc.change(d, a)
			before := hash(a)
			if (chatRejectedReadBatchReplay(d, a, catalog) != "") != tc.blocked || hash(a) != before {
				t.Fatal("retry protection blocked a correction or changed saved results")
			}
		})
	}
}
