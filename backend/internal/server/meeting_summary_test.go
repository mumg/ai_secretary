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
