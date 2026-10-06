package server

import "testing"

func TestEmailDeltaKeepsOnlyNewReplyWhenPriorTextIsIncluded(t *testing.T) {
	prior := "Согласовали исходные требования по проекту и ждём следующего шага."
	for _, tc := range []struct{ name, body, want string }{
		{"reply above", "Проверь новую версию.\n\n" + prior, "Проверь новую версию."},
		{"reply below", prior + "\n\nПроверь новую версию.", "Проверь новую версию."},
		{"same content", prior, ""},
		{"edited quote", "Проверь новую версию.\n\nСогласовали другие требования по проекту и ждём следующего шага.", "Проверь новую версию."},
		{"mail quotation", "Проверь новую версию.\nFrom: colleague@example.test\n" + prior, "Проверь новую версию."},
		{"missing prior but marked quote", "Проверь новую версию.\nFrom: colleague@example.test\nСтарое поручение.", "Проверь новую версию."},
		{"missing prior with Outlook quote", "Проверь новую версию.\n29 сент. 2026 г., Коллега написал(а):\nСтарое поручение.", "Проверь новую версию."},
		{"ambiguous inline quote", "Проверь новую версию. Согласовали другие требования по проекту и ждём следующего шага.", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := emailDelta(tc.body, prior); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEmailDeltaComparesOutlookQuoteWithPreviousMessage(t *testing.T) {
	previous := "Согласовали параметры тестового потока для передачи прайс-листа.\nserver.example.test:443\n\n" +
		"От: Первый участник <first@example.test>\nДата: вчера\nОбсудим исходный вопрос."
	current := "Ответ: топик нужно создать в системе-получателе.\n\n29 сент. 2026 г., в 17:01, Коллега <colleague@example.test> написал(а):\n\n" +
		"Согласовали параметры тестового потока для передачи прайс-листа.\nserver.example.test:443<http://server.example.test:443/>\n\n" +
		"От: Первый участник <first@example.test<mailto:first@example.test>>\nДата: вчера\nОбсудим исходный вопрос."
	if got := emailDelta(current, previous); got != "Ответ: топик нужно создать в системе-получателе." {
		t.Fatalf("quoted previous message leaked into model input: %q", got)
	}
}

func TestFocusedTaskSignalUsesCurrentFragment(t *testing.T) {
	if needsFocusedTaskCheck("Обсуждение", "Спасибо, получил информацию.") {
		t.Fatal("status-only reply triggered a second model request")
	}
	if !needsFocusedTaskCheck("Обсуждение", "Пожалуйста, проверь новую версию.") {
		t.Fatal("explicit request did not trigger a second check")
	}
	if !needsFocusedTaskCheck("Согласование спецификации", "Направляю документ.") {
		t.Fatal("action subject did not trigger a second check")
	}
	if needsFocusedTaskCheck("Согласование спецификации", "") {
		t.Fatal("empty repeated message triggered a second check")
	}
}
