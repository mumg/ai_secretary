package server

import (
	"fmt"
	"net/url"
	"os"

	"github.com/mumg/ai_secretary/backend/internal/config"
)

func builtinLLMProvider(provider string) bool {
	return provider == "llama_cpp" || provider == "fastflowlm"
}

func builtinLLMURL(provider string) (string, error) {
	base, err := localLLMURL()
	if provider == "fastflowlm" && err == nil {
		base += "/npu"
	}
	return base, err
}

func localLLMURL() (string, error) {
	base := os.Getenv("LOCAL_LLM_URL")
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "embedding") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("Встроенный движок моделей недоступен")
	}
	return base, nil
}

func localLLMConfig(cfg M) M {
	if str(cfg, "connection_error") != "" {
		return cfg
	}
	if !builtinLLMProvider(str(cfg, "provider")) {
		return cfg
	}
	base, err := builtinLLMURL(str(cfg, "provider"))
	key, keyErr := config.Secret(os.Getenv("RAG_EMBEDDING_KEY_FILE"))
	cfg["base_url"], cfg["api_key"] = base, key
	if err != nil || keyErr != nil || key == "" {
		cfg["api_key"] = ""
		cfg["connection_error"] = "Встроенный движок моделей недоступен"
	}
	return cfg
}

func supportedLocalModel(id string) bool {
	switch id {
	case "qwen3-4b-q4-k-m", "qwen3-8b-q4-k-m", "qwen3-14b-q4-k-m", "qwen3-32b-q4-k-m",
		"qwen3.5-4b-q4-k-m", "qwen3.5-9b-q4-k-m", "qwen3.5-27b-q4-k-m",
		"qwen3.6-27b-q4-k-m", "qwen3.6-35b-a3b-ud-q4-k-m", "qwen3.8-27b-ud-q4-k-m":
		return true
	}
	return false
}

func (s *Server) localModelRoutes() {
	s.localModelMaintenanceRoutes()
	s.ryzenAIRoutes()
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
	for _, action := range []string{"download", "cancel", "delete", "activate", "deactivate"} {
		s.route("POST /api/v1/admin/llm/local-models/{model}/"+action, false, func(q *request) any {
			base, err := localLLMURL()
			if err != nil {
				fail(503, err.Error())
			}
			id := q.r.PathValue("model")
			if !supportedLocalModel(id) {
				fail(422, "Unknown local model")
			}
			state, err := managedModelRequest(q.Context, base, "POST", "/llm/"+action+"/"+id)
			if err != nil {
				fail(503, "Операция с локальной моделью не выполнена")
			}
			if action == "activate" {
				row := q.rows("SELECT * FROM llm_connections WHERE provider='llama_cpp' AND model=$1 ORDER BY created_at LIMIT 1", id)
				if len(row) == 0 {
					label := id
					if models, ok := state["models"].([]any); ok {
						for _, item := range models {
							model := obj(M{"model": item}, "model")
							if str(model, "id") == id {
								label = str(model, "label")
								break
							}
						}
					}
					q.exec(`INSERT INTO llm_connections(id,label,provider,base_url,model,api_key_encrypted,settings,enabled) VALUES($1,$2,'llama_cpp',$3,$4,'','{}',true)`, newID(), label, base, id)
				} else if !boolean(row[0], "enabled") {
					q.exec("UPDATE llm_connections SET enabled=true,updated_at=now() WHERE id=$1", row[0]["id"])
				}
			}
			if action == "download" {
				q.status = 202
			}
			return state
		})
	}
}
