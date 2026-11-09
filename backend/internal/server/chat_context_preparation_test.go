package server

import "testing"

func TestChatContextPreparationUsesScopedReadHandlers(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебное чтение контекста", false)
	other := chatContextFixture(t, s, "", "Другой учебный контекст", false)
	policyJob(t, s, func(q *request) {
		id := newID()
		q.chatStoreArtifact(original, id, "Synthetic object", M{"marker": "synthetic"})
		call := M{"tool_id": "core.chat_context.read", "arguments": M{"id": id, "revision": 1, "full": true}}
		value, problem := q.chatPrepareContextCall(call, original)
		if problem != "" || obj(value, "value")["marker"] != "synthetic" {
			t.Fatal("direct read lost original data", problem)
		}
		if _, problem := q.chatPrepareContextCall(call, other); problem == "" {
			t.Fatal("direct read crossed session boundary")
		}
		if _, problem := q.chatPrepareContextCall(M{"tool_id": "core.chat_context.save"}, original); problem == "" {
			t.Fatal("preparation allowed a write")
		}
		agent := M{}
		q.chatPrepareContext(M{"calls": []M{call}}, agent, original)
		if len(workflowRecords(agent["children"])) != 0 || len(workflowRecords(agent["context_preparation"])) != 1 {
			t.Fatal("direct read started a tool workflow or lost planner result")
		}
	})
}
