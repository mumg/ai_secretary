package server

import "testing"

func TestSourceNotReachableRequiresKnownOutcome(t *testing.T) {
	for _, row := range []struct {
		result M
		want   bool
	}{
		{M{"ok": false, "error": M{"code": toolNotReachable, "outcome_unknown": false}}, true},
		{M{"isError": true, "structuredContent": M{"error_code": toolNotReachable}}, true},
		{M{"status": toolNotReachable, "outcome_unknown": true}, false},
		{M{"status": toolNotReachable, "needs_reconciliation": true}, false},
		{M{"error": M{"code": toolNotReachable, "outcome_unknown": true}}, false},
		{M{"error": M{"code": "forbidden"}}, false},
		{M{"status": "COMPLETED", "items": []M{}}, false},
	} {
		if got := toolResultNotReachable(row.result); got != row.want {
			t.Fatalf("wrong reachability classification for %v: %v", row.result, got)
		}
	}
}

func TestChatSourceChoicePreservesRetrievedContext(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Проверить материалы учебного проекта", false)
	artifactTestJob(t, s, func(q *request) {
		q.workflowSeed()
		definition := q.wfOne("SELECT * FROM wf_definitions WHERE id='builtin.chat'")
		graph := workflowLinear([]string{"core.trigger", "core.finish"})
		sourceID := newID()
		failed := M{"run_id": newID(), "tool_id": "synthetic:read", "source_id": sourceID, "source_label": "Учебный источник", "error_code": toolNotReachable}
		saved := []M{{"tool_id": "core.links.read", "result": M{"text": "Сохранённый материал"}}}
		plan := M{"revision": "test", "cursor": 1}
		state := M{"execution_plan": plan, "context_preparation": saved, "observations": []M{failed}}
		env := M{"date": q.now(), "source": M{}, "sender": nil, "participants": []any{}, "title": "Учебное поручение",
			"original": turn, "context": M{"tool_agent": state}}
		run := q.workflowStart(definition, graph, graph.Nodes[0].ID, env, newID(), "live", "chat", str(turn, "id"), "", nil)
		step := M{"id": newID()}
		live := &chatLiveWriter{server: s, ctx: q.Context, id: turn["id"]}
		waiting, stopped := q.chatAwaitSourceChoice(env, step, run, state, turn, live)
		reviewID := str(obj(state, "source_review"), "id")
		if !waiting || stopped || !validUUID(reviewID) || len(obj(state, "replan_request")) != 0 {
			t.Fatal("an outage must wait for a single user review before planning")
		}
		waiting, stopped = q.chatAwaitSourceChoice(env, step, run, state, turn, live)
		if !waiting || stopped || reviewID != str(obj(state, "source_review"), "id") {
			t.Fatal("waiting must preserve the original review")
		}
		output := M{"context": M{"review_answer": M{"status": "APPROVED", "selected_ids": []string{"without_fresh_data"}}}}
		q.wfExec("UPDATE wf_runs SET state='COMPLETED',output=$2 WHERE id=$1", reviewID, workflowJSON(output))
		waiting, stopped = q.chatAwaitSourceChoice(env, step, run, state, turn, live)
		if waiting || stopped || hash(state["execution_plan"]) != hash(plan) || hash(state["context_preparation"]) != hash(saved) {
			t.Fatal("the user's choice must preserve the plan and retrieved evidence")
		}
		if !chatSourceSkipped(state, M{"id": "synthetic:search", "source_id": sourceID}) || chatSourceSkipped(state, M{"id": "core.links.read"}) {
			t.Fatal("offline mode must block fresh calls to the same source and retain local readers")
		}
	})
}
