package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/mumg/ai_secretary/backend/internal/config"
)

func TestAdminLogsExposeCompleteEntries(t *testing.T) {
	dataDir := t.TempDir()
	path := filepath.Join(dataDir, "logs", "application.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	lines := `{"time":"2026-10-06T10:00:00Z","level":"INFO","msg":"plugin sync completed","component":"plugin","plugin":"Jira","items":5,"email":"fictional@example.test"}` + "\n" +
		`{"time":"2026-10-06T10:00:01Z","level":"ERROR","msg":"fictional@example.test","component":"plugin"}` + "\n"
	if err := os.WriteFile(path, []byte(lines), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(nil, config.Config{DataDir: dataDir}, "test")
	response := httptest.NewRecorder()
	s.ServeHTTP(response, httptest.NewRequest("GET", "/api/v1/admin/logs", nil))
	if response.Code != 200 {
		t.Fatalf("logs: HTTP %d", response.Code)
	}
	var body struct {
		Items []map[string]any `json:"items"`
		Next  int64            `json:"next"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 2 || body.Items[0]["plugin"] != "Jira" || body.Next <= 0 {
		t.Fatalf("unexpected entries: %+v", body)
	}
	if body.Items[0]["fields"].(map[string]any)["email"] != "fictional@example.test" {
		t.Fatal("diagnostic field missing")
	}
}
