package server

import (
	"net/http/httptest"
	"testing"

	"github.com/mumg/ai_secretary/backend/internal/config"
)

func TestWebAssetsRevalidateCachedInterface(t *testing.T) {
	s := New(nil, config.Config{WebDir: "../../../platforms/web/public"}, "test")
	for _, path := range []string{"/app/assets/app.js?v=status-controls-2", "/app/assets/app.css", "/admin/assets/admin.js"} {
		first := httptest.NewRecorder()
		s.ServeHTTP(first, httptest.NewRequest("GET", path, nil))
		if first.Code != 200 || first.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: assets must require revalidation: %d %v", path, first.Code, first.Header())
		}
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("If-Modified-Since", first.Header().Get("Last-Modified"))
		cached := httptest.NewRecorder()
		s.ServeHTTP(cached, r)
		if cached.Code != 304 || cached.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: cached responses must still require revalidation: %d %v", path, cached.Code, cached.Header())
		}
	}
}
