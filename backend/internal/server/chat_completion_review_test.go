package server

import (
	"testing"
	"time"
)

func TestToolCalendarDatesAreComputedWithoutModelArithmetic(t *testing.T) {
	location := must(time.LoadLocation("Europe/Moscow"))
	labels := toolCalendarDates(M{"slots": []M{{"start": "2026-10-30T12:30:00Z", "end": "2026-10-30T13:30:00Z"}}, "body": "2026-10-29", "external_id": "2026-10-28", "created_at": "2026-10-30T22:30:00Z"}, location, "ru")
	if len(labels) != 2 || labels[0]["date"] != "2026-10-30" || labels[0]["weekday"] != "пятница" || labels[1]["date"] != "2026-10-31" || labels[1]["weekday"] != "суббота" {
		t.Fatal("weekday, local date, deduplication or source preservation is wrong", labels)
	}
}
