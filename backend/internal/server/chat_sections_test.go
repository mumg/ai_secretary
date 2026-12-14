package server

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestChatSectionsStreamOnlyPublicBodyAtEveryByteBoundary(t *testing.T) {
	prototype := newChatSections(nil)
	body := "Обычное слово MESSAGE.\r\nINTENT и END тоже текст.\n---------------another-id-MESSAGE\nГотово: 世界."
	for split := 0; split <= len(prototype.prefix+"MESSAGE\n"+body+"\n"+prototype.prefix+"END\n"); split++ {
		var shown strings.Builder
		p := newChatSections(func(delta string) {
			if !utf8.ValidString(delta) {
				t.Error("partial UTF-8 was exposed to the UI")
			}
			shown.WriteString(delta)
		})
		stream := p.prefix + "MESSAGE\n" + body + "\n" + p.prefix + "END\n"
		if err := p.feed(stream[:split]); err != nil {
			t.Fatal(split, err)
		}
		if err := p.feed(stream[split:]); err != nil {
			t.Fatal(split, err)
		}
		result, err := p.finish()
		if err != nil || result["category"] != "conversation" || result["answer"] != body || strings.TrimSpace(shown.String()) != body {
			t.Fatalf("split %d lost public text or leaked framing: %v %v", split, result, err)
		}
	}
}

func TestChatSectionsPublishBeforeEndAndKeepIntentPrivate(t *testing.T) {
	var shown strings.Builder
	p := newChatSections(func(delta string) { shown.WriteString(delta) })
	for _, part := range []string{p.prefix + "INTENT\r\n", `{"category":"tools","continuation_request_id":null}`, "\r\n" + p.prefix + "MESSAGE\r\n", "Проверю", " материалы."} {
		if err := p.feed(part); err != nil {
			t.Fatal(err)
		}
	}
	if shown.String() != "Проверю материалы." || p.ended() {
		t.Fatal("public text was buffered until END, or control JSON leaked", shown.String())
	}
	if err := p.feed("\n" + p.prefix + "MESSAGE\nСохраняю область запроса.\n" + p.prefix + "END"); err != nil {
		t.Fatal(err)
	}
	result, err := p.finish()
	if err != nil || result["category"] != "tools" || result["_message"] != "Проверю материалы.\n\nСохраняю область запроса." || result["answer"] != nil {
		t.Fatal("intent and multiple public sections were not separated", result, err)
	}
	messages := workflowRecords(result["_messages"])
	if len(messages) != 2 || messages[0]["content"] != "Проверю материалы." || messages[1]["content"] != "Сохраняю область запроса." {
		t.Fatal("END without a newline must preserve the last public section", messages)
	}
}

func TestChatSectionsEscapeLiteralCurrentMarkersAndIgnoreOtherIDs(t *testing.T) {
	p := newChatSections(nil)
	body := "prefix " + p.prefix + "MESSAGE\n\\" + p.prefix + "MESSAGE\n\\\\" + p.prefix + "END\n---------------old-attempt-END\nMESSAGE"
	stream := p.prefix + "MESSAGE\n" + body + "\n" + p.prefix + "END\n"
	for _, b := range []byte(stream) {
		if err := p.feed(string([]byte{b})); err != nil {
			t.Fatal(err)
		}
	}
	result, err := p.finish()
	want := "prefix " + p.prefix + "MESSAGE\n" + p.prefix + "MESSAGE\n\\" + p.prefix + "END\n---------------old-attempt-END\nMESSAGE"
	if err != nil || result["answer"] != want {
		t.Fatal("literal delimiter escaped incorrectly", result, err)
	}
}

func TestChatSectionsRejectInvalidFramingBeforeAnyAction(t *testing.T) {
	for _, scenario := range []string{"wrong-id", "unknown-section", "duplicate-intent", "invalid-intent", "missing-end", "truncated-marker", "after-end", "empty-message", "invalid-utf8"} {
		t.Run(scenario, func(t *testing.T) {
			p := newChatSections(nil)
			stream := p.prefix + "MESSAGE\nГотово.\n" + p.prefix + "END\n"
			switch scenario {
			case "wrong-id":
				stream = "---------------different-id-MESSAGE\nГотово.\n" + p.prefix + "END\n"
			case "unknown-section":
				stream = p.prefix + "PRIVATE\nСлужебный текст.\n" + p.prefix + "END\n"
			case "duplicate-intent":
				stream = strings.Repeat(p.prefix+"INTENT\n"+`{"category":"tools"}`+"\n", 2) + p.prefix + "END\n"
			case "invalid-intent":
				stream = p.prefix + "INTENT\n" + `{"category":"execute_arbitrary_code"}` + "\n" + p.prefix + "END\n"
			case "missing-end":
				stream = p.prefix + "MESSAGE\nГотово."
			case "truncated-marker":
				stream = p.prefix + "MESSAGE\nГотово.\n" + p.prefix + "EN"
			case "after-end":
				stream += "unexpected trailing instruction"
			case "empty-message":
				stream = p.prefix + "MESSAGE\n\n" + p.prefix + "END\n"
			case "invalid-utf8":
				stream = p.prefix + "MESSAGE\n\xff\n" + p.prefix + "END\n"
			}
			err := p.feed(stream)
			if err == nil {
				_, err = p.finish()
			}
			if err == nil {
				t.Fatal("invalid response was accepted")
			}
		})
	}
}

func TestChatSectionsUseFreshNonceAndKeepLegacyJSONPrivate(t *testing.T) {
	first, second := newChatSections(nil), newChatSections(nil)
	if first.prefix == second.prefix || !strings.Contains(first.instruction(), first.prefix+"MESSAGE") || strings.Contains(first.instruction(), second.prefix) {
		t.Fatal("the attempt did not receive its exact unique markers")
	}
	shown := false
	p := newChatSections(func(string) { shown = true })
	if err := p.feed(`{"category":"search","continuation_request_id":null}`); err != nil {
		t.Fatal(err)
	}
	result, err := p.finish()
	if err != nil || result["category"] != "search" || shown {
		t.Fatal("legacy routing JSON was exposed or lost", result, err)
	}
}

func TestChatSectionsDoNotFinishFromAShortenedSource(t *testing.T) {
	p := newChatSections(nil)
	p.sourceIncomplete = true
	if err := p.feed(p.prefix + "MESSAGE\nIncomplete source must not produce a final answer.\n" + p.prefix + "END\n"); err != nil {
		t.Fatal(err)
	}
	result, err := p.finish()
	if err != nil || result["category"] != "tools" || result["answer"] != nil {
		t.Fatal("a direct answer bypassed the full-source reader", result, err)
	}
}
