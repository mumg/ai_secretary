package server

import (
	"strings"
	"testing"
)

func TestMeetingSummaryStreamsWholeTranscript(t *testing.T) {
	body := "Начало встречи.\n" + strings.Repeat("Обсуждаем вымышленный каталог.\n", 1600) + "В конце решили вести журнал."
	calls := 0
	answer := summarizeMeetingWith(M{"subject": "Вымышленный каталог", "body": body}, 16384,
		func(_ string, input any, schema, purpose string) M {
			calls++
			if input != body || schema != "" || purpose != "meeting_summary" {
				t.Fatal("transcript was summarized before final analysis")
			}
			return M{"answer": "Решили вести журнал."}
		})
	if calls != 1 || str(answer, "summary") != "Решили вести журнал." {
		t.Fatal("full transcript analysis failed")
	}
}

func TestMeetingEmptyResultDoesNotComplete(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("empty meeting result accepted")
		}
	}()
	summarizeMeetingWith(M{"body": "Вымышленная встреча"}, 16384, func(string, any, string, string) M { return M{} })
}

func TestMeetingSummaryDoesNotInferParticipantRoles(t *testing.T) {
	body := "00:01 · Вымышленный участник А: Предлагаю начать обсуждение каталога.\n00:02 · Вымышленный участник Б: Я подготовлю журнал изменений."
	expected := "Участники: Вымышленный участник А, Вымышленный участник Б.\nДоговорённость: Вымышленный участник Б подготовит журнал изменений."
	calls := 0
	result := summarizeMeetingWith(M{"body": body}, 16384, func(prompt string, input any, schema, purpose string) M {
		calls++
		if input != body || purpose != "meeting_summary" || schema != "" {
			t.Fatal("participant rule changed the meeting input or request routing")
		}
		for _, rule := range []string{"Не определяй и не указывай роли", "только имена", "без группировки по ролям", "сохраняй конкретных ответственных"} {
			if !strings.Contains(prompt, rule) {
				t.Fatalf("actual summary request lacks participant policy: %s", rule)
			}
		}
		return M{"answer": expected}
	})
	if calls != 1 || str(result, "summary") != expected {
		t.Fatal("names or explicit action ownership were lost")
	}
	for _, key := range []string{"analyze", "meeting_summary_facts", "meeting_summary"} {
		if !strings.Contains(str(obj(llmDefinitions, "prompts"), key), "Не определяй и не указывай роли") {
			t.Fatalf("meeting analysis stage %s lacks participant policy", key)
		}
	}
}
