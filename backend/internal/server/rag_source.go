package server

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/mumg/ai_secretary/backend/internal/config"
)

type embeddingSpec struct {
	endpoint, model, revision, key string
	managed                        bool
	err                            error
}

const embeddingMissingMessage = "Ошибка настройки: скачайте выбранную модель EmbeddingGemma 2 в «Локальных моделях» или выберите внешний источник эмбеддингов."

type embeddingContextKey struct{}
type embeddingTraceKey struct{}
type embeddingTrace struct {
	server      *Server
	requestType string
	subject     string
}

func withEmbeddingTrace(ctx context.Context, requestType, subject string) context.Context {
	trace, ok := ctx.Value(embeddingTraceKey{}).(embeddingTrace)
	if !ok {
		return ctx
	}
	trace.requestType, trace.subject = requestType, subject
	return context.WithValue(ctx, embeddingTraceKey{}, trace)
}

func (q *request) embeddingSecrets() M {
	rows := q.rows("SELECT payload FROM system_settings WHERE id=1")
	if len(rows) == 0 {
		return M{}
	}
	return obj(rows[0], "payload")
}

func embeddingFromContext(ctx context.Context) embeddingSpec {
	if spec, ok := ctx.Value(embeddingContextKey{}).(embeddingSpec); ok {
		return spec
	}
	spec := embeddingSpec{endpoint: os.Getenv("RAG_EMBEDDING_URL"), model: config.Env("RAG_EMBEDDING_MODEL", "google/embeddinggemma-2"),
		revision: config.Env("RAG_EMBEDDING_REVISION", "914f7f89142e33e77833254d9c9b90c3cef7303b"), managed: os.Getenv("RAG_EMBEDDING_MANAGED_URL") != ""}
	if file := os.Getenv("RAG_EMBEDDING_KEY_FILE"); file != "" {
		spec.key, spec.err = config.Secret(file)
	}
	return spec
}

func (q *request) ragContext() context.Context {
	settings := q.settings()
	cfg := obj(settings, "embedding")
	secrets := q.embeddingSecrets()
	spec := embeddingFromContext(context.Background())
	if str(cfg, "source") == "external" {
		spec.managed = false
		// The bundled service credential must never be sent to a user-selected API.
		spec.key, spec.err = "", nil
		spec.endpoint, spec.model, spec.revision = str(cfg, "url"), str(cfg, "model"), str(cfg, "revision")
		if encrypted := str(secrets, "embedding_api_key_encrypted"); encrypted != "" {
			spec.key, spec.err = q.server.Config.Decrypt(encrypted)
		} else if !boolean(secrets, "embedding_api_key_cleared") && os.Getenv("RAG_EMBEDDING_MANAGED_URL") == "" && spec.endpoint == os.Getenv("RAG_EMBEDDING_URL") && spec.model == config.Env("RAG_EMBEDDING_MODEL", "google/embeddinggemma-2") {
			if file := os.Getenv("RAG_EMBEDDING_KEY_FILE"); file != "" {
				spec.key, spec.err = config.Secret(file)
			}
		}
	}
	if spec.err != nil {
		spec.err = fmt.Errorf("embedding credential unavailable")
	}
	ctx := context.WithValue(q.Context, embeddingContextKey{}, spec)
	return context.WithValue(ctx, embeddingTraceKey{}, embeddingTrace{server: q.server})
}

func (q *request) embeddingKey(delta config.Object, previous, next M, body M) {
	key := strings.TrimSpace(str(body, "embedding_api_key"))
	clear := boolean(body, "clear_embedding_api_key")
	if key != "" && clear {
		fail(422, "Нельзя одновременно заменить и удалить API_KEY")
	}
	old, current := obj(previous, "embedding"), obj(next, "embedding")
	delete(delta, "embedding_api_key_encrypted")
	delete(delta, "embedding_api_key_cleared")
	if str(old, "source") != str(current, "source") || str(old, "url") != str(current, "url") || str(old, "model") != str(current, "model") || clear {
		delta["embedding_api_key_cleared"] = true
	} else {
		secrets := q.embeddingSecrets()
		for _, field := range []string{"embedding_api_key_encrypted", "embedding_api_key_cleared"} {
			if value, ok := secrets[field]; ok {
				delta[field] = value
			}
		}
	}
	if key != "" {
		if str(current, "source") != "external" || len(key) > 8192 || strings.IndexFunc(key, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
			fail(422, "Invalid embedding API key")
		}
		delta["embedding_api_key_encrypted"] = must(q.server.Config.Encrypt(key))
		delete(delta, "embedding_api_key_cleared")
	}
}

func (q *request) embeddingWrite() M {
	body := q.body()
	previous := q.settings()
	cfg := obj(body, "settings")
	if err := config.ValidateEmbedding(config.Object(cfg)); err != nil {
		fail(422, err.Error())
	}
	if str(cfg, "source") == "external" && strings.TrimSpace(str(cfg, "url")) == "" {
		fail(422, "Embedding URL is required")
	}
	if str(cfg, "source") == "builtin" && os.Getenv("RAG_EMBEDDING_MANAGED_URL") == "" {
		fail(422, "Bundled embedding service is not configured")
	}
	rows := q.rows("SELECT payload FROM system_settings WHERE id=1 FOR UPDATE")
	delta := config.Object{}
	if len(rows) > 0 {
		delta = config.Object(copyMap(obj(rows[0], "payload")))
	}
	// Store only public, validated fields, never an API key inside settings.
	delta["embedding"] = M{"source": cfg["source"], "url": cfg["url"], "model": cfg["model"], "revision": cfg["revision"]}
	next := copyMap(previous)
	next["embedding"] = delta["embedding"]
	q.embeddingKey(delta, previous, next, body)
	q.exec(`INSERT INTO system_settings(id,payload) VALUES(1,$1) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload`, delta)
	warning := q.embeddingRuntime(cfg)
	state := q.embeddingState()
	if warning != "" {
		state["runtime_warning"] = warning
	}
	return state
}

func (q *request) embeddingRuntime(cfg M) string {
	if os.Getenv("RAG_EMBEDDING_MANAGED_URL") != "" {
		action := "/disable"
		if str(cfg, "source") == "builtin" {
			action = "/enable"
		}
		if _, err := ragManaged(q.Context, "POST", action); err != nil {
			return "Не удалось переключить встроенную модель; проверьте состояние службы"
		}
	}
	return ""
}

func (q *request) embeddingState() M {
	settings := q.settings()
	cfg := obj(settings, "embedding")
	state := M{"managed": false, "source": str(cfg, "source"), "settings": cfg, "api_key_configured": str(q.embeddingSecrets(), "embedding_api_key_encrypted") != ""}
	if str(cfg, "source") == "external" {
		state["state"], state["model"] = "external", cfg["model"]
		if local, err := ragManaged(q.Context, "GET", "/status"); err == nil {
			state["local"] = local
		}
		return state
	}
	managed, err := ragManaged(q.Context, "GET", "/status")
	if err != nil {
		state["managed"], state["ready"], state["state"], state["error"] = true, false, "unavailable", err.Error()
	} else {
		for key, value := range managed {
			state[key] = value
		}
		state["local"] = managed
		if str(managed, "state") == "missing" {
			state["configuration_error"], state["configuration_message"] = "embedding_model_missing", embeddingMissingMessage
		}
	}
	return state
}
