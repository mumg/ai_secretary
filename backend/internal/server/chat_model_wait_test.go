package server

import (
	"strings"
	"testing"
	"time"
)

func TestChatModelWaitBacksOffOnlyForConsecutiveOutages(t *testing.T) {
	now := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	operation := M{}
	delays := []int{}
	for attempt := 1; attempt <= 7; attempt++ {
		wait, delay, expired := chatModelWaitNext(operation, attempt, now)
		if expired {
			t.Fatal("short outage expired the wait window")
		}
		delays = append(delays, int(delay/time.Second))
		operation = M{"model_wait": wait}
	}
	if want := []int{30, 60, 120, 240, 480, 900, 900}; string(workflowJSON(delays)) != string(workflowJSON(want)) {
		t.Fatal("unexpected backoff", delays)
	}
	if wait, _, _ := chatModelWaitNext(operation, 12, now); num(wait, "count") != 1 {
		t.Fatal("a successful turn between outages did not start a new window")
	}
	if _, _, expired := chatModelWaitNext(operation, 8, now.Add(chatModelWaitWindow)); !expired {
		t.Fatal("a long outage never paused the task")
	}
	live := M{"object_type": "chat", "mode": "live"}
	if !chatModelUnavailable(live, &llmFailure{message: "Модель вернула HTTP 429", unavailable: true}) {
		t.Fatal("an overloaded model was not treated as an outage")
	}
	for _, err := range []error{&llmFailure{message: "Превышено время ожидания ответа модели", unavailable: true}, &llmFailure{message: "Модель вернула HTTP 400", terminal: true}, &llmFailure{message: "Ответ модели не является JSON"}} {
		if chatModelUnavailable(live, err) {
			t.Fatal("a possibly deterministic failure waits for hours", err)
		}
	}
	if chatModelUnavailable(M{"object_type": "chat", "mode": "live", "parent_id": newID()}, &llmFailure{unavailable: true}) {
		t.Fatal("a child tool run inherited the chat outage wait")
	}
}

func TestChatContextShortensRequestOnlyAfterOptionalTools(t *testing.T) {
	request := "Подготовь вымышленный отчёт. " + strings.Repeat("Обязательное условие вымышленного поручения. ", 100) + "Финальный маркер GOAL-731."
	tools := []M{{"id": "core.tools.search", "instructions": "Search tools"}}
	for i := 0; i < 6; i++ {
		tools = append(tools, M{"id": "synthetic.optional_" + string(rune('a'+i)), "instructions": strings.Repeat("Необязательный контракт. ", 400)})
	}
	packed, err := packChatInput(M{"user_request": request, "tools": tools}, "Instruction", nil, 8192, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if packed["user_request"] != request || boolean(packed, "user_request_truncated") {
		t.Fatal("the request was shortened while optional tool contracts could be dropped")
	}
	if !boolean(packed, "catalog_partial") {
		t.Fatal("fixture did not require dropping optional tools")
	}
	tight, err := packChatInput(M{"user_request": request + strings.Repeat(" Дополнение.", 2000), "tools": tools}, "Instruction", nil, 4096, 512)
	if err != nil {
		t.Fatal(err)
	}
	w := obj(tight, "context_window")
	if !boolean(tight, "user_request_truncated") || num(w, "input_tokens_estimated")+num(w, "output_tokens_reserved") > num(w, "context_tokens") {
		t.Fatal("an oversized request did not fit by the remaining excess")
	}
	if text := str(tight, "user_request"); !strings.Contains(text, "GOAL-731") && !strings.Contains(text, "Дополнение") || len(text) < 1000 {
		t.Fatal("the request was shortened far below the available budget", len(text))
	}
}
