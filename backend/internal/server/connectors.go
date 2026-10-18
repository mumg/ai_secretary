package server

import (
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"time"
)

// sourceErrorText keeps the transport/protocol reason while excluding request URLs
// (which may contain authentication codes) and configured credentials.
func sourceErrorText(err error, secrets ...string) string {
	if err == nil {
		return ""
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	message := err.Error()
	for _, secret := range secrets {
		if secret != "" {
			message = strings.ReplaceAll(message, secret, "[redacted]")
		}
	}
	return message
}

func logSourceFailure(source M, stage string, err error, secrets ...string) {
	slog.Warn("source connection step failed", "_log_component", source["source_type"], "source_id", source["id"], "stage", stage, "error", sourceErrorText(err, secrets...))
}

// sourceFailure is safe to show to users: only application-authored messages,
// never upstream response bodies, URLs or credentials.
type sourceFailure struct {
	message    string
	httpStatus int
}

func (e *sourceFailure) Error() string { return e.message }

func (s *Server) connectorRoutes() {
	s.route("POST /api/v1/admin/sources/{source}/test", true, func(q *request) (result any) {
		source := q.get("communication_sources", q.r.PathValue("source"))
		if source["source_type"] == "plugin" {
			plugin := q.one("SELECT * FROM plugin_installations WHERE source_id=$1 AND NOT is_template", source["id"])
			if !boolean(plugin, "is_adapter") {
				if str(plugin, "adapter_id") == "" {
					fail(422, "У этого плагина нет подключения для проверки")
				}
				plugin = q.one("SELECT * FROM plugin_installations WHERE id=$1 AND is_adapter", plugin["adapter_id"])
			}
			result := q.checkPluginAdapter(plugin)
			if result["status"] != "OK" {
				q.status = 502
			}
			return result
		}
		defer func() {
			if err := recover(); err != nil {
				if safe, ok := err.(*sourceFailure); ok {
					logSourceFailure(source, "connection_test", safe)
				}
				message := "Ошибка подключения; проверьте адрес и учётные данные"
				if safe, ok := err.(*sourceFailure); ok {
					message = safe.Error()
				}
				q.update("communication_sources", source["id"], M{"last_error": message, "last_verified_at": nil})
				q.status = 502
				result = M{"detail": message}
			}
		}()
		switch source["source_type"] {
		case "imap":
			q.imapSync(source, true)
		case "exchange":
			q.exchangeSync(source, true)
		case "mts_link":
			q.mtsSync(source, true)
		case "external_tasks":
		case "folder":
			serverFolder(str(obj(source, "settings"), "root"))
		default:
			fail(422, "Unknown source type")
		}
		q.update("communication_sources", source["id"], M{"last_error": nil, "last_verified_at": time.Now().UTC(), "sync_failure_count": 0})
		q.component("source-"+str(source, "id"), M{"label": source["label"], "component_type": "event_loader", "status": "OK", "message": nil, "metrics": M{}})
		return M{"status": "ok", "detail": "Connection successful"}
	})
}
