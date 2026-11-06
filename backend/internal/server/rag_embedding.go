package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/config"
)

// Management is available only for the private bundled service. Remote embedding
// endpoints never acquire download/update capabilities through this API.
func ragManaged(ctx context.Context, method, path string) (M, error) {
	return managedModelRequest(ctx, os.Getenv("RAG_EMBEDDING_MANAGED_URL"), method, path)
}

func managedModelRequest(ctx context.Context, base, method, path string) (M, error) {
	return managedModelRequestKey(ctx, base, method, path, "")
}

type managedModelHTTPError struct{ Status int }

func (e *managedModelHTTPError) Error() string { return "bundled embedding operation failed" }

func managedModelRequestKey(ctx context.Context, base, method, path, idempotencyKey string) (M, error) {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "embedding") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
		return nil, fmt.Errorf("bundled embedding service is not configured")
	}
	timeout := 35 * time.Second
	if method == "GET" {
		timeout = 3 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, base+path, nil)
	if err != nil {
		return nil, fmt.Errorf("invalid bundled embedding service")
	}
	key, err := config.Secret(os.Getenv("RAG_EMBEDDING_KEY_FILE"))
	if err != nil || key == "" {
		return nil, fmt.Errorf("embedding credential unavailable")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("bundled embedding service unavailable")
	}
	defer response.Body.Close()
	var result M
	if json.NewDecoder(io.LimitReader(response.Body, 65536)).Decode(&result) != nil {
		return nil, fmt.Errorf("bundled embedding operation failed")
	}
	if response.StatusCode >= 300 {
		return result, &managedModelHTTPError{response.StatusCode}
	}
	return result, nil
}

func ragCurrentProfile(ctx context.Context) (string, error) {
	spec := embeddingFromContext(ctx)
	if spec.err != nil {
		return "", spec.err
	}
	if !spec.managed {
		return "external:" + ragDigest(spec.endpoint+"\n"+spec.model+"\n"+spec.revision) + ":768:search-v1:chunk-1800-200", nil
	}
	state, err := ragManaged(ctx, "GET", "/status")
	if err != nil {
		return "", err
	}
	profile := str(state, "profile")
	if (!boolean(state, "ready") && str(state, "state") != "idle") || !strings.HasPrefix(profile, "google/embeddinggemma-2:") || len(profile) > 256 {
		return "", fmt.Errorf("bundled embedding model is not ready")
	}
	return profile + ":search-v1:chunk-1800-200", nil
}

func (s *Server) ragEmbeddingRoutes() {
	s.route("POST /api/v1/rag/embedding/test", false, func(q *request) any {
		if _, err := ragEmbed(withEmbeddingTrace(q.ragContext(), "embedding_check", ""), []string{"Test document"}, true); err != nil {
			fail(503, err.Error())
		}
		return M{"ready": true}
	})
	s.route("GET /api/v1/rag/embedding", false, func(q *request) any {
		return q.embeddingState()
	})
	s.route("PUT /api/v1/rag/embedding", true, func(q *request) any { return q.embeddingWrite() })
	for _, action := range []string{"download", "activate", "deactivate", "delete"} {
		s.route("POST /api/v1/rag/embedding/models/{model}/"+action, true, func(q *request) any {
			id := q.r.PathValue("model")
			if id != "embeddinggemma-2-bf16" && id != "embeddinggemma-2-q8-0" {
				fail(422, "Unknown embedding model")
			}
			if action == "deactivate" && str(obj(q.settings(), "embedding"), "source") == "external" {
				fail(422, "Bundled embedding model is not selected")
			}
			state, err := ragManaged(q.Context, "POST", "/models/"+id+"/"+action)
			if err != nil {
				fail(503, err.Error())
			}
			if action == "activate" && str(obj(q.settings(), "embedding"), "source") == "external" {
				rows := q.rows("SELECT payload FROM system_settings WHERE id=1 FOR UPDATE")
				payload := M{}
				if len(rows) > 0 {
					payload = copyMap(obj(rows[0], "payload"))
				}
				embedding := copyMap(obj(q.settings(), "embedding"))
				embedding["source"] = "builtin"
				payload["embedding"] = embedding
				q.exec(`INSERT INTO system_settings(id,payload) VALUES(1,$1) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload`, payload)
			}
			if action == "download" {
				q.status = 202
			}
			return state
		})
	}
	for _, action := range []string{"check", "update"} {
		s.route("POST /api/v1/rag/embedding/"+action, false, func(q *request) any {
			if str(obj(q.settings(), "embedding"), "source") == "external" {
				if action == "update" {
					fail(422, "External models are managed by their provider")
				}
				if _, err := ragEmbed(withEmbeddingTrace(q.ragContext(), "embedding_check", ""), []string{"Test document"}, true); err != nil {
					fail(503, err.Error())
				}
				state := q.embeddingState()
				state["state"], state["ready"] = "ready", true
				return state
			}
			state, err := ragManaged(q.Context, "POST", "/"+action)
			if err != nil {
				fail(503, err.Error())
			}
			if action == "update" {
				q.status = 202
			}
			return state
		})
	}
}

