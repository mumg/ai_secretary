//go:build live_llm

package server

import (
	"strings"
	"testing"
	"time"
)

const memoryCoverageQuery = "Подготовь для руководителя полный список технологий и их версий по продукту DEMO_PRODUCT. Покажи отдельно стек каждого сервиса. Если версия не указана, так и отметь."

func TestLiveChatMemoryCoverageFromRequest(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	entry := memoryBusinessCoverageFixture(t, s)
	row := journeyTurnWithin(t, s, journeySession(t, s), memoryCoverageQuery, 10*time.Minute)
	journeyFacts(t, row, stringsArray(entry["expected"])...)
	lower := strings.ToLower(str(row, "answer"))
	unknown := false
	for _, word := range []string{"не указан", "неизвест", "нет данных", "н/д", "не определ", "отсутств"} {
		unknown = unknown || strings.Contains(lower, word)
	}
	if !unknown {
		t.Error("unknown queue version was not marked")
	}
	for _, technical := range []string{"next_offset", "text_complete", "truncated=", "core.memory.", "ref_"} {
		if strings.Contains(str(row, "answer"), technical) {
			t.Error("business answer exposed internal protocol", technical)
		}
	}
}
