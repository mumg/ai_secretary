package server

import (
	"strings"
	"testing"
)

func TestChatInspectionFutureRevisionReturnsDecisionError(t *testing.T) {
	for _, revision := range []int{1, 3} {
		t.Run(map[int]string{1: "stale", 3: "future"}[revision], func(t *testing.T) {
			s, plugin, _, turn := inspectionFixture(t)
			declareSyntheticNormalization(t, s, plugin)
			saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": previewSpec()})
			inspection := previewRun(t, s, turn, str(plugin, "id")+":inspect", M{"context_id": saved["id"], "context_revision": 1})
			step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
			ragReaderInvoke(t, s, plugin, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{"ok": false, "automatic_patch": []M{{"op": "replace", "path": "/theme/font", "value": "Adjusted Synthetic Font"}}}}, 200)
			policyJob(t, s, func(q *request) {
				before := num(q.wfOne(`SELECT count(*) AS n FROM wf_runs`), "n")
				frame, problem := q.chatStartTool(M{"tool_id": str(plugin, "id") + ":preview", "arguments": M{"context_id": saved["id"], "context_revision": revision}}, M{"original": turn, "context": M{}}, M{}, M{"id": inspection, "object_type": "chat", "object_id": turn["id"], "mode": "live"}, nil, "synthetic_future_preview", turn, true)
				if frame != nil || !strings.Contains(problem, "контекст") {
					t.Fatal("revision conflict did not become a model decision error", problem)
				}
				if before != num(q.wfOne(`SELECT count(*) AS n FROM wf_runs`), "n") {
					t.Fatal("invalid preview started a child")
				}
			})
		})
	}
}

func TestChatBatchRejectsDependentContextCallsBeforeDispatch(t *testing.T) {
	s, plugin, _, turn := inspectionFixture(t)
	declareSyntheticNormalization(t, s, plugin)
	saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": previewSpec()})
	chatWorkflowModel(t, s, func(M) any { t.Error("dependent batch reached model execution"); return M{} }, nil, func(M) any {
		t.Error("dependent batch reached goal review")
		return M{"faithful": true, "issues": []string{}}
	})
	policyJob(t, s, func(q *request) {
		state := syntheticChatExecutionState()
		calls := []M{{"tool_id": str(plugin, "id") + ":inspect", "arguments": M{"context_id": saved["id"], "context_revision": 1, "context_patch": []M{{"op": "replace", "path": "/theme/font", "value": "Adjusted Font"}}}}, {"tool_id": str(plugin, "id") + ":preview", "arguments": M{"context_id": saved["id"], "context_revision": 2}}}
		before := num(q.wfOne(`SELECT count(*) AS n FROM wf_runs`), "n")
		decision := M{"action": "batch", "execution_step_id": chatExecutionPlanCurrent(state)["id"], "calls": calls, "finish": M{"action": "plan_next_batch", "instruction": "Continue from actual inspection result"}}
		agent := M{"execution_plan": state, "understanding": syntheticChatUnderstanding()}
		problem := q.chatStepBatchAccept(decision, M{"original": turn, "context": M{}}, M{}, M{}, agent, turn, q.toolCatalog(), &chatLiveWriter{server: s, ctx: q.Context, id: turn["id"]}, "synthetic_dependent_batch")
		if !strings.Contains(problem, "батч") || !strings.Contains(problem, "context_ref") || len(workflowRecords(agent["children"])) != 0 {
			t.Fatal("dependent calls were not rejected before dispatch", problem)
		}
		if before != num(q.wfOne(`SELECT count(*) AS n FROM wf_runs`), "n") {
			t.Fatal("rejected batch left partial child operations")
		}
	})
}

func TestChatBatchContextDependenciesUseDeclaredMutations(t *testing.T) {
	catalog := []M{{"id": "synthetic:inspect", "context_patch_output": "automatic_patch"}, {"id": "synthetic:preview"}}
	for _, sample := range []struct {
		name  string
		calls []M
		block bool
	}{
		{"reads", []M{{"tool_id": "core.chat_context.read", "arguments": M{"id": "context-a"}}, {"tool_id": "synthetic:preview", "arguments": M{"context_id": "context-a"}}}, false},
		{"other records", []M{{"tool_id": "synthetic:inspect", "arguments": M{"context_id": "context-a"}}, {"tool_id": "synthetic:preview", "arguments": M{"context_id": "context-b"}}}, false},
		{"automatic patch", []M{{"tool_id": "synthetic:inspect", "arguments": M{"context_id": "context-a"}}, {"tool_id": "synthetic:preview", "arguments": M{"context_id": "context-a"}}}, true},
		{"explicit patch", []M{{"tool_id": "synthetic:preview", "arguments": M{"context_id": "context-a"}}, {"tool_id": "core.chat_context.patch", "arguments": M{"id": "context-a"}}}, true},
	} {
		t.Run(sample.name, func(t *testing.T) {
			if problem := chatBatchContextDependencyProblem(sample.calls, catalog); (problem != "") != sample.block {
				t.Fatal("Incorrect context dependency decision", problem)
			}
		})
	}
}
