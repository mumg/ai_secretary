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
	rows = append(rows, M{"tool_id": "synthetic.inspect", "status": "COMPLETED", "result": M{"context_ref": M{"id": id, "revision": 3}, "ok": true}})
	before := hash(rows)
	actual := chatModelObservations(rows, 8192)
	result := obj(actual[2], "result")
	if num(obj(result, "context_ref"), "revision") != 2 || result["ok"] != false || num(result, "total_errors") != 3 || num(result, "total_warnings") != 9 || result["stored_result_run_id"] != rows[2]["run_id"] {
		t.Fatal("normalization reference and control facts disappeared behind a large body", result)
	}
	if ref := obj(result, "context_ref"); !boolean(ref, "stale") || num(ref, "current_revision") != 3 {
		t.Fatal("an older tool result did not carry the newer revision", ref)
	}
	if !boolean(obj(actual[0], "result"), "stale") || actual[1]["saved_state"] != nil || hash(rows) != before {
		t.Fatal("an old saved body remained authoritative or the journal changed")
	}
}
