package server

import "testing"

func TestChatContextReadsRequireDirectPreparation(t *testing.T) {
	for _, id := range []string{"core.memory.search", "core.memory.read", "core.chat_context.read", "core.chat_context.search", "core.chat_context.read_message", "core.context.refresh", "core.execution.result"} {
		if chatProgramContextReadProblem(M{}, M{"tool_id": id}) == "" {
			t.Fatal("understanding read allowed in script", id)
		}
	}
	plan := M{"declarations": []M{{"tool_id": "core.chat_context.save"}}}
	call := M{"tool_id": "core.chat_context.read", "options": M{"purpose": "transform"}}
	if problem := chatProgramContextReadProblem(M{"plan": plan}, call); problem != "" {
		t.Fatal("read-modify-save rejected", problem)
	}
	if chatProgramContextReadProblem(M{}, call) == "" || chatProgramContextReadProblem(M{"plan": plan}, M{"tool_id": "core.chat_context.read"}) == "" {
		t.Fatal("transformation needs both purpose and declared write")
	}
	if chatProgramContextReadProblem(M{"plan": plan}, M{"tool_id": "core.memory.read", "options": M{"purpose": "transform"}}) == "" {
		t.Fatal("context transformation exception allowed memory read")
	}
}

func TestChatContextPreparationUsesScopedReadHandlers(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебное чтение контекста", false)
	other := chatContextFixture(t, s, "", "Другой учебный контекст", false)
	policyJob(t, s, func(q *request) {
		id := newID()
		q.chatProgramStoreArtifact(original, id, "Synthetic object", M{"marker": "synthetic"})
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
		if len(obj(agent, "program")) != 0 || len(workflowRecords(agent["context_preparation"])) != 1 {
			t.Fatal("direct read created a script or lost planner result")
		}
	})
}