func embeddingComponent(ctx context.Context) M {
	spec := embeddingFromContext(ctx)
	if !spec.managed {
		return M{"id": "embedding", "label": "Эмбеддинги · " + spec.model, "component_type": "embedding", "provider": "external", "model": spec.model,
			"status": "OK", "message": "Настроен внешний API эмбеддингов; подключение проверяется в базе знаний", "observed_at": time.Now(), "expires_at": nil,
			"metrics": M{"dimensions": ragDimensions}, "metric_definitions": []sourceMetricDefinition{{Key: "dimensions", Label: "Размерность вектора", Format: "integer", Summary: true}}}
	}
	component := M{"id": "embedding", "label": "EmbeddingGemma 2", "component_type": "embedding", "model": "google/embeddinggemma-2", "provider": "llama.cpp", "observed_at": time.Now(), "expires_at": nil, "metrics": M{},
		"metric_definitions": []sourceMetricDefinition{
			{Key: "dimensions", Label: "Размерность вектора", Format: "integer", Summary: true},
			{Key: "active_requests", Label: "Активных запросов", Format: "integer", Summary: true},
			{Key: "model_megabytes", Label: "Размер модели", Format: "number", Unit: "МБ", Summary: true},
			{Key: "update_percent", Label: "Загрузка обновления", Format: "percent", Summary: true},
			{Key: "gpu_layers", Label: "Слоёв на GPU", Format: "integer", Summary: true},
		}}
	state, err := ragManaged(ctx, "GET", "/status")
	status, message := "OK", "Модель эмбеддингов готова"
	if err != nil {
		status, message = "ERROR", "Сервис эмбеддингов недоступен"
	} else {
		metrics := M{"dimensions": ragDimensions, "active_requests": num(state, "active_requests")}
		if num(state, "bytes") > 0 {
			metrics["model_megabytes"] = num(state, "bytes") / (1024 * 1024)
		}
		if num(state, "total") > 0 && boolean(state, "busy") {
			metrics["update_percent"] = min(100, 100*num(state, "downloaded")/num(state, "total"))
		}
		component["metrics"] = metrics
		component["acceleration"] = state["acceleration"]
		if acceleration := obj(state, "acceleration"); acceleration["gpu_layers"] != nil {
			metrics["gpu_layers"] = acceleration["gpu_layers"]
		}
		switch {
		case str(state, "state") == "missing":
			status, message = "ERROR", embeddingMissingMessage
			component["configuration_error"] = "embedding_model_missing"
		case str(state, "state") == "idle":
			status, message = "OK", "Модель будет загружена в память при первом запросе"
		case str(state, "state") == "disabled":
			status, message = "DISABLED", "Встроенные эмбеддинги отключены"
		case !boolean(state, "ready") && str(state, "state") == "starting":
			status, message = "BUSY", "Модель эмбеддингов загружается"
		case !boolean(state, "ready"):
			status, message = "ERROR", "Не удалось запустить модель эмбеддингов"
		case boolean(state, "busy"):
			status, message = "BUSY", "Проверяется или обновляется модель эмбеддингов"
		case str(state, "error") != "":
			status, message = "DEGRADED", "Модель работает; последняя операция завершилась ошибкой"
		}
	}
	component["status"], component["message"] = status, message
	return component
}
