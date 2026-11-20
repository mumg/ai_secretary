//go:build live_llm

package server

import (
	"strings"
	"testing"
	"time"
)

func TestLiveChatReadsLinkedMeetingDecision(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	task, _ := chatLinkedMeetingFixture(t, s)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	turn := journeyTurnWithin(t, s, str(session, "id"), "На скольких складах решили запустить пилот по связанным итогам встречи?", 6*time.Minute)
	answer := strings.ToLower(str(turn, "answer"))
	if !strings.Contains(answer, "склад") || !(strings.Contains(answer, "трёх") || strings.Contains(answer, "трех") || strings.Contains(answer, "3")) {
		t.Fatal("answer missed the decision beyond the linked meeting excerpt", answer)
	}
	policyJob(t, s, func(q *request) {
		found := false
		for _, row := range q.rows("SELECT details FROM chat_activity WHERE request_id=$1 AND kind='context_preparation'", turn["id"]) {
			data := obj(row, "details")
			if data["tool_id"] == "core.links.read" && data["status"] == "COMPLETED" && strings.Contains(str(obj(data, "result"), "content"), "пилот запускаем на трёх") {
				found = true
			}
		}
		if !found {
			t.Fatal("model did not read the linked decision before answering")
		}
	})
}
