package server

import (
	"strings"
	"testing"
)

func TestMeetingTranscriptChunksPreserveEveryCharacter(t *testing.T) {
	body := "13:27:55 · А\nПривет!\n\n" + strings.Repeat("13:40:00 · Б\nДанные каталога в том же потоке.\n\n", 200) + "13:53:17 · А\nДоговорились."
	chunks := meetingTranscriptChunks(body, 4000)
	if len(chunks) < 2 || strings.Join(chunks, "") != body {
		t.Fatal("transcript was truncated or changed")
	}
	for _, chunk := range chunks {
		if len([]rune(chunk)) > 4000 {
			t.Fatal("chunk exceeds the model budget")
		}
	}
	longUtterance := strings.Repeat("Данные🙂", 2200)
	if strings.Join(meetingTranscriptChunks(longUtterance, 4000), "") != longUtterance {
		t.Fatal("a long utterance was truncated")
	}
}

func TestMeetingSummaryUsesSmallRequestsForLongTranscript(t *testing.T) {
	body := "13:27:55 · А\nНачало встречи.\n\n" + strings.Repeat("13:40:00 · Б\nОбсуждаем тестовый обмен каталогом.\n\n", 440) + "13:53:17 · А\nДобавим отдельное задание."
	parts := map[int]string{}
	answer := summarizeMeetingWith(M{"subject": "Тестовый каталог", "body": body}, 16384, func(prompt string, input any, schema, purpose string) M {
		if schema == "MeetingSummaryFacts" {
			value := input.(M)
			parts[int(num(value, "part"))] = str(value, "transcript")
			return M{"facts": []any{}}
		}
		return M{"summary": "Тестовый обмен сохранён; добавлена ежедневная проверка каталога.", "decisions": []string{}, "agreements": []string{}}
	})
	var received strings.Builder
	for i := 1; i <= len(parts); i++ {
		received.WriteString(parts[i])
	}
	if len(parts) < 2 || received.String() != body || !strings.Contains(str(answer, "summary"), "ежедневная") {
		t.Fatalf("long transcript was skipped: parts=%d answer=%v", len(parts), answer)
	}
}

func TestMeetingSummaryFallsBackToFactsAfterDirectTimeout(t *testing.T) {
	body := "12:00 · Участник\nРешили проверить тестовый каталог."
	factsCalls := 0
	answer := summarizeMeetingWith(M{"subject": "Тестовый каталог", "body": body}, 4096, func(_ string, input any, schema, _ string) M {
		switch schema {
		case "":
			return M{"_timed_out": true}
		case "MeetingSummaryFacts":
			factsCalls++
			return M{"facts": []any{M{"kind": "decision", "text": "Проверить каталог", "evidence": "Решили проверить тестовый каталог."}}}
		case "MeetingSummaryResult":
			return M{"summary": "Проверить каталог.", "decisions": []string{"Проверить каталог"}}
		}
		t.Fatalf("unexpected schema %s", schema)
		return nil
	})
	if factsCalls != 1 || str(answer, "summary") != "Проверить каталог." {
		t.Fatalf("direct timeout did not use facts funnel: calls=%d answer=%v", factsCalls, answer)
	}
}

func TestMeetingSummaryAnalyzesWholeLongTranscript(t *testing.T) {
	parts := map[int]string{}
	finalFacts := 0
	body := "13:27:55 · А\nНачало встречи.\n\n" + strings.Repeat("13:40:00 · Б\nОбсуждаем тестовый обмен каталогом.\n\n", 160) + "13:53:17 · А\nДобавим отдельное задание."
	answer := summarizeMeetingWith(M{"subject": "Тестовый каталог", "body": body}, 4096, func(prompt string, value any, schema, purpose string) M {
		input := value.(M)
		switch schema {
		case "MeetingSummaryFacts":
			part := int(num(input, "part"))
			chunk := str(input, "transcript")
			parts[part] = chunk
			return M{"facts": []any{M{"kind": "decision", "text": "Факт из части", "evidence": string([]rune(chunk)[:min(20, len([]rune(chunk)))])}}}
		case "MeetingSummaryResult":
			finalFacts = len(input["facts"].([]M))
			return M{"summary": "Тестовый обмен сохранён; добавлена ежедневная проверка каталога.", "decisions": []string{"Добавить проверку каталога"}, "agreements": []string{"Проверить объём"}}
		}
		t.Fatalf("unexpected schema %s", schema)
		return nil
	})
	if !strings.Contains(str(answer, "summary"), "ежедневная") {
		t.Fatal(answer)
	}
	var received strings.Builder
	for i := 1; i <= len(parts); i++ {
		received.WriteString(parts[i])
	}
	if len(parts) < 2 || received.String() != body || finalFacts != len(parts) {
		t.Fatalf("full source not analyzed: parts=%d facts=%d", len(parts), finalFacts)
	}
}

func TestMeetingSummaryMergesAllFactGroups(t *testing.T) {
	body := strings.Repeat("12:00:00 · Участник\n"+strings.Repeat("содержание ", 390)+"\n\n", 6)
	parts := 0
	result := summarizeMeetingWith(M{"subject": "Обсуждение", "body": body}, 4096, func(_ string, value any, schema, _ string) M {
		input := value.(M)
		if schema == "MeetingSummaryFacts" {
			parts++
			chunk := str(input, "transcript")
			return M{"facts": []any{M{"kind": "decision", "text": strings.Repeat("деталь ", 140) + string(rune('А'+parts-1)), "evidence": string([]rune(chunk)[:20])}}}
		}
		if partial, ok := input["partial_summaries"].([]M); ok {
			return M{"summary": str(partial[0], "summary") + str(partial[1], "summary"), "decisions": []string{}, "agreements": []string{}}
		}
		var summary strings.Builder
		for _, fact := range input["facts"].([]M) {
			text := str(fact, "text")
			summary.WriteString(string([]rune(text)[len([]rune(text))-1]))
		}
		return M{"summary": summary.String(), "decisions": []string{}, "agreements": []string{}}
	})
	if parts < 2 || len([]rune(str(result, "summary"))) != parts {
		t.Fatalf("a fact group was lost: parts=%d result=%v", parts, result)
	}
}
