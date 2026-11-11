package server

import "testing"

// Program mode does not replay saved values into the planner. Reads and saves
// keep their revisions so the model can tell an old read from the latest save.
func TestChatModelSeesSavedRevisionsWithoutBodies(t *testing.T) {
	id := newID()
	patch := M{"title": "Новая редакция", "blocks": []M{{"type": "text", "text": "Подтверждённый масштаб: 45 ячеек"}}}
	rows := []M{
		{"tool_id": "core.chat_context.read", "status": "COMPLETED", "result": M{"id": id, "revision": 1, "value": M{"title": "Старая редакция", "blocks": []M{}}}},
		{"tool_id": "core.chat_context.save", "status": "COMPLETED", "arguments": M{"id": id, "path": "/pages/5", "value": patch}, "result": M{"id": id, "revision": 2}},
		{"tool_id": "core.chat_context.save", "status": "FAILED", "arguments": M{"id": id, "value": M{"title": "Не сохранено"}}},
	}
	before := hash(rows)
	out := chatModelObservations(rows, 8192)
	if obj(out[0], "result")["value"] != nil || num(obj(out[0], "result"), "revision") != 1 {
		t.Fatal("an old read repeated its body or lost its revision", out[0])
	}
	if obj(out[1], "arguments")["value"] != nil || num(obj(out[1], "result"), "revision") != 2 || obj(out[1], "result")["id"] != id {
		t.Fatal("the confirmed save repeated its body or lost its revision", out[1])
	}
	if out[2]["status"] != "FAILED" || obj(out[2], "result")["revision"] != nil || hash(rows) != before {
		t.Fatal("an uncompleted proposal became fact or the durable journal changed", out[2])
	}
}
