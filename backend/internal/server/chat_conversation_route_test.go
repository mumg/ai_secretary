package server

import "testing"

func TestChatConversationBypassesArchive(t *testing.T) {
	for _, query := range []string{"Ответь одним словом: готово.", "Объясни разницу между списком и множеством без обращения к моим данным.", "Перефразируй текст: учебный отчёт готов.", "Опиши общие возможности этого приложения."} {
		t.Run(query, func(t *testing.T) {
			s := testServer(t)
			t.Setenv("RAG_EMBEDDING_URL", "")
			t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
			memoryFixture(t, s, "Нейтральная запись", "Отдельные сведения учебного архива.", "ACTIVE", nil, nil)
			answers := 0
			chatWorkflowModel(t, s, func(input M) any {
				if boolean(input, "classification_only") || input["candidates"] != nil {
					t.Error("ordinary conversation entered separate archive routing")
				}
				answers++
				if input["user_request"] != query {
					t.Error("direct response lost the original request")
				}
				for _, item := range workflowRecords(input["native_tool_declarations"]) {
					if obj(item, "function")["name"] == chatToolWireName("core.workflow.save") {
						t.Error("the chat advertised workflow management")
					}
				}
				return "Готово."
			})
			session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
			row := chatWorkflowTurn(t, s, session, query)
			if answers != 1 {
				t.Fatalf("ordinary conversation took %d model requests, want 1", answers)
			}
			if row["answer"] != "Готово." || len(workflowRecords(row["references"])) != 0 {
				t.Fatal("direct response has unrelated archive references or lost its answer")
			}
			policyJob(t, s, func(q *request) {
				live := q.one(`SELECT steps FROM chat_request_live WHERE request_id=$1`, row["id"])
				for _, step := range workflowRecords(live["steps"]) {
					switch step["stage"] {
					case "archive", "archive_found", "knowledge", "knowledge_found", "memory", "selection":
						t.Errorf("ordinary conversation entered retrieval stage: %s", step["stage"])
					}
				}
			})
		})
	}
}
