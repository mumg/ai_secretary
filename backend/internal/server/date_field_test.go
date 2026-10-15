package server

import (
	"strings"
	"testing"
	"time"
)

// Отказ валидации должен называть само значение: без него сообщение
// «occurred_at must be an RFC3339 timestamp» из журнала плагина МТС Линк
// не позволяло понять, какое именно время пришло из источника.
func TestDateFieldReportsOffendingValue(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  string
	}{
		{"год за пределами RFC3339", "+057758-08-28T21:20:00.000Z", "+057758"},
		{"не-время", "завтра", "завтра"},
		{"число", int64(1760520000000), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var caught apiError
			func() {
				defer func() { caught, _ = recover().(apiError) }()
				dateField(M{"occurred_at": tc.value}, "occurred_at", true)
			}()
			if caught.Status != 422 {
				t.Fatalf("expected 422, got %d (%s)", caught.Status, caught.Detail)
			}
			if !strings.HasPrefix(caught.Detail, "occurred_at must be an RFC3339 timestamp") {
				t.Fatalf("message prefix changed: %s", caught.Detail)
			}
			if tc.want != "" && !strings.Contains(caught.Detail, tc.want) {
				t.Fatalf("message does not name the offending value %q: %s", tc.want, caught.Detail)
			}
		})
	}
}

func TestDateFieldAcceptsValidTimestamps(t *testing.T) {
	for _, value := range []any{
		"2026-10-15T20:42:24Z",
		"2026-10-15T20:42:24.123456789Z",
		"2026-10-15T20:42:24+05:30",
		time.Now().UTC(),
	} {
		func() {
			defer func() {
				if caught := recover(); caught != nil {
					t.Fatalf("valid timestamp %v rejected: %v", value, caught)
				}
			}()
			dateField(M{"occurred_at": value}, "occurred_at", true)
		}()
	}
}
