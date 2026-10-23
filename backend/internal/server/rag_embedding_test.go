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

func TestEmbeddingCallsAppearInLLMHistory(t *testing.T) {
	s := testServer(t)
	started := make(chan struct{})
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	var failRequest atomic.Bool
	const profile = "google/embeddinggemma-2:synthetic:768:search-v1:chunk-1800-200"
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/status" {
			writeJSON(w, 200, M{"ready": true, "profile": "google/embeddinggemma-2:synthetic:768"})
			return
		}
		if failRequest.Load() {
			writeJSON(w, 503, M{"error": "synthetic failure"})
			return
		}
		select {
		case <-started:
		default:
			close(started)
		}
		<-release
		vector := make([]float32, ragDimensions)
		vector[0] = 1
		writeJSON(w, 200, M{"profile": "google/embeddinggemma-2:synthetic:768", "data": []M{{"index": 0, "embedding": vector}}, "usage": M{"prompt_tokens": float64(123)}})
	}))
	defer remote.Close()
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("synthetic-embedding-key"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RAG_EMBEDDING_KEY_FILE", key)
	t.Setenv("RAG_EMBEDDING_URL", remote.URL+"/v1/embeddings")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", remote.URL)
	embed := func() error {
		var embedErr error
		_, jobErr := s.job(context.Background(), func(q *request) bool {
			ctx := withEmbeddingTrace(q.ragContext(), "embedding_search", "Synthetic query")
			_, embedErr = ragEmbedProfile(ctx, []string{"synthetic text"}, true, profile)
			return false
		})
		if embedErr != nil {
			return embedErr
		}
		return jobErr
	}
	finished := make(chan error, 1)
	go func() { finished <- embed() }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("embedding request did not start")
	}
	status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	row := status["llm_recent"].([]any)[0].(map[string]any)
	if row["outcome"] != "pending" || row["phase"] != "running" || row["model"] != "google/embeddinggemma-2" ||
		row["request_type"] != "embedding_search" || row["subject"] != "Synthetic query" || row["input_bytes"].(float64) <= 0 {
		t.Fatalf("active embedding request missing from LLM history: %v", row)
	}
	close(release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	status = call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	row = status["llm_recent"].([]any)[0].(map[string]any)
	if row["input_tokens"] != float64(123) || row["output_tokens"] != float64(0) || row["input_tokens_estimated"] != false || row["output_tokens_estimated"] != false {
		t.Fatal("embedding tokens missing", row)
	}
	if row["outcome"] != "success" || row["duration_ms"].(float64) <= 0 || row["output_bytes"].(float64) <= 0 {
		t.Fatalf("completed embedding request metadata missing: %v", row)
	}
	metric := s.Pool.QueryRow(context.Background(), `SELECT attempts,input_bytes,output_bytes FROM llm_metrics
 WHERE provider='llama.cpp' AND model='google/embeddinggemma-2' AND request_type='embedding_search' AND outcome='success'`)
	var attempts, inputBytes, outputBytes int
	if err := metric.Scan(&attempts, &inputBytes, &outputBytes); err != nil || attempts != 1 || inputBytes <= 0 || outputBytes <= 0 {
		t.Fatalf("embedding metrics missing: %d %d %d, %v", attempts, inputBytes, outputBytes, err)
	}
	failRequest.Store(true)
	if err := embed(); err == nil {
		t.Fatal("expected embedding HTTP failure")
	}
	status = call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	row = status["llm_recent"].([]any)[0].(map[string]any)
	if row["input_tokens"] != nil || row["output_tokens"] != nil {
		t.Fatal("HTTP failure was counted as known usage", row)
	}
	if row["outcome"] != "http_error" {
		t.Fatalf("failed embedding request outcome missing: %v", row)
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
		if mode.Load() == 3 {
			writeJSON(w, 200, M{"ready": false, "state": "missing"})
			return
		}
		if mode.Load() == 4 {
			writeJSON(w, 200, M{"ready": false, "state": "idle"})
			return
		}
		if mode.Load() == 5 {
			writeJSON(w, 200, M{"ready": false, "state": "disabled"})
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
	}{{0, "OK"}, {1, "BUSY"}, {2, "ERROR"}, {3, "ERROR"}, {4, "OK"}, {5, "DISABLED"}} {
		mode.Store(tc.mode)
		component := embeddingComponent(context.Background())
		if component["status"] != tc.status || component["model"] != "google/embeddinggemma-2" {
			t.Fatal(component)
		}
		if tc.mode == 3 && (component["configuration_error"] != "embedding_model_missing" || component["message"] != embeddingMissingMessage) {
			t.Fatal("missing model was not reported as a configuration error", component)
		}
		if len(component["metric_definitions"].([]sourceMetricDefinition)) != 5 {
			t.Fatal("embedding model metrics missing")
		}
		if tc.mode == 0 && (num(obj(component, "metrics"), "dimensions") != 768 || num(obj(component, "metrics"), "active_requests") != 2) {
			t.Fatal("embedding metrics lost")
		}
	}
}
