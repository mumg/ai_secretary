package server

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestLLMModelsDiscovery(t *testing.T) {
	s := testServer(t)
	var receivedPath, receivedKey string
	status := 200
	response := M{"data": []M{{"id": "beta"}, {"id": "alpha"}, {"id": "beta"}, {"id": ""}}}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath, receivedKey = r.URL.Path, r.Header.Get("Authorization")
		writeJSON(w, status, response)
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL, "model": "saved"}}, "llm_api_key": "saved-test-key"}, 200)
	discover := func(body M, wantStatus int) M {
		return call(t, s, "POST", "/api/v1/admin/llm/models", body, wantStatus).(map[string]any)
	}
	body := M{"provider": "openai", "base_url": upstream.URL + "/v1/"}
	result := discover(body, 200)
	if receivedPath != "/v1/models" || receivedKey != "Bearer saved-test-key" || !reflect.DeepEqual(result["models"], []any{"alpha", "beta"}) {
		t.Fatal("saved endpoint discovery failed", receivedPath, result)
	}
	body["base_url"] = upstream.URL + "/different"
	discover(body, 200)
	if receivedKey != "" {
		t.Fatal("saved key leaked to edited endpoint")
	}
	body["api_key"] = "draft-test-key"
	discover(body, 200)
	if receivedKey != "Bearer draft-test-key" {
		t.Fatal("draft key ignored")
	}
	delete(body, "api_key")
	body["base_url"] = upstream.URL
	body["clear_api_key"] = true
	discover(body, 200)
	if receivedKey != "" {
		t.Fatal("cleared key used")
	}
	body["provider"] = "ollama"
	response = M{"models": []M{{"name": "small:latest"}, {"name": "large:latest"}}}
	result = discover(body, 200)
	if receivedPath != "/api/tags" || !reflect.DeepEqual(result["models"], []any{"large:latest", "small:latest"}) {
		t.Fatal(result, receivedPath)
	}
	response = M{"models": []any{}}
	result = discover(body, 200)
	if len(result["models"].([]any)) != 0 {
		t.Fatal(result)
	}
	response = M{"unexpected": "payload"}
	discover(body, 502)
	status = 401
	discover(body, 502)
	status = 302
	discover(body, 502)
	body["base_url"] = "file:///tmp/models"
	discover(body, 422)
	saved := call(t, s, "GET", "/api/v1/admin/settings", nil, 200).(map[string]any)
	if str(obj(obj(saved, "settings"), "llm"), "model") != "saved" {
		t.Fatal("discovery modified settings")
	}
}
