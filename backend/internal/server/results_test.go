package server

import (
	"testing"
	"time"
)

func TestEmailResultMatchesDatedRecurringMeeting(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	meeting := func(id string, day int) M {
		start := time.Date(2026, 9, day, 14, 0, 0, 0, loc)
		return M{"id": id, "title": "Обсуждение архитектуры проекта", "starts_at": start, "ends_at": start.Add(time.Hour), "status": "CONFIRMED", "mts_link_keys": []string{"id:series"}}
	}
	candidates := []M{meeting("old", 21), meeting("previous", 25), meeting("current", 28)}
	event := M{"occurred_at": time.Date(2026, 9, 28, 14, 27, 0, 0, loc), "subject": "Re: Резюме встречи группы от 21.09: Обсуждение архитектуры проекта", "body": "Резюме встречи группы от 28.09:\nОбсудили архитектуру.\n\nРезюме встречи группы от 21.09: старый текст"}
	result := M{"title": "Обсуждение архитектуры проекта", "mts_link_keys": []string{"id:series"}}
	if got := emailCalendar(event, result, candidates, loc); got == nil || got["id"] != "current" {
		t.Fatalf("current in-progress meeting not selected: %v", got)
	}
	event["body"] = "Резюме встречи группы от 21.09:\nПозднее письмо о прошлой встрече."
	if got := emailCalendar(event, result, candidates, loc); got == nil || got["id"] != "old" {
		t.Fatalf("explicit prior date was ignored: %v", got)
	}
	event["body"] = "Обсудили архитектуру без явной даты."
	if got := emailCalendar(event, result, candidates, loc); got != nil {
		t.Fatalf("ambiguous in-progress series was linked: %v", got)
	}
	event["body"] = "Резюме встречи группы от 28.09:\nОбсудили архитектуру."
	result["mts_link_keys"] = []string{"id:other"}
	if got := emailCalendar(event, result, candidates, loc); got != nil {
		t.Fatalf("different meeting link was accepted: %v", got)
	}
	result["mts_link_keys"] = []string{"id:series"}
	candidates = append(candidates, meeting("duplicate", 28))
	if got := emailCalendar(event, result, candidates, loc); got != nil {
		t.Fatalf("duplicate calendar occurrences were linked: %v", got)
	}
}
