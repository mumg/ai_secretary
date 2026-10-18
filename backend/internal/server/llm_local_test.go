package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestSupportedLocalModelsMatchCatalog(t *testing.T) {
	data, err := os.ReadFile("../../../embedding-service/llm-models.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Models []struct {
			ID string `json:"id"`
		} `json:"models"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		t.Fatal(err)
	}
	for _, model := range catalog.Models {
		if !supportedLocalModel(model.ID) {
			t.Fatalf("catalog model %q is not accepted by the server", model.ID)
		}
	}
	if supportedLocalModel("unknown") {
		t.Fatal("unknown model accepted")
	}
}

func TestBuiltinLLMUsesPrivateEndpointAndManualInstallation(t *testing.T) {
	s := testServer(t)
	var downloads atomic.Int64
	runtime := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-runtime-key" {
			t.Error("incorrect runtime credential")
		}
		switch r.URL.Path {
		case "/v1/models":
			writeJSON(w, 200, M{"data": []M{{"id": "qwen3-4b-q4-k-m"}}})
		case "/llm/status":
			writeJSON(w, 200, M{"managed": true, "models": []M{{"id": "qwen3-4b-q4-k-m", "installed": false}}})
		case "/llm/download/qwen3-4b-q4-k-m":
			downloads.Add(1)
			writeJSON(w, 202, M{"managed": true})
		case "/llm/download/qwen3.5-4b-q4-k-m", "/llm/download/qwen3.5-9b-q4-k-m", "/llm/download/qwen3.5-27b-q4-k-m",
			"/llm/download/qwen3.6-27b-q4-k-m", "/llm/download/qwen3.6-35b-a3b-ud-q4-k-m", "/llm/download/qwen3.8-27b-ud-q4-k-m":
			downloads.Add(1)
			writeJSON(w, 202, M{"managed": true})
		case "/llm/activate/qwen3-4b-q4-k-m":
			writeJSON(w, 200, M{"managed": true, "loaded_model": "qwen3-4b-q4-k-m", "models": []M{{"id": "qwen3-4b-q4-k-m", "label": "Qwen3 4B", "installed": true}}})
		default:
			w.WriteHeader(404)
		}
	}))
	defer runtime.Close()
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("synthetic-runtime-key"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCAL_LLM_URL", runtime.URL)
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", runtime.URL)
	t.Setenv("RAG_EMBEDDING_KEY_FILE", key)
	row := call(t, s, "POST", "/api/v1/admin/llm/connections", M{"label": "Synthetic Qwen", "provider": "llama_cpp", "base_url": "https://untrusted.example.test", "model": "qwen3-4b-q4-k-m", "api_key": "must-not-be-used", "enabled": true, "settings": M{}}, 201).(map[string]any)
	if row["base_url"] != runtime.URL || boolean(row, "api_key_configured") {
		t.Fatal("builtin source acquired external endpoint or credential")
	}
	call(t, s, "POST", "/api/v1/admin/llm/models", M{"provider": "llama_cpp", "base_url": "https://untrusted.example.test", "api_key": "must-not-be-used"}, 200)
	call(t, s, "GET", "/api/v1/admin/llm/local-models", nil, 200)
	if downloads.Load() != 0 {
		t.Fatal("status/discovery initiated download")
	}
	call(t, s, "POST", "/api/v1/admin/llm/local-models/qwen3-4b-q4-k-m/download", M{}, 202)
	if downloads.Load() != 1 {
		t.Fatal("manual download did not start")
	}
	for _, id := range []string{"qwen3.5-4b-q4-k-m", "qwen3.5-9b-q4-k-m", "qwen3.5-27b-q4-k-m",
		"qwen3.6-27b-q4-k-m", "qwen3.6-35b-a3b-ud-q4-k-m", "qwen3.8-27b-ud-q4-k-m"} {
		call(t, s, "POST", "/api/v1/admin/llm/local-models/"+id+"/download", M{}, 202)
	}
	if downloads.Load() != 7 {
		t.Fatal("new Qwen downloads did not reach the managed runtime")
	}
	call(t, s, "POST", "/api/v1/admin/llm/local-models/unknown/download", M{}, 422)
	call(t, s, "POST", "/api/v1/admin/llm/local-models/qwen3-4b-q4-k-m/activate", M{}, 200)
	connected := call(t, s, "GET", "/api/v1/admin/llm/connections", nil, 200).(map[string]any)
	items := connected["items"].([]any)
	if len(items) != 1 || boolean(M(items[0].(map[string]any)), "is_selected_default") {
		t.Fatal("activation created a duplicate or selected a default model")
	}
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "llama_cpp", "base_url": "https://untrusted.example.test", "model": "qwen3-4b-q4-k-m"}}}, 200)
}

func TestLegacyModelDefaultsRemainExplicitUntilUserSwitches(t *testing.T) {
	s := testServer(t)
	t.Setenv("LOCAL_LLM_URL", "http://127.0.0.1:18090")
	ragJob(t, s, func(q *request) {
		if str(obj(q.settings(), "llm"), "provider") != "llama_cpp" {
			t.Fatal("fresh installation does not default to bundled engine")
		}
		q.exec(`INSERT INTO system_settings(id,payload) VALUES(1,'{"legacy_local_llm_defaults":true,"llm":{"model":"qwen3:4b"}}')`)
		cfg := obj(q.settings(), "llm")
		if str(cfg, "provider") != "ollama" || str(cfg, "model") != "qwen3:4b" || cfg["base_url"] != s.Config.LLMURL {
			t.Fatal("existing source silently changed")
		}
	})
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{}}, 200)
	ragJob(t, s, func(q *request) {
		if str(obj(q.settings(), "llm"), "provider") != "ollama" {
			t.Fatal("unrelated save changed existing source")
		}
	})
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "llama_cpp", "base_url": "http://127.0.0.1", "model": "qwen3-4b-q4-k-m"}}}, 200)
	ragJob(t, s, func(q *request) {
		if str(obj(q.settings(), "llm"), "provider") != "llama_cpp" {
			t.Fatal("explicit switch not retained")
		}
	})
}
