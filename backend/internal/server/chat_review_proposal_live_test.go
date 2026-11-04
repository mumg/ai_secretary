//go:build live_llm

package server

import (
	"strings"
	"testing"
)

func TestLiveChatFoundTimeAppearsInAnswerOrConcreteProposal(t *testing.T) {
	s := liveConnectionServer(t)
	policyJob(t, s, func(q *request) {
		reviewTools := []M{}
		for _, tool := range q.toolCatalog() {
			if tool["id"] == "core.review" {
				reviewTools = append(reviewTools, tool)
			}
		}
		observations := []M{{"tool_id": "core.calendar.find_time", "status": "COMPLETED", "arguments": M{"emails": []string{"alpha@example.invalid", "beta@example.invalid", "owner@example.invalid"}, "duration_minutes": 60}, "result": M{"status": "found", "complete": true, "fully_free_found": true, "timezone": "Europe/Moscow", "slots": []M{{"start": "2031-05-12T14:00:00+03:00", "end": "2031-05-12T15:00:00+03:00", "fully_free": true, "total_participants": 3, "free_count": 3}}}}}
		for _, confirm := range []bool{false, true} {
			query := "Подбери время для встречи с Учебным Участником А и Учебным Участником Б."
			if confirm {
				query = "Согласуй со мной конкретные параметры найденного времени через core.review в режиме confirmation для учебной встречи с Учебным Участником А и Учебным Участником Б."
			}
			input := M{"phase": "execute", "user_request": query, "tools": reviewTools, "observations": observations, "now": "2031-05-05T10:00:00+03:00", "timezone": "Europe/Moscow", "user_identity": M{"names": []string{"Учебный Владелец"}, "addresses": []string{"owner@example.invalid"}}}
			decision := must(q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolDecision", Reasoning: false, Prompt: chatToolPrompt, Input: input}))
			visible := str(decision, "answer")
			if confirm {
				args := obj(decision, "arguments")
				if decision["action"] != "call" || decision["tool_id"] != "core.review" || chatReviewProposalProblem(args) != "" {
					t.Fatalf("model did not produce a concrete confirmation: %v", decision)
				}
				visible = ""
				for _, field := range workflowRecords(args["proposal"]) {
					visible += str(field, "label") + ": " + str(field, "value") + "\n"
				}
			} else if decision["action"] != "answer" {
				t.Fatalf("find-only request was replaced with another action: %v", decision)
			}
			if !strings.Contains(visible, "14:00") || !strings.Contains(visible, "15:00") || !strings.Contains(visible, "12") || !(strings.Contains(visible, "МСК") || strings.Contains(visible, "Europe/Moscow") || strings.Contains(visible, "+3") || strings.Contains(visible, "+03")) {
				t.Errorf("found date, interval or timezone missing from visible result (confirmation=%v): %s", confirm, visible)
			}
		}
	})
}
