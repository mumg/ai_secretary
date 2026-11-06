package server

import (
	"fmt"
	"strings"
)

type reviewedConversationTask struct {
	item    M
	sources []conversationSource
	proof   conversationSource
	record  M
	allowed bool
}

// A matching quote is not proof of an action. The semantic verdict is checked
// independently, and even an approving verdict cannot invent a source or turn
// somebody else's promise into the user's commitment.
func conversationTaskProof(verdict M, sources []conversationSource) (conversationSource, bool) {
	kind, assignee := str(verdict, "kind"), str(verdict, "assignee")
	if (kind != "request" && kind != "commitment") || (assignee != "user" && assignee != "uncertain") {
		return conversationSource{}, false
	}
	quote := clean(str(verdict, "evidence_quote"))
	if quote == "" {
		return conversationSource{}, false
	}
	for _, source := range sources {
		if str(source.Event, "external_id") != str(verdict, "evidence_message_id") || !strings.Contains(clean(str(source.Event, "body")), quote) {
			continue
		}
		if kind == "commitment" && (source.Event["direction"] != "OUTGOING" || assignee != "user") {
			return conversationSource{}, false
		}
		return conversationSource{Event: source.Event, Quote: quote}, true
	}
	return conversationSource{}, false
}

func (q *request) reviewConversationTasks(items []M, batch map[string]M, events []M, input M, threadID any, snapshot string) []reviewedConversationTask {
	reviews := []reviewedConversationTask{}
	proposed := []M{}
	for _, item := range items {
		sources, valid := conversationSources(item, batch, events)
		if !valid {
			continue
		}
		id := fmt.Sprintf("C%d", len(reviews)+1)
		// Exclude confidence and claimed assignee to avoid anchoring the verifier.
		proposed = append(proposed, M{"candidate_id": id, "title": obj(item, "task")["title"], "message_ids": item["message_ids"], "evidence": item["evidence"]})
		reviews = append(reviews, reviewedConversationTask{item: item, sources: sources, record: M{"candidate_id": id, "title": bounded(str(obj(item, "task"), "title"), 500), "schema_version": 1}})
	}
	if len(reviews) == 0 {
		return reviews
	}
	payload := copyMap(input)
	payload["proposed_tasks"] = proposed
	response := must(q.analyze(AnalysisRequest{Purpose: "conversation_summary", Schema: "ConversationTaskReview", Prompt: str(obj(llmDefinitions, "prompts"), "conversation_task_review"), Input: compactLLMInput(compactConversationParticipants(payload)), Scope: &AnalysisScope{ID: threadID, Key: snapshot + ":task-review-v1"}}))
	verdicts := map[string]M{}
	for _, verdict := range workflowRecords(response.Value["verdicts"]) {
		id := str(verdict, "candidate_id")
		if verdicts[id] != nil {
			fail(502, "Повторный результат проверки кандидата задачи")
		}
		verdicts[id] = verdict
	}
	if len(verdicts) != len(reviews) {
		fail(502, "Неполный результат проверки кандидатов задач")
	}
	for i := range reviews {
		review := &reviews[i]
		verdict := verdicts[str(review.record, "candidate_id")]
		if verdict == nil {
			fail(502, "Неизвестный кандидат в результате проверки задач")
		}
		review.proof, review.allowed = conversationTaskProof(verdict, review.sources)
		for key, value := range assignmentExplanationFields(verdict, "kind", "assignee", "evidence_message_id", "evidence_quote", "reason") {
			review.record[key] = value
		}
		review.record["model"] = response.Model.Name
		review.record["checked_at"] = q.now()
		review.record["intent_confirmed"] = review.allowed
		review.record["outcome"] = "rejected_intent_or_proof"
		if review.allowed {
			review.record["outcome"] = "rejected_domain_rules"
		}
	}
	return reviews
}
