package server

import (
	"strings"
	"testing"
)

func TestLargeInspectionKeepsActualRevisionAndControlFacts(t *testing.T) {
	id := newID()
	rows := []M{
		{"tool_id": "core.chat_context.read", "status": "COMPLETED", "result": M{"id": id, "revision": 1, "value": M{"text": "Old source"}}},
		{"tool_id": "core.chat_context.save", "status": "COMPLETED", "arguments": M{"value": M{"text": "Old source"}}, "result": M{"id": id, "revision": 1}},
		{"run_id": newID(), "tool_id": "synthetic.inspect", "status": "COMPLETED", "result": M{"context_ref": M{"id": id, "revision": 2, "previous_revision": 1}, "ok": false, "total_errors": 3, "total_warnings": 9, "presentation": M{"text": strings.Repeat("Нейтральные данные. ", 10000)}, "automatic_patch": []M{{"op": "replace", "path": "/text", "value": strings.Repeat("Данные. ", 10000)}}}},
	}
	before := hash(rows)
	actual := chatModelObservations(rows, 8192)
	result := obj(actual[2], "result")
	if num(obj(result, "context_ref"), "revision") != 2 || result["ok"] != false || num(result, "total_errors") != 3 || num(result, "total_warnings") != 9 || result["stored_result_run_id"] != rows[2]["run_id"] {
		t.Fatal("normalization reference and control facts disappeared behind a large body", result)
	}
	if !boolean(obj(actual[0], "result"), "stale") || actual[1]["saved_state"] != nil || hash(rows) != before {
		t.Fatal("an old saved body remained authoritative or the journal changed")
	}
}

func TestCompletionReviewReceivesCurrentSavedBodies(t *testing.T) {
	s, _, _, turn := previewFixture(t)
	old := previewSpec()
	saved := contextSave(t, s, turn, M{"title": "Учебный документ", "value": old})
	current := workflowClone(old)
	current["theme"] = M{"font": "Actual Synthetic Font"}
	contextSave(t, s, turn, M{"id": saved["id"], "revision": 1, "value": current})
	called := false
	chatWorkflowModel(t, s, func(M) any { return M{} }, nil, nil, func(input M) any {
		called = true
		bodies := workflowRecords(input["saved_context_evidence"])
		if len(bodies) != 1 || num(bodies[0], "revision") != 2 || hash(bodies[0]["value"]) != hash(current) {
			t.Fatal("review sees a summary or old proposal instead of the actual document", bodies)
		}
		return M{"valid": true, "issues": []string{}}
	})
	policyJob(t, s, func(q *request) {
		q.chatCompletionReview(turn, M{}, M{}, M{"completion": M{"status": "achieved"}, "answer": "Учебный результат"}, []M{{"tool_id": "synthetic.inspect", "status": "COMPLETED", "result": M{"context_ref": M{"id": saved["id"], "revision": 2}}}}, nil)
	})
	if !called {
		t.Fatal("the final review did not run")
	}
}
