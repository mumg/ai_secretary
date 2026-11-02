package server

import (
	"strings"
	"testing"
)

func chatGoalRecencyHistory() []M {
	return []M{
		{"role": "user", "content": "Покажи карточки 2, 4 и 6."},
		{"role": "assistant", "content": "Карточки 2, 4 и 6 показаны."},
		{"role": "user", "content": "Почему такой макет у карточки 4?"},
		{"role": "assistant", "content": "Карточка 4 пока содержит только заголовок."},
		{"role": "user", "content": "Перечисли доступные иллюстрации."},
		{"role": "assistant", "content": "1. Облако. 2. Ассистент."},
		{"role": "user", "content": "Покажи карточку 3 с иллюстрацией 2."},
		{"role": "assistant", "content": "Показана обновлённая карточка 3."},
		{"role": "user", "content": "Покажи только карточку 2 с контурной иконкой."},
		{"role": "assistant", "content": "Показана только обновлённая карточка 2."},
	}
}

func TestChatGoalReviewKeepsRecentDialogueInsteadOfUnrelatedRecall(t *testing.T) {
	s := testServer(t)
	old := chatContextFixture(t, s, "", "Пока сомневаюсь: карточки 2, 4 и 6.", true)
	current := chatContextFixture(t, s, str(old, "session_id"), "Пока сомневаюсь.", false)
	drainChatContextIndex(t, s)
	history := chatGoalRecencyHistory()
	before := hash(history)
	input := make(chan M, 1)
	chatWorkflowModel(t, s, func(M) any { t.Error("Unexpected planning call"); return M{} }, nil, func(value M) any {
		input <- value
		return M{"faithful": true, "issues": []string{}}
	})
	policyJob(t, s, func(q *request) {
		// A lexical match exists. The review must not receive it as if it were
		// the latest exchange; explicit referenced context remains available.
		if len(workflowRecords(q.chatSearchContext(current, M{"query": current["query"]})["items"])) == 0 {
			t.Fatal("Fixture did not create the misleading older match")
		}
		q.workflowRun = M{"object_type": "chat", "object_id": current["id"]}
		original := workflowClone(current)
		original["history"] = history
		q.chatGoalReview(original, current, M{"goal": "Уточнить сомнения без изменения карточек", "scope": []string{"Последняя показанная карточка"}, "completion_criteria": []string{"Уточняющий вопрос задан"}}, []M{{"role": "user", "content": "Явно выбранный старый источник", "history_index": 0}})
	})
	got := <-input
	if got["recalled_context"] != nil {
		t.Fatal("Unrelated semantic/lexical history was injected into the review", got["recalled_context"])
	}
	recent := workflowRecords(got["history"])
	if len(recent) != 6 || num(recent[0], "history_index") != 4 || num(recent[5], "history_index") != 9 || !strings.Contains(str(recent[5], "content"), "только обновлённая карточка 2") {
		t.Fatal("The latest exchange or stable source indexes were lost", recent)
	}
	if strings.Contains(string(workflowJSON(recent)), "карточки 2, 4 и 6") || len(workflowRecords(got["referenced_context"])) != 1 || hash(history) != before {
		t.Fatal("Older recall replaced recency, explicit references disappeared, or the source changed")
	}
}
