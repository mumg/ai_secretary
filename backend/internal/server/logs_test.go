package server

import (
	"encoding/json"
	"net/http"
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

func TestAdminAndAILlamaLogsShareAuthenticatedSource(t *testing.T) {
	dataDir := t.TempDir()
	key := filepath.Join(dataDir, "key")
	if err := os.WriteFile(key, []byte("synthetic-key"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RAG_EMBEDDING_KEY_FILE", key)
	cursor := newID() + ":1"
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/logs" || r.Header.Get("Authorization") != "Bearer synthetic-key" || r.URL.Query().Get("after") != cursor {
			t.Error("incorrect log proxy request")
		}
		_ = json.NewEncoder(w).Encode(M{"items": []M{{"component": "llama", "msg": "llama.cpp: process_ready"}}, "next": cursor, "reset": false})
	}))
	defer service.Close()
	t.Setenv("LOCAL_LLM_URL", service.URL)
	s := New(nil, config.Config{DataDir: dataDir}, "test")
	response := httptest.NewRecorder()
	s.ServeHTTP(response, httptest.NewRequest("GET", "/api/v1/admin/logs?llama_after="+cursor, nil))
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	var body M
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if str(obj(body, "llama_logs"), "next") != cursor {
		t.Fatal(body)
	}
	q := &request{Context: httptest.NewRequest("GET", "/", nil).Context()}
	page := q.localModelMaintenance("diagnose", M{"action": "logs", "cursor": cursor}, "")
	if str(page, "next") != cursor {
		t.Fatal(page)
	}
	service.Close()
	response = httptest.NewRecorder()
	s.ServeHTTP(response, httptest.NewRequest("GET", "/api/v1/admin/logs", nil))
	if response.Code != 200 {
		t.Fatal("unavailable llama must not hide application logs")
	}
}
