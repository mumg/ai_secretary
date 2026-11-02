package server

import (
	"strings"
	"testing"
)

func TestChatContextSaveReportsActualBoundedChanges(t *testing.T) {
	s, _, _, turn := previewFixture(t)
	before := M{"items": []M{{"name": "Учебная схема", "x": 12.25, "y": .42}}, "a/b~c": "Прежний текст"}
	saved := contextSave(t, s, turn, M{"title": "Рабочий объект", "value": before})
	saveResult := func(args M) M {
		run := previewRun(t, s, turn, "core.chat_context.save", args)
		var result M
		policyJob(t, s, func(q *request) {
			child := q.wfOne("SELECT state,output FROM wf_runs WHERE id=$1", run)
			if child["state"] != "COMPLETED" {
				t.Fatal("Save failed", child)
			}
			result = obj(obj(obj(child, "output"), "context"), "tool_result")
		})
		return result
	}
	next := M{"name": "Учебная схема", "x": 11.7, "y": .15}
	result := saveResult(M{"id": saved["id"], "revision": 1, "path": "/items/0", "value": next})
	changes := obj(result, "applied_changes")
	entries := workflowRecords(changes["changes"])
	if !boolean(changes, "complete") || num(changes, "from_revision") != 1 || num(changes, "to_revision") != 2 || len(entries) != 2 {
		t.Fatal("The actual partial save lost its delta", changes)
	}
	if entries[0]["path"] != "/items/0/x" || num(entries[0], "before") != 12.25 || num(entries[0], "after") != 11.7 || entries[1]["path"] != "/items/0/y" || num(entries[1], "after") != .15 {
		t.Fatal("Changed values or paths were invented", entries)
	}
	unchanged := saveResult(M{"id": saved["id"], "revision": 2, "path": "/items/0", "value": next})
	if len(workflowRecords(obj(unchanged, "applied_changes")["changes"])) != 0 || num(unchanged, "revision") != 2 {
		t.Fatal("Unchanged data invented a change", unchanged)
	}
	changes = chatContextChanges(before, M{"items": before["items"], "a/b~c": "Новый текст"})
	if workflowRecords(changes["changes"])[0]["path"] != "/a~1b~0c" {
		t.Fatal("JSON Pointer escaping was lost", changes)
	}
	large := M{}
	for i := 0; i < 50; i++ {
		large[strings.Repeat("x", i+1)] = strings.Repeat("Большой текст ", 1000)
	}
	changes = chatContextChanges(M{}, large)
	if boolean(changes, "complete") || llmTokenSize(changes) > 1100 || strings.Contains(string(workflowJSON(changes)), "Большой текст") {
		t.Fatal("The summary leaked large values or exceeded its allowance", changes)
	}
}
