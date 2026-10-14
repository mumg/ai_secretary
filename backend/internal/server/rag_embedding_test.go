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
	"time"
)

func TestRAGManagedLongDocumentAndPerInputDeadline(t *testing.T) {
	s := testServer(t)
	const serviceProfile = "google/embeddinggemma-2:synthetic:768"
	profile := serviceProfile + ":search-v1:chunk-1800-200"
	var calls atomic.Int64
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-embedding-key" {
			t.Error("private key missing")
			w.WriteHeader(401)
			return
		}
		if r.URL.Path == "/status" {
			writeJSON(w, 200, M{"ready": true, "profile": serviceProfile})
			return
		}
		var body struct {
			Input    []string `json:"input"`
			Priority string   `json:"priority"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("invalid embedding request")
			return
		}
		if body.Priority != "background" && body.Priority != "interactive" {
			t.Error("request priority missing")
		}
		calls.Add(1)
		// Emulate sequential CPU inference. The complete logical batch takes
		// longer than one request's budget, but each sequence fits that budget.
		select {
		case <-time.After(time.Duration(len(body.Input)) * 100 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		data := []M{}
		for i := range body.Input {
			v := make([]float32, ragDimensions)
			v[0] = 1
			data = append(data, M{"index": i, "embedding": v})
		}
		writeJSON(w, 200, M{"profile": serviceProfile, "data": data})
	}))
	defer remote.Close()
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("synthetic-embedding-key"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RAG_EMBEDDING_KEY_FILE", key)
	t.Setenv("RAG_EMBEDDING_URL", remote.URL+"/v1/embeddings")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", remote.URL)
	inputs := strings.Split(strings.Repeat("synthetic text|", 8), "|")[:8]
	started := time.Now()
	vectors, err := ragEmbedProfileTimeout(context.Background(), inputs, false, profile, 400*time.Millisecond)
	if err != nil || len(vectors) != len(inputs) || time.Since(started) < 400*time.Millisecond {
		t.Fatalf("sequential batch did not survive one input's deadline: %v", err)
	}
	ragJob(t, s, func(q *request) {
		text := strings.Repeat("Настройте защищённый доступ к внутренней сети. Проверьте сертификат, подключение и права пользователя. ", 290)
		q.ragPutDocument("file", "synthetic-network-manual", "", "", "Synthetic network manual", text, M{})
	})
	if !s.processRAG(context.Background()) {
		t.Fatal("indexer did not run")
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT state,error FROM rag_documents WHERE origin_id='synthetic-network-manual'")
		chunks := q.one("SELECT count(*) AS total,count(*) FILTER(WHERE embedding IS NOT NULL AND profile=$1) AS embedded FROM rag_chunks", profile)
		if str(doc, "state") != "READY" || num(chunks, "total") <= 16 || num(chunks, "embedded") != num(chunks, "total") {
			t.Fatalf("long document incomplete: state=%s chunks=%v", str(doc, "state"), chunks)
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	before := calls.Load()
	if _, err := ragEmbedProfileTimeout(ctx, inputs, false, profile, 400*time.Millisecond); err == nil || calls.Load() != before {
		t.Fatal("cancelled batch issued inference requests")
	}
}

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

func TestEmbeddingModelHasIndependentDeclaredStatus(t *testing.T) {
	var mode atomic.Int64
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-embedding-key" {
			t.Error("private model key missing")
		}
		if mode.Load() == 1 {
			writeJSON(w, 200, M{"ready": false, "state": "starting"})
			return
		}
		if mode.Load() == 2 {
			w.WriteHeader(503)
			return
		}
		writeJSON(w, 200, M{"ready": true, "state": "ready", "active_requests": 2, "bytes": 1024 * 1024, "profile": "google/embeddinggemma-2:sample"})
	}))
	defer remote.Close()
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("synthetic-embedding-key"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RAG_EMBEDDING_KEY_FILE", key)
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", remote.URL)
	for _, tc := range []struct {
		mode   int64
		status string
	}{{0, "OK"}, {1, "BUSY"}, {2, "ERROR"}} {
		mode.Store(tc.mode)
		component := embeddingComponent(context.Background())
		if component["status"] != tc.status || component["model"] != "google/embeddinggemma-2" {
			t.Fatal(component)
		}
		if len(component["metric_definitions"].([]sourceMetricDefinition)) != 5 {
			t.Fatal("embedding model metrics missing")
		}
		if tc.mode == 0 && (num(obj(component, "metrics"), "dimensions") != 768 || num(obj(component, "metrics"), "active_requests") != 2) {
			t.Fatal("embedding metrics lost")
		}
	}
}
