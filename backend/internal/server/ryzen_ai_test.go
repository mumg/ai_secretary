package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestRyzenAIManagedConnectionUsesPrivateRuntimeAndStructuredStream(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"context_length": 8192}}}, 200)
	downloads := 0
	chats := 0
	runtime := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-npu-key" {
			t.Error("private NPU credential missing")
		}
		switch r.URL.Path {
		case "/npu/status", "/npu/check":
			writeJSON(w, 200, M{"managed": true, "compatible": true, "models": []M{{"id": "qwen3-it:4b", "installed": true}}})
		case "/npu/download/qwen3-it:4b":
			downloads++
			writeJSON(w, 202, M{"managed": true})
		case "/npu/activate/qwen3-it:4b", "/npu/deactivate/qwen3-it:4b":
			writeJSON(w, 200, M{"managed": true})
		case "/npu/v1/models":
			writeJSON(w, 200, M{"data": []M{{"id": "qwen3-it:4b"}}})
		case "/npu/v1/chat/completions":
			chats++
			var payload M
			check(json.NewDecoder(r.Body).Decode(&payload))
			if payload["stream"] != true || obj(payload, "response_format")["type"] != "json_schema" || num(payload, "local_context_length") != 8192 {
				t.Error("NPU request lost stream, schema or context", payload)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": "{\"reference_ids\":[]}"}}}}))
		default:
			w.WriteHeader(404)
		}
	}))
	defer runtime.Close()
	key := filepath.Join(t.TempDir(), "key")
	check(os.WriteFile(key, []byte("synthetic-npu-key"), 0600))
	t.Setenv("LOCAL_LLM_URL", runtime.URL)
	t.Setenv("RAG_EMBEDDING_KEY_FILE", key)
	call(t, s, "GET", "/api/v1/admin/llm/ryzen-ai", nil, 200)
	call(t, s, "POST", "/api/v1/admin/llm/ryzen-ai/check", M{}, 200)
	call(t, s, "POST", "/api/v1/admin/llm/models", M{"provider": "fastflowlm", "base_url": "https://untrusted.example.test"}, 200)
	if downloads != 0 {
		t.Fatal("NPU discovery downloaded weights")
	}
	call(t, s, "POST", "/api/v1/admin/llm/ryzen-ai/qwen3-it:4b/download", M{}, 202)
	call(t, s, "POST", "/api/v1/admin/llm/ryzen-ai/qwen3-it:4b/activate", M{}, 200)
	call(t, s, "POST", "/api/v1/admin/llm/ryzen-ai/qwen3-it:4b/activate", M{}, 200)
	policyJob(t, s, func(q *request) {
		rows := q.rows("SELECT * FROM llm_connections WHERE provider='fastflowlm'")
		if len(rows) != 1 {
			t.Fatal("duplicate NPU connection")
		}
		cfg := localLLMConfig(M{"provider": "fastflowlm", "base_url": "https://untrusted.example.test", "model": "qwen3-it:4b", "context_length": 8192, "temperature": 0.1, "request_timeout_seconds": 30})
		if cfg["base_url"] != runtime.URL+"/npu" || boolean(llmPublicConnection(rows[0]), "api_key_configured") {
			t.Fatal("NPU acquired an external URL or exposed its private key")
		}
		_, err := q.attemptLLM(AnalysisRequest{Purpose: "archive_reference_selection", Prompt: "Synthetic selection", Input: M{}, Schema: "RelevantReferenceSelection"}, cfg, 1024)
		if err != nil {
			t.Error(err)
		}
	})
	if downloads != 1 || chats != 1 {
		t.Fatal("NPU operations were not forwarded", downloads, chats)
	}
}
