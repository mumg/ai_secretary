package server

import (
	"strings"
	"testing"
)

func TestDynamicChatHistoryReferencesAreExplicitAndBounded(t *testing.T) {
	history := []M{{"role": "user", "content": "Ранее названные участники"}, {"role": "assistant", "content": "Два варианта ответа"}}
	context, problem := chatReferencedContext(history, M{})
	if problem != "" || len(context) != 0 {
		t.Fatal("independent request automatically inherited old messages")
	}
	context, problem = chatReferencedContext(history, M{"context_message_indexes": []int{1}})
	if problem != "" || len(context) != 1 || context[0]["content"] != "Два варианта ответа" || context[0]["history_index"] != 1 {
		t.Fatal("explicit follow-up reference was lost", context, problem)
	}
	for _, indexes := range [][]int{{2}, {0, 0}} {
		if _, problem := chatReferencedContext(history, M{"context_message_indexes": indexes}); problem == "" {
			t.Fatal("nonexistent or duplicate history reference accepted", indexes)
		}
	}
}

func TestChatFollowupKeepsLongUserRequestWithCapabilityRefusal(t *testing.T) {
	source := "Создай презентацию по синтетическому плану.\n" + strings.Repeat("Описание раздела и условия оформления.\n", 170) + "\nПоследний раздел: вымышленный итог."
	history := []M{{"role": "user", "content": source}, {"role": "assistant", "content": "Инструмент презентаций отсутствует; попробуйте после его подключения."}}
	if len(fitHistory(history, 8000)) != 1 {
		t.Fatal("fixture must reproduce the old orphaned refusal")
	}
	fitted := fitChatHistory(history)
	if len(fitted) != 2 || fitted[0]["content"] != source || fitted[1]["role"] != "assistant" {
		t.Fatal("retry lost the original Cyrillic material")
	}
	context, problem := chatReferencedContext(history, M{"context_message_indexes": []int{0}})
	if problem != "" || len(context) != 1 || context[0]["content"] != source {
		t.Fatal("tool goal review uses a different history window")
	}
	users := chatUserMessages(history)
	if len(users) != 1 || users[0]["content"] != source {
		t.Fatal("user request disappeared from tool context")
	}
}

func TestChatHistoryNeverRetainsAnOrphanedAssistantReply(t *testing.T) {
	history := []M{{"role": "user", "content": "Сохрани синтетический документ"}, {"role": "assistant", "content": strings.Repeat("Ответ ", 10000)}}
	fitted := fitChatHistory(history)
	packed, err := packChatInput(M{"history": fitted}, "Служебная инструкция", nil, 4096, 512)
	if err != nil {
		t.Fatal(err)
	}
	messages := workflowRecords(packed["history"])
	if len(messages) != 2 || messages[0]["content"] != history[0]["content"] || !boolean(messages[1], "content_truncated") {
		t.Fatal("assistant displaced source rather than becoming an explicit excerpt")
	}
	history = []M{{"role": "assistant", "content": "Ответ без исходного поручения"}, {"role": "user", "content": strings.Repeat("Материал ", 10000)}}
	fitted = fitChatHistory(history)
	if len(fitted) != 1 || fitted[0]["content"] != history[1]["content"] {
		t.Fatal("source records were clipped before model selection")
	}
}
