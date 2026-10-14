package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRAGManagedModelSwitchReindexesWithoutMixingVectors(t *testing.T) {
	s := testServer(t)
	ragJob(t, s, func(q *request) {
		if !ragVectorAvailable(q) {
			t.Skip("pgvector required")
		}
	})
	var revision atomic.Int64
	revision.Store(1)
	var switchDuringRequest atomic.Bool
	profile := func() string {
		if revision.Load() == 1 {
			return "google/embeddinggemma-2:old:768"
		}
		return "google/embeddinggemma-2:new:768"
	}
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-embedding-key" {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path == "/status" {
			writeJSON(w, 200, M{"ready": true, "profile": profile()})
			return
		}
		var body struct {
			Input []string `json:"input"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			w.WriteHeader(400)
			return
		}
		if switchDuringRequest.Swap(false) {
			revision.Store(2)
		}
		rows := []M{}
		for i := range body.Input {
			v := make([]float32, 768)
			v[0] = 1
			rows = append(rows, M{"index": i, "embedding": v})
		}
		writeJSON(w, 200, M{"profile": profile(), "data": rows})
	}))
	defer remote.Close()
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("test-embedding-key"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RAG_EMBEDDING_KEY_FILE", key)
	t.Setenv("RAG_EMBEDDING_URL", remote.URL+"/v1/embeddings")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", remote.URL)
	call(t, s, "PUT", "/api/v1/external-task-sources/model_sample", M{"label": "Sample source"}, 200)
	ragJob(t, s, func(q *request) {
		q.ragPutDocument("thread", "sample", "model_sample", "", "Sample", "A neutral archived instruction", M{})
	})
	if !s.processRAG(context.Background()) {
		t.Fatal("not indexed")
	}
	search := func() M {
		return call(t, s, "POST", "/api/v1/rag/search", M{"query": "unrelated query"}, 200).(map[string]any)
	}
	if len(search()["items"].([]any)) != 1 {
		t.Fatal("old model retrieval missing")
	}
	switchDuringRequest.Store(true)
	if _, err := ragEmbed(context.Background(), []string{"test"}, true); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("model race not rejected: %v", err)
	}
	if len(search()["items"].([]any)) != 0 {
		t.Fatal("old vectors used with new query model")
	}
	if !s.processRAG(context.Background()) {
		t.Fatal("model change did not schedule indexing")
	}
	if len(search()["items"].([]any)) != 1 {
		t.Fatal("new index not searchable")
	}
}
