package server

import (
	"strings"
	"testing"
)

func TestChatConversationBypassesArchive(t *testing.T) {
	for _, query := range []string{"Ответь одним словом: готово.", "Объясни разницу между списком и множеством без обращения к моим данным.", "Перефразируй текст: учебный отчёт готов.", "Опиши общие возможности этого приложения."} {
		t.Run(query, func(t *testing.T) {
			s := testServer(t)
			t.Setenv("RAG_EMBEDDING_URL", "")
			t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
			memoryFixture(t, s, "Нейтральная запись", "Отдельные сведения учебного архива.", "ACTIVE", nil, nil)
			classifications, selections, answers := 0, 0, 0
			chatWorkflowModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					classifications++
					// The provider must obey the actual constrained grammar. With
					// no conversation category it can only fall back to search.
					category := "conversation"
					if !strings.Contains(string(generationSchema("ChatIntent", input)), `"conversation"`) {
						category = "search"
					}
					return M{"category": category, "continuation_request_id": nil}
				}
				if _, ok := input["candidates"]; ok {
					selections++
					return M{"reference_ids": []string{}, "search_queries": []string{}}
				}
				answers++
				if input["query"] != query {
					t.Error("direct response lost the original request")
				}
				return "Готово."
			})
			session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
			row := chatWorkflowTurn(t, s, session, query)
			if classifications != 1 || selections != 0 || answers != 1 {
				t.Fatalf("ordinary conversation used archive relevance selection: intent=%d selection=%d answer=%d", classifications, selections, answers)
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
