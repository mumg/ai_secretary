package server

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mumg/ai_secretary/backend/internal/config"
)

func TestBuiltInHelpIsServedFromAppAndAdmin(t *testing.T) {
	s := New(nil, config.Config{WebDir: "../../../platforms/web/public"}, "test")
	for _, path := range []string{"/app/help", "/admin/help"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), "help.js") {
			t.Fatalf("%s: help page unavailable (%d)", path, w.Code)
		}
	}
	for _, path := range []string{"/app/assets/user-guide.ru.md", "/app/assets/user-guide.en.md", "/app/assets/user-guide.zh.md", "/app/assets/changelog.md"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || len(w.Body.Bytes()) < 1000 {
			t.Fatalf("%s: guide unavailable (%d)", path, w.Code)
		}
	}
}
