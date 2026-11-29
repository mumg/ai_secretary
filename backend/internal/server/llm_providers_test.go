package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompatibleModelProviders(t *testing.T) {
	for _, provider := range []string{"lmstudio", "openai_compatible", "vllm", "llama_cpp_external"} {
		t.Run(provider, func(t *testing.T) {
			s := testServer(t)
			model := "sample/text-instruct"
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" {
					t.Error("unexpected API key")
				}
				if r.URL.Path == "/v1/models" {
					writeJSON(w, 200, M{"data": []M{{"id": model}}})
					return
				}
				if r.URL.Path != "/v1/chat/completions" {
					t.Errorf("wrong endpoint %s", r.URL.Path)
					w.WriteHeader(404)
					return
				}
				var body M
				if json.NewDecoder(r.Body).Decode(&body) != nil {
					t.Error("invalid request")
					w.WriteHeader(400)
					return
				}
				if body["model"] != model || body["options"] != nil || body["think"] != nil {
					t.Error("wrong model or provider-specific parameters")
				}
				if boolean(body, "stream") {
					w.Header().Set("Content-Type", "text/event-stream")
					if obj(body, "response_format")["type"] == "json_schema" {
						fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"{\\\"reference_ids\\\":[\\\"E1\\\"]}\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
						return
					}
					fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Sample answer\"}}]}\n\ndata: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
					return
				}
				if obj(body, "response_format")["type"] != "json_schema" {
					t.Error("missing structured output")
				}
				writeJSON(w, 200, M{"choices": []M{{"message": M{"content": `{"reference_ids":["E1"]}`}, "finish_reason": "stop"}}})
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": provider, "base_url": upstream.URL + "/v1/", "model": model}}}, 200)
			list := call(t, s, "POST", "/api/v1/admin/llm/models", M{"provider": provider, "base_url": upstream.URL}, 200).(map[string]any)
			if len(list["models"].([]any)) != 1 {
				t.Fatal("model discovery failed")
			}
			_, err := s.job(context.Background(), func(q *request) bool {
				if !boolean(obj(q.configurationWidgets(), "llm"), "configured") {
					t.Error("optional key incorrectly required")
				}
				if q.llmStatus()["status"] != "OK" {
					t.Error("provider health probe failed")
				}
				result := must(q.llm("Select sources", M{"text": "Sample"}, "RelevantReferenceSelection", nil))
				if len(stringsArray(result["reference_ids"])) != 1 {
					t.Error("structured result missing")
				}
				var output string
				result = must(q.llm("Answer", M{"query": "Sample"}, "", func(part string) { output += part }))
				if output != "Sample answer" || result["answer"] != "Sample answer" {
					t.Error("streaming failed")
				}
				return true
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestModelCredentialsStayWithConnection(t *testing.T) {
	s := testServer(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, M{"data": []M{{"id": "sample"}}}) }))
	defer upstream.Close()
	settings := func(provider, base, key string) {
		call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": provider, "base_url": base, "model": "sample"}}, "llm_api_key": key}, 200)
	}
	settings("openai", upstream.URL, "sample-secret")
	settings("openai", upstream.URL+"/v1/", "")
	ragJob(t, s, func(q *request) {
		if str(q.llmConfig(), "api_key") != "sample-secret" {
			t.Error("same endpoint lost key")
		}
	})
	settings("lmstudio", upstream.URL+"/v1", "")
	ragJob(t, s, func(q *request) {
		if str(q.llmConfig(), "api_key") != "" {
			t.Error("key moved to another provider")
		}
	})
	settings("lmstudio", upstream.URL, "local-test-key")
	ragJob(t, s, func(q *request) {
		if str(q.llmConfig(), "api_key") != "local-test-key" {
			t.Error("optional key not saved")
		}
	})
	settings("lmstudio", upstream.URL+"/another/v1", "")
	ragJob(t, s, func(q *request) {
		if str(q.llmConfig(), "api_key") != "" {
			t.Error("key moved to another endpoint")
		}
	})
}
