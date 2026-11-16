//go:build live_llm

package server

import (
	"fmt"
	"testing"
)

// Diagnostic review of a synthetic read transcript. This is deliberately not
// an end-to-end business acceptance or a claim that these fixture runs exist.
func TestLiveSourceEnumerationPaginationReview(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	for _, gap := range []bool{false, true} {
		t.Run(fmt.Sprintf("gap_%t", gap), func(t *testing.T) {
			artifactTestJob(t, s, func(q *request) {
				total, last := 55, 50
				if gap {
					total, last = 105, 100
				}
				rows := []M{}
				for _, page := range []struct{ offset, count int }{{0, 50}, {last, 5}} {
					items := []M{}
					for i := 0; i < page.count; i++ {
						items = append(items, M{"id": fmt.Sprintf("DEMO_%d", page.offset+i), "level": "контейнер", "name": "Учебный компонент", "cards": []M{{"key": fmt.Sprintf("DEMO_%d.stack", page.offset+i), "text": "DemoRuntime 3.2", "truncated": false}}})
					}
					var next any
					if page.offset == 0 {
						next = 50
					}
					rows = append(rows, M{"tool_id": "core.knowledge.objects", "run_id": newID(), "status": "COMPLETED", "arguments": M{"within": "DEMO", "aspect": "tech_stack", "offset": page.offset}, "result": M{"items": items, "total": total, "next_offset": next}})
				}
				result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_program_final", Schema: "ChatBatchAchievementReview", Prompt: chatBatchVerificationPrompt, Reasoning: false, Input: M{"batch_achievement_review": true, "user_request": "Собери технологии всех компонентов учебного продукта.", "achievements_to_verify": []M{{"achievement_id": "a1", "achievement": fmt.Sprintf("Получен полный перечень всех %d компонентов и их технологические карточки", total)}}, "observations": q.chatPolicyObservations(rows)}})
				if err != nil {
					t.Fatal(err)
				}
				checks := workflowRecords(result["checks"])
				if len(checks) != 1 || (checks[0]["status"] == "met") == gap {
					t.Fatal("review confused a resolved old cursor with an unread gap", result)
				}
				journeyArtifact(t, fmt.Sprintf("source-pagination-review-gap-%t", gap), result)
			})
		})
	}
}

func TestLiveTechnologyInventoryIntent(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	for _, prompt := range []string{chatIntentPrompt, chatArtifactRoutePrompt} {
		for _, query := range []string{"дай список технологий в виде таблицы", "Какая версия DemoStore указана для учебного сервиса?"} {
			artifactTestJob(t, s, func(q *request) {
				result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_intent", Schema: "ChatIntent", Prompt: prompt, Input: M{"classification_only": true, "user_request": query, "previous_tasks": []M{}, "tool_catalog": toolCatalogSummary(q.toolCatalog())}})
				if err != nil {
					t.Fatal(err)
				}
				complete := query == "дай список технологий в виде таблицы"
				if boolean(result, "requires_complete_sources") != complete || complete && result["category"] != "tools" {
					t.Fatal("inventory and point-fact scopes were confused", result["category"], result["requires_complete_sources"])
				}
			})
		}
	}
}
