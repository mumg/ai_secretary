package server

import (
	"strings"
	"testing"
)

func TestChatReviewCandidateDescriptionsReachDialogueAndSuggestions(t *testing.T) {
	s := testServer(t)
	const first = "participant.alpha@example.invalid"
	const second = "participant.beta@example.invalid"
	const clarification = "На следующей неделе, 30 минут"
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "execution_control") {
			messages := stringsArray(input["new_messages"])
			if len(messages) != 1 || !strings.Contains(messages[0], second) || !strings.Contains(messages[0], clarification) {
				t.Error("selected candidate and free-text conditions were not delivered together")
			}
			review := workflowRecords(input["reviews"])[0]
			return M{"action": "review", "review_id": review["id"], "revision": review["revision"], "status": "APPROVED", "selected_ids": []string{"beta"}, "text": clarification, "reply": "Участник и условия выбраны."}
		}
		if len(workflowRecords(input["observations"])) == 0 {
			return M{"action": "call", "tool_id": "core.review", "arguments": M{"title": "Выберите участника", "description": "Уточните период и длительность.", "answer_mode": "single", "allow_text": true, "options": []M{
				{"id": "alpha", "label": "Учебный Участник", "description": first, "value": first},
				{"id": "beta", "label": "Учебный Участник", "description": second, "value": second},
			}}}
		}
		return M{"action": "answer", "answer": "Условия получены; внешних действий не выполнял."}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Выбрать участника учебной встречи"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 20)
	current := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	options := workflowRecords(current["suggestions"])
	if len(options) != 2 {
		t.Fatalf("candidate quick replies missing: %d", len(options))
	}
	if options[0]["label"] == options[1]["label"] || !strings.Contains(str(options[1], "label"), second) || !strings.Contains(str(options[1], "text"), second) {
		t.Fatal("same-name candidates cannot be distinguished or selected")
	}
	dialogue := string(workflowJSON(current["messages"]))
	if !strings.Contains(dialogue, first) || !strings.Contains(dialogue, second) {
		t.Fatal("verified candidate descriptions are missing from the conversation")
	}
	policyJob(t, s, func(q *request) {
		pending := q.wfOne(`SELECT w.* FROM wf_reviews w JOIN wf_runs r ON r.id=w.run_id WHERE r.object_id=$1 AND w.state='PENDING'`, turn["id"])
		source := obj(q.workflowReview(str(pending, "id")), "source")
		if source["kind"] != "chat" || source["id"] != session["id"] {
			t.Fatal("review provenance does not point to the originating chat")
		}
	})
	call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": str(options[1], "text") + ". " + clarification}, 202)
	if !s.processChatControls(t.Context()) {
		t.Fatal("candidate answer was not handled")
	}
	policyJob(t, s, func(q *request) {
		review := q.wfOne(`SELECT w.* FROM wf_reviews w JOIN wf_runs r ON r.id=w.run_id WHERE r.object_id=$1 AND w.state='APPROVED'`, turn["id"])
		answer := obj(review, "answer")
		values := stringsArray(answer["values"])
		if len(values) != 1 || values[0] != second || answer["text"] != clarification {
			t.Fatal("answer did not preserve stored candidate value and additional conditions")
		}
	})
}
