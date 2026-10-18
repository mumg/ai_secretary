package server

import (
	"strings"
	"testing"
)

func TestStaleSemanticSearchWarningDoesNotEnterChatHistory(t *testing.T) {
	history := fitHistory([]M{
		{"role": "user", "content": "Что изменилось в проекте?"},
		{"role": "assistant", "content": "Найдены материалы.\n\n" + semanticSearchWarning},
	}, 2000)
	if len(history) != 2 || str(history[1], "content") != "Найдены материалы." {
		t.Fatalf("stale search state remained in history: %#v", history)
	}
	if got := stripSemanticSearchWarning("Найдены материалы.\n\n" + semanticSearchWarning); got != "Найдены материалы." {
		t.Fatalf("stale warning remained in a recovered search answer: %q", got)
	}
	if got := stripSemanticSearchWarning("Состояние поиска: hybrid."); got != "Состояние поиска: hybrid." {
		t.Fatalf("valid answer changed: %q", got)
	}
	if got := stripSemanticSearchWarning("Вопрос о фразе «" + semanticSearchWarning + "» остаётся открытым."); !strings.Contains(got, semanticSearchWarning) {
		t.Fatalf("warning quoted inside the answer was removed: %q", got)
	}
}
