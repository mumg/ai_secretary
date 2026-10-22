package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPluginLLMRequiresPermissionAndUsesConfiguredModel(t *testing.T) {
	s := testServer(t)
	var system, input string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Messages []struct {
				Role, Content string
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Messages) != 2 {
			t.Errorf("invalid model request: %v", err)
			return
		}
		system = payload.Messages[0].Content
		input = payload.Messages[1].Content
		writeJSON(w, 200, M{"message": M{"content": "Фиктивный вывод"}})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": upstream.URL}}}, 200)
	allowed := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "analysis_plugin", "label": "Fictional analysis source", "permissions": []string{pluginLLMAnalyze},
	}, 201).(map[string]any)
	denied := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "other_plugin", "label": "Other fictional source", "permissions": []string{pluginTaskWrite},
	}, 201).(map[string]any)
	body := M{"system": "Проверь условие", "input": "Вымышленный текст", "subject": "Пример", "request_type": "review"}
	signedPluginPathCall(t, s, "other_plugin", str(denied, "secret"), "llm_denied_nonce_0001", "llm:analyze", body, 403)
	result := signedPluginPathCall(t, s, "analysis_plugin", str(allowed, "secret"), "llm_allowed_nonce_0001", "llm:analyze", body, 200)
	if result["answer"] != "Фиктивный вывод" || !strings.HasPrefix(system, "Проверь условие") || !strings.Contains(system, "Обязательный язык ответа: русский (ru)") ||
		!strings.Contains(input, "Вымышленный текст") || !strings.Contains(input, "Пример") {
		t.Fatalf("plugin prompt or result was changed: %v, %q, %q", result, system, input)
	}
	signedPluginPathCall(t, s, "analysis_plugin", str(allowed, "secret"), "llm_invalid_nonce_0001",
		"llm:analyze", M{"input": "text", "request_type": "INVALID"}, 422)
}
