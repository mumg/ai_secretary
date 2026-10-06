package server

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/mumg/ai_secretary/backend/internal/config"
)

func TestVersionRoutesReturnOnlyInstalledVersion(t *testing.T) {
	s := New(nil, config.Config{}, "1.2.3")
	for _, method := range []string{"GET", "POST"} {
		path := "/api/v1/system/version"
		if method == "POST" {
			path += "/check"
		}
		response := httptest.NewRecorder()
		s.ServeHTTP(response, httptest.NewRequest(method, path, nil))
		if response.Code != 200 {
			t.Fatalf("%s %s: HTTP %d", method, path, response.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body) != 1 || body["current_version"] != "1.2.3" {
			t.Fatalf("%s %s: %v", method, path, body)
		}
	}
}
