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
	base := os.Getenv("RAG_EMBEDDING_MANAGED_URL")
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
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("bundled embedding service unavailable")
	}
	defer response.Body.Close()
	var result M
	if json.NewDecoder(io.LimitReader(response.Body, 65536)).Decode(&result) != nil || response.StatusCode >= 300 {
		return nil, fmt.Errorf("bundled embedding operation failed")
	}
	return result, nil
}

func ragCurrentProfile(ctx context.Context) (string, error) {
	if os.Getenv("RAG_EMBEDDING_MANAGED_URL") == "" {
		return ragProfile(), nil
	}
	state, err := ragManaged(ctx, "GET", "/status")
	if err != nil {
		return "", err
	}
	profile := str(state, "profile")
	if !boolean(state, "ready") || !strings.HasPrefix(profile, "google/embeddinggemma-2:") || len(profile) > 256 {
		return "", fmt.Errorf("bundled embedding model is not ready")
	}
	return profile + ":search-v1:chunk-1800-200", nil
}

func (s *Server) ragEmbeddingRoutes() {
	s.route("GET /api/v1/rag/embedding", false, func(q *request) any {
		if os.Getenv("RAG_EMBEDDING_MANAGED_URL") == "" {
			return M{"managed": false}
		}
		state, err := ragManaged(q.Context, "GET", "/status")
		if err != nil {
			return M{"managed": true, "ready": false, "state": "unavailable", "error": err.Error()}
		}
		return state
	})
	for _, action := range []string{"check", "update"} {
		s.route("POST /api/v1/rag/embedding/"+action, false, func(q *request) any {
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
	component := M{"id": "embedding", "label": "EmbeddingGemma 2", "component_type": "embedding", "model": "google/embeddinggemma-2", "provider": "llama.cpp", "observed_at": time.Now(), "expires_at": nil, "metrics": M{},
		"metric_definitions": []sourceMetricDefinition{
			{Key: "dimensions", Label: "Размерность вектора", Format: "integer", Summary: true},
			{Key: "active_requests", Label: "Активных запросов", Format: "integer", Summary: true},
			{Key: "model_megabytes", Label: "Размер модели", Format: "number", Unit: "МБ", Summary: true},
			{Key: "update_percent", Label: "Загрузка обновления", Format: "percent", Summary: true},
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
		switch {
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
