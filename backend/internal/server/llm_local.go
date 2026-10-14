package server

import (
	"fmt"
	"net/url"
	"os"

	"github.com/mumg/ai_secretary/backend/internal/config"
)

func localLLMURL() (string, error) {
	base := os.Getenv("LOCAL_LLM_URL")
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "embedding") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("Встроенный движок моделей недоступен")
	}
	return base, nil
}

func localLLMConfig(cfg M) M {
	if str(cfg, "provider") != "llama_cpp" {
		return cfg
	}
	base, err := localLLMURL()
	key, keyErr := config.Secret(os.Getenv("RAG_EMBEDDING_KEY_FILE"))
	cfg["base_url"], cfg["api_key"] = base, key
	if err != nil || keyErr != nil || key == "" {
		cfg["api_key"] = ""
		cfg["connection_error"] = "Встроенный движок моделей недоступен"
	}
	return cfg
}

func (s *Server) localModelRoutes() {
	s.route("GET /api/v1/admin/llm/local-models", false, func(q *request) any {
		base, err := localLLMURL()
		if err != nil {
			return M{"managed": false, "models": []M{}}
		}
		state, err := managedModelRequest(q.Context, base, "GET", "/llm/status")
		if err != nil {
			fail(503, "Встроенный движок моделей недоступен")
		}
		return state
	})
	for _, action := range []string{"download", "cancel", "delete"} {
		s.route("POST /api/v1/admin/llm/local-models/{model}/"+action, false, func(q *request) any {
			base, err := localLLMURL()
			if err != nil {
				fail(503, err.Error())
			}
			id := q.r.PathValue("model")
			if id != "qwen3-4b-q4-k-m" && id != "qwen3-8b-q4-k-m" && id != "qwen3-14b-q4-k-m" && id != "qwen3-32b-q4-k-m" {
				fail(422, "Unknown local model")
			}
			state, err := managedModelRequest(q.Context, base, "POST", "/llm/"+action+"/"+id)
			if err != nil {
				fail(503, "Операция с локальной моделью не выполнена")
			}
			if action == "download" {
				q.status = 202
			}
			return state
		})
	}
}
