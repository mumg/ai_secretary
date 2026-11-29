package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

func openAICompatible(provider string) bool {
	switch provider {
	case "vllm", "llama_cpp_external", "openai", "lmstudio", "openai_compatible":
		return true
	default:
		return builtinLLMProvider(provider)
	}
}

// Preserve an explicitly versioned API prefix (for example /api/paas/v4).
// Unversioned proxy prefixes retain the historical /v1 default.
var openAIVersionSuffix = regexp.MustCompile(`/v[0-9]+$`)

func openAIBaseURL(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if !openAIVersionSuffix.MatchString(base) {
		base += "/v1"
	}
	return base
}

func modelListURL(provider, base string) (string, error) {
	if builtinLLMProvider(provider) {
		var err error
		base, err = builtinLLMURL(provider)
		if err != nil {
			return "", err
		}
	}
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("Укажите корректный HTTP(S) URL API без пароля и параметров")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	switch {
	case provider == "ollama":
		u.Path = ollamaBaseURL(u.Path) + "/api/tags"
	case openAICompatible(provider):
		u.Path = openAIBaseURL(u.Path)
		u.Path += "/models"
	default:
		return "", fmt.Errorf("Неизвестный тип подключения LLM")
	}
	return u.String(), nil
}

func (q *request) availableLLMModels() any {
	q.w.Header().Set("Cache-Control", "no-store")
	m := q.body()
	provider := str(m, "provider")
	endpoint, err := modelListURL(provider, str(m, "base_url"))
	if err != nil {
		fail(422, err.Error())
	}
	key := strings.TrimSpace(str(m, "api_key"))
	if builtinLLMProvider(provider) {
		key = str(localLLMConfig(M{"provider": provider}), "api_key")
	}
	// An edited connection must never receive the saved credential belonging
	// to another endpoint. Discovery does not persist form values.
	_, connectionSpecified := m["connection_id"]
	if key == "" && !boolean(m, "clear_api_key") && (!connectionSpecified || str(m, "connection_id") != "") {
		cfg, connectionError := q.llmConnection(str(m, "connection_id"))
		if connectionError != nil {
			fail(422, connectionError.Error())
		}
		savedEndpoint, savedErr := modelListURL(str(cfg, "provider"), str(cfg, "base_url"))
		if savedErr == nil && endpoint == savedEndpoint && provider == str(cfg, "provider") {
			key = str(cfg, "api_key")
		}
	}
	ctx, cancel := context.WithTimeout(q.Context, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		fail(422, "Некорректный URL API")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		fail(502, "Не удалось подключиться к API моделей за 10 секунд. Проверьте адрес и доступность сервера.")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		fail(502, fmt.Sprintf("API списка моделей: HTTP %d. Проверьте адрес и API-ключ.", response.StatusCode))
	}
	var body map[string]json.RawMessage
	data, err := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
	if err != nil || len(data) > 2<<20 || json.Unmarshal(data, &body) != nil {
		fail(502, "Некорректный ответ API списка моделей")
	}
	field, id := "models", "name"
	if openAICompatible(provider) {
		field, id = "data", "id"
	}
	var items []map[string]any
	if len(body[field]) == 0 || string(body[field]) == "null" || json.Unmarshal(body[field], &items) != nil {
		fail(502, "Некорректный ответ API списка моделей")
	}
	names := []string{}
	seen := map[string]bool{}
	for _, item := range items {
		name := strings.TrimSpace(str(item, id))
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
			cfg := M{"provider": provider, "base_url": str(m, "base_url"), "model": name, "api_key": key}
			budget := 0
			for _, field := range []string{"max_model_len", "context_length", "context_window"} {
				if n := int(num(item, field)); n >= 4096 && n <= 1<<24 {
					budget = n
					break
				}
			}
			if budget > 0 {
				q.server.llmChatBudgets.Store(llmBudgetKey(cfg), M{"budget": budget, "source": "server_metadata", "known": true})
			} else {
				q.server.llmChatBudgets.Delete(llmBudgetKey(cfg))
			}

		}
	}
	sort.Strings(names)
	return M{"models": names}
}
