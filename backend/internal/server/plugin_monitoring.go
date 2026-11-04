package server

import (
	"encoding/json"
	"time"
)

// The package owns its authentication protocol. Probes cannot import records or
// call the analysis API: they run as a short-lived package handler.
func (q *request) pluginAuthorization(plugin M) (state string) {
	state = "unavailable"
	defer func() {
		if recover() != nil {
			state = "unavailable"
		}
	}()
	handler := str(obj(plugin, "package_manifest"), "connection_check")
	if handler == "" {
		return "unsupported"
	}
	raw, err := q.server.runtimePluginConfig(q.Context, q.db, str(plugin, "id"))
	settings := map[string]string{}
	if err == nil {
		err = json.Unmarshal(raw, &settings)
	}
	if err != nil {
		return state
	}
	result := q.runPluginAuth(str(plugin, "id"), plugin, M{"handler": handler}, settings, M{"action": "check_connection"})
	switch str(result, "status") {
	case "authorized", "auth_required":
		return str(result, "status")
	default:
		return "unavailable"
	}
}

func (q *request) checkPluginAuthorization(plugin M) M {
	status, message := "DEGRADED", "Не удалось проверить авторизацию; проверка будет повторена"
	switch q.pluginAuthorization(plugin) {
	case "authorized":
		status, message = "OK", "Авторизация действительна"
	case "auth_required":
		status, message = "ERROR", "Требуется повторная авторизация"
	case "unsupported":
		status, message = "UNKNOWN", "Пакет не поддерживает проверку авторизации"
	}
	var lastError, verified any
	if status == "OK" {
		verified = time.Now().UTC()
	} else {
		lastError = message
	}
	q.update("communication_sources", plugin["source_id"], M{"last_error": lastError, "last_verified_at": verified})
	return M{"status": status, "detail": message}
}

// Workflow counters come from persisted runs; sources retain their own synchronization status.
func (q *request) pluginMonitoringComponents(sources []M) map[string]M {
	result := map[string]M{}
	counts := map[string]M{}
	for _, row := range q.rows(`WITH latest AS (
   SELECT DISTINCT ON(workflow_plugin_id,source_plugin_id,external_id) * FROM workflow_runs
   ORDER BY workflow_plugin_id,source_plugin_id,external_id,created_at DESC,id DESC
 ) SELECT workflow_plugin_id,count(*) AS workflow_changes,
   count(*) FILTER(WHERE state='COMPLETED') AS workflow_completed,
   count(*) FILTER(WHERE state='FAILED') AS workflow_failed,
   count(*) FILTER(WHERE state='RUNNING') AS workflow_running,
   count(*) FILTER(WHERE state='PENDING') AS workflow_pending,
   count(*) FILTER(WHERE state='STALE') AS workflow_stale,max(updated_at) AS observed_at
 FROM latest GROUP BY workflow_plugin_id`) {
		counts[str(row, "workflow_plugin_id")] = row
	}
	for _, source := range sources {
		workflow := str(obj(source, "package_manifest"), "kind") == "workflow"
		if !workflow {
			continue
		}
		id := "plugin-" + str(source, "plugin_id")
		row := M{"id": id, "label": source["label"], "status": "OK", "message": nil,
			"metrics": M{}, "metric_definitions": []sourceMetricDefinition{}, "observed_at": source["updated_at"], "expires_at": nil}
		{
			row["component_type"] = "workflow"
			metrics := M{}
			definitions := []sourceMetricDefinition{}
			labels := []struct{ key, label string }{
				{"workflow_changes", "MR передано на анализ"}, {"workflow_completed", "MR проанализировано"},
				{"workflow_running", "Анализируются"}, {"workflow_pending", "Ожидают анализа"},
				{"workflow_failed", "Ошибок анализа"}, {"workflow_stale", "Устаревших ревизий"},
			}
			count := counts[str(source, "plugin_id")]
			for _, item := range labels {
				metrics[item.key] = num(count, item.key)
				definitions = append(definitions, sourceMetricDefinition{Key: item.key, Label: item.label, Format: "integer", Summary: item.key != "workflow_stale"})
			}
			row["metrics"], row["metric_definitions"] = metrics, definitions
			row["message"] = "Ожидает MR для анализа"
			if count["observed_at"] != nil {
				row["observed_at"] = count["observed_at"]
				row["message"] = "Ревью изменений кода"
			}
			// Failed reviews are processing outcomes, not plugin availability failures.
			if num(metrics, "workflow_running")+num(metrics, "workflow_pending") > 0 {
				row["status"], row["message"] = "BUSY", "Выполняется анализ MR"
			}
			if str(source, "runtime_state") == "ERROR" {
				row["status"], row["message"] = "ERROR", source["runtime_error"]
			} else if str(source, "runtime_state") != "RUNNING" && num(metrics, "workflow_running")+num(metrics, "workflow_pending") > 0 {
				row["status"], row["message"] = "BUSY", "Плагин запускается"
			}
		}
		if !boolean(source, "enabled") || !boolean(source, "plugin_enabled") {
			row["status"], row["message"] = "DISABLED", nil
		}
		result[id] = row
	}
	return result
}

// Explicit scheduling takes precedence. Older resource-only packages already
// have an unambiguous request-driven contract and need no package migration.
func pluginOnDemandSource(source M) bool {
	if source["plugin_id"] == nil {
		return false
	}
	switch str(obj(source, "package_manifest"), "source_mode") {
	case "on_demand":
		return true
	case "poll":
		return false
	}
	reads := false
	manifest := obj(source, "package_manifest")
	if str(manifest, "kind") == "workflow" || len(array(manifest["tools"])) > 0 {
		reads = true
	}
	for _, permission := range stringsArray(source["permissions"]) {
		switch permission {
		case pluginResourceRead:
			reads = true
		case pluginTaskWrite, pluginConversationWrite, pluginMeetingWrite, pluginDocumentWrite:
			return false
		}
	}
	return reads
}
