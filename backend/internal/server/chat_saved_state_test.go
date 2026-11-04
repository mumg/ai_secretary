package server

import (
	"strings"
	"testing"
)

func TestChatModelRetainsLatestConfirmedPatchAndMarksOldReads(t *testing.T) {
	id := newID()
	patch := M{"title": "Новая редакция", "blocks": []M{{"type": "text", "text": "Подтверждённый масштаб: 45 ячеек"}}}
	rows := []M{
		{"tool_id": "core.chat_context.read", "status": "COMPLETED", "result": M{"id": id, "revision": 1, "value": M{"title": "Старая редакция", "blocks": []M{}}}},
		{"tool_id": "core.chat_context.save", "status": "COMPLETED", "arguments": M{"id": id, "path": "/pages/5", "value": patch}, "result": M{"id": id, "revision": 2}},
		{"tool_id": "core.chat_context.save", "status": "FAILED", "arguments": M{"id": id, "value": M{"title": "Не сохранено"}}},
	}
	before := hash(rows)
	out := chatModelObservations(rows, 8192)
	if !boolean(obj(out[0], "result"), "stale") || obj(out[0], "result")["value"] != nil || num(obj(out[0], "result"), "current_revision") != 2 {
		t.Fatal("An old full read still describes the current object", out[0])
	}
	saved := obj(out[1], "saved_state")
	if hash(saved["value"]) != hash(patch) || saved["id"] != id || num(saved, "revision") != 2 || saved["path"] != "/pages/5" || obj(out[1], "arguments")["value"] != nil {
		t.Fatal("The confirmed latest patch was lost or duplicated", out[1])
	}
	if out[2]["saved_state"] != nil || hash(rows) != before {
		t.Fatal("An uncompleted proposal became fact or the durable journal changed")
	}
	// Completion order of parallel observations need not match revision order.
	older := workflowClone(rows[1])
	obj(older, "result")["revision"] = 1
	ordered := chatModelObservations([]M{rows[1], older}, 8192)
	if obj(ordered[0], "saved_state")["value"] == nil || ordered[1]["saved_state"] != nil {
		t.Fatal("An older late result displaced the highest confirmed revision")
	}
	newRead := M{"tool_id": "core.chat_context.read", "status": "COMPLETED", "result": M{"id": id, "revision": 3, "value": M{"title": "Ещё новее"}}}
	newer := chatModelObservations(append(rows, newRead), 8192)
	if newer[1]["saved_state"] != nil || obj(newer[3], "result")["value"] == nil {
		t.Fatal("A newer authoritative read was replaced by the old saved patch")
	}
}

func TestChatSavedPatchesShareTokenBudgetAndLargeWritesStayReferenced(t *testing.T) {
	rows := []M{}
	for i := 0; i < 12; i++ {
		id := newID()
		rows = append(rows, M{"tool_id": "core.chat_context.save", "status": "COMPLETED", "arguments": M{"value": M{"text": strings.Repeat("Учебные данные ", 100)}}, "result": M{"id": id, "revision": 1}})
	}
	retained, total := 0, 0
	for _, row := range chatModelObservations(rows, 8192) {
		if value := obj(row, "saved_state")["value"]; value != nil {
			retained++
			total += llmTokenSize(value)
		}
	}
	if retained == 0 || retained == len(rows) || total > 2048 {
		t.Fatal("Saved states do not share the model token allowance", retained, total)
	}
	large := workflowClone(rows[0])
	obj(large, "arguments")["value"] = M{"text": strings.Repeat("Большой исходный материал ", 20000)}
	obj(large, "result")["revision"] = 2
	out := chatModelObservations([]M{rows[0], large}, 8192)
	if out[0]["saved_state"] != nil || out[1]["saved_state"] != nil || num(obj(obj(out[1], "arguments"), "stored_in_context"), "revision") != 2 {
		t.Fatal("A large newer object was duplicated or an obsolete small patch survived")
	}
}
