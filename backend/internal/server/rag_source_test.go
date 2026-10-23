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

func TestExternalEmbeddingSelectionCredentialsAndReindex(t *testing.T) {
	s := testServer(t)
	var disabled atomic.Bool
	var localCalls, externalCalls atomic.Int64
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-local-secret" {
			t.Error("invalid local credential")
		}
		if r.URL.Path == "/disable" {
			disabled.Store(true)
		}
		if r.URL.Path == "/enable" {
			disabled.Store(false)
		}
		if r.URL.Path == "/v1/embeddings" {
			localCalls.Add(1)
		}
		writeJSON(w, 200, M{"managed": true, "ready": false, "state": "idle", "profile": "google/embeddinggemma-2:synthetic:768"})
	}))
	defer local.Close()
	keyFile := filepath.Join(t.TempDir(), "service-key")
	if err := os.WriteFile(keyFile, []byte("synthetic-local-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", local.URL)
	t.Setenv("RAG_EMBEDDING_URL", local.URL+"/v1/embeddings")
	t.Setenv("RAG_EMBEDDING_KEY_FILE", keyFile)
	var expectedKey atomic.Value
	expectedKey.Store("Bearer synthetic-external-secret")
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		externalCalls.Add(1)
		if r.Header.Get("Authorization") != expectedKey.Load() {
			t.Errorf("external API acquired incorrect credential")
		}
		var body M
		if json.NewDecoder(r.Body).Decode(&body) != nil || str(body, "model") != "sample-gemma" || body["priority"] != nil {
			t.Error("incorrect external embedding payload")
		}
		rows := []M{}
		for i := range body["input"].([]any) {
			v := make([]float32, 768)
			v[0] = 1
			rows = append(rows, M{"index": i, "embedding": v})
		}
		writeJSON(w, 200, M{"data": rows})
	}))
	defer external.Close()
	cfg := M{"source": "external", "url": external.URL + "/v1/embeddings", "model": "sample-gemma", "revision": "1"}
	write := func(key string) M {
		return call(t, s, "PUT", "/api/v1/rag/embedding", M{"settings": cfg, "embedding_api_key": key}, 200).(map[string]any)
	}
	state := write("synthetic-external-secret")
	if !disabled.Load() || !boolean(state, "api_key_configured") || boolean(state, "managed") {
		t.Fatal("external source did not disable builtin engine")
	}
	settings := call(t, s, "GET", "/api/v1/admin/settings", nil, 200).(map[string]any)
	if strings.Contains(string(must(json.Marshal(settings))), "synthetic-external-secret") || obj(settings, "settings")["embedding_api_key_encrypted"] != nil {
		t.Fatal("embedding credential exposed by settings")
	}
	// Saving another settings section must retain the independent embedding key.
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{}}, 200)
	call(t, s, "POST", "/api/v1/rag/embedding/test", M{}, 200)
	ragJob(t, s, func(q *request) {
		q.ragPutDocument("file", "external-sample", "", "", "Synthetic manual", "Neutral network instruction", M{})
	})
	if !s.processRAG(context.Background()) {
		t.Fatal("external indexer did not run")
	}
	var before string
	ragJob(t, s, func(q *request) {
		row := q.one("SELECT state,profile FROM rag_documents WHERE origin_id='external-sample'")
		before = str(row, "profile")
		if str(row, "state") != "READY" {
			t.Fatal(row)
		}
	})
	cfg["revision"] = "2"
	write("")
	if !s.processRAG(context.Background()) {
		t.Fatal("revision change did not trigger indexing")
	}
	ragJob(t, s, func(q *request) {
		row := q.one("SELECT state,profile FROM rag_documents WHERE origin_id='external-sample'")
		if str(row, "state") != "READY" || str(row, "profile") == before {
			t.Fatal("model profiles mixed")
		}
	})
	if localCalls.Load() != 0 || externalCalls.Load() < 3 {
		t.Fatal("wrong embedding source used")
	}
	// Changing endpoint clears the external key and never inherits the local key.
	expectedKey.Store("")
	cfg["url"] = external.URL + "/other/embeddings"
	write("")
	call(t, s, "POST", "/api/v1/rag/embedding/test", M{}, 200)
	call(t, s, "POST", "/api/v1/rag/embedding/update", M{}, 422)
	cfg["source"] = "builtin"
	write("")
	if disabled.Load() {
		t.Fatal("builtin model was not re-enabled")
	}
}

func TestExternalEmbeddingWorksWithoutBundledService(t *testing.T) {
	s := testServer(t)
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "http://127.0.0.1:1")
	t.Setenv("RAG_EMBEDDING_KEY_FILE", filepath.Join(t.TempDir(), "missing"))
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected service credential")
		}
		v := make([]float32, 768)
		v[0] = 1
		writeJSON(w, 200, M{"data": []M{{"index": 0, "embedding": v}}})
	}))
	defer remote.Close()
	call(t, s, "PUT", "/api/v1/rag/embedding", M{"settings": M{"source": "external", "url": remote.URL, "model": "sample", "revision": ""}}, 200)
	call(t, s, "POST", "/api/v1/rag/embedding/test", M{}, 200)
}

func TestEmbeddingVariantActivationSelectsBuiltinSource(t *testing.T) {
	s := testServer(t)
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-local-secret" {
			t.Error("invalid local credential")
		}
		state := "missing"
		if r.URL.Path == "/models/embeddinggemma-2-q8-0/activate" {
			state = "ready"
		}
		writeJSON(w, 200, M{"managed": true, "state": state, "ready": state == "ready",
			"selected_model": "embeddinggemma-2-q8-0", "models": []M{{"id": "embeddinggemma-2-bf16", "installed": false}, {"id": "embeddinggemma-2-q8-0", "installed": true}}})
	}))
	defer local.Close()
	keyFile := filepath.Join(t.TempDir(), "service-key")
	if err := os.WriteFile(keyFile, []byte("synthetic-local-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", local.URL)
	t.Setenv("RAG_EMBEDDING_URL", local.URL+"/v1/embeddings")
	t.Setenv("RAG_EMBEDDING_KEY_FILE", keyFile)
	missing := call(t, s, "GET", "/api/v1/rag/embedding", nil, 200).(map[string]any)
	if missing["configuration_error"] != "embedding_model_missing" {
		t.Fatal("missing builtin model has no configuration error", missing)
	}
	call(t, s, "PUT", "/api/v1/rag/embedding", M{"settings": M{"source": "external", "url": "https://embedding.example.test/v1/embeddings", "model": "synthetic", "revision": "1"}}, 200)
	external := call(t, s, "GET", "/api/v1/rag/embedding", nil, 200).(map[string]any)
	if external["configuration_error"] != nil {
		t.Fatal("unused builtin model invalidated external embedding configuration")
	}
	call(t, s, "POST", "/api/v1/rag/embedding/models/embeddinggemma-2-q8-0/activate", M{}, 200)
	state := call(t, s, "GET", "/api/v1/rag/embedding", nil, 200).(map[string]any)
	if str(M(state), "source") != "builtin" || str(obj(M(state), "local"), "selected_model") != "embeddinggemma-2-q8-0" {
		t.Fatal("activated embedding model was not selected as builtin source")
	}
}
