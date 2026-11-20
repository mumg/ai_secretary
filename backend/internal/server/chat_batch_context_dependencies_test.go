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
				for _, tool := range []string{":inspect", ":preview"} {
					frame, problem := q.chatStartTool(M{"tool_id": str(plugin, "id") + tool, "arguments": M{"context_id": saved["id"], "context_revision": revision}}, M{"original": turn, "context": M{}}, M{}, M{"id": inspection, "object_type": "chat", "object_id": turn["id"], "mode": "live"}, nil, "synthetic_wrong_revision", turn, true)
					if frame != nil || !strings.Contains(problem, "актуальная ревизия 2") {
						t.Fatal("revision conflict did not become a model decision error", tool, problem)
					}
				}
				if before != num(q.wfOne(`SELECT count(*) AS n FROM wf_runs`), "n") {
					t.Fatal("an invalid reference started a child")
				}
			})
		})
	}
}
