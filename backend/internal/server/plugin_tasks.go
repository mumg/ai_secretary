package server

import (
	"encoding/json"
	"time"
)

// Generic per-task state lets a source resume analysis without the 128-key
// limit of its small configuration context. All operations are source scoped.
func (s *Server) pluginTaskStateRoutes() {
	s.route("POST /api/v1/plugins/{plugin}/tasks:list", true, func(q *request) any {
		plugin, raw := q.signedPlugin(pluginTaskWrite)
		var body struct {
			After       string `json:"after"`
			Limit       int    `json:"limit"`
			PendingOnly bool   `json:"pending_only"`
		}
		if json.Unmarshal(raw, &body) != nil || len(body.After) > 512 || body.Limit < 0 || body.Limit > 500 {
			fail(422, "Invalid task list request")
		}
		if body.Limit == 0 {
			body.Limit = 500
		}
		items := []M{}
		for _, row := range q.rows(`SELECT e.external_id,e.analysis_result,e.raw_headers,t.status FROM communication_events e
			LEFT JOIN tasks t ON t.source_event_id=e.id
			WHERE e.source_id=$1 AND e.event_type='external_task' AND e.external_id>$2 AND (t.id IS NOT NULL OR e.raw_headers->'External-Task'->>'object_type'='merge_request')
			AND (NOT $4 OR e.analysis_result->>'manual_analysis_result'='pending')
			ORDER BY e.external_id LIMIT $3`, plugin["source_id"], body.After, body.Limit, body.PendingOnly) {
			analysis := obj(row, "analysis_result")
			item := M{"external_id": row["external_id"], "status": row["status"],
				"assignment_active": obj(obj(row, "raw_headers"), "External-Task")["assignment_active"]}
			if str(analysis, "manual_analysis_result") == "pending" {
				item["manual_requested_at"] = analysis["manual_analysis_requested_at"]
			}
			items = append(items, item)
		}
		return M{"items": items}
	})
	s.route("POST /api/v1/plugins/{plugin}/tasks:state", true, func(q *request) any {
		plugin, raw := q.signedPlugin(pluginTaskWrite)
		var body struct {
			ExternalID string          `json:"external_id"`
			Value      json.RawMessage `json:"value"`
		}
		if json.Unmarshal(raw, &body) != nil || len(body.ExternalID) == 0 || len(body.ExternalID) > 512 || len(body.Value) > 64<<10 {
			fail(422, "Invalid plugin task state")
		}
		rows := q.rows(`SELECT id,analysis_result FROM communication_events WHERE source_id=$1 AND external_id=$2
			AND event_type='external_task' FOR UPDATE`, plugin["source_id"], body.ExternalID)
		if len(rows) == 0 {
			return M{"found": false}
		}
		analysis := obj(rows[0], "analysis_result")
		if len(body.Value) > 0 {
			var value M
			if json.Unmarshal(body.Value, &value) != nil || value == nil {
				fail(422, "Task state must be a JSON object")
			}
			analysis["plugin_state"] = value
			q.update("communication_events", rows[0]["id"], M{"analysis_result": analysis})
			return M{"found": true, "value": value}
		}
		value, found := analysis["plugin_state"]
		return M{"found": found, "value": value}
	})
	s.route("POST /api/v1/plugins/{plugin}/tasks:analysis-result", true, func(q *request) any {
		plugin, raw := q.signedPlugin(pluginTaskWrite)
		var body struct {
			ExternalID  string `json:"external_id"`
			RequestedAt string `json:"requested_at"`
			Result      string `json:"result"`
		}
		if json.Unmarshal(raw, &body) != nil || len(body.ExternalID) == 0 || len(body.ExternalID) > 512 ||
			(body.Result != "analyzed" && body.Result != "no_changes" && body.Result != "failed") ||
			body.RequestedAt == "" {
			fail(422, "Invalid analysis result")
		}
		rows := q.rows(`SELECT id,analysis_result FROM communication_events WHERE source_id=$1 AND external_id=$2
			AND event_type='external_task' FOR UPDATE`, plugin["source_id"], body.ExternalID)
		if len(rows) == 0 {
			return M{"accepted": false}
		}
		analysis := obj(rows[0], "analysis_result")
		if str(analysis, "manual_analysis_requested_at") != body.RequestedAt || str(analysis, "manual_analysis_result") != "pending" {
			return M{"accepted": false}
		}
		analysis["manual_analysis_result"] = body.Result
		q.update("communication_events", rows[0]["id"], M{"analysis_result": analysis})
		return M{"accepted": true}
	})
}

func (s *Server) pluginManualAnalysisRoutes() {
	s.route("POST /api/v1/tasks/{id}/source-analysis", true, func(q *request) any {
		task := q.get("tasks", q.id("id"))
		if task["source_event_id"] == nil {
			fail(404, "Source analysis unavailable")
		}
		event := q.one("SELECT id,source_id,analysis_result FROM communication_events WHERE id=$1 FOR UPDATE", task["source_event_id"])
		plugins := q.rows("SELECT enabled,permissions FROM plugin_installations WHERE source_id=$1", event["source_id"])
		if len(plugins) == 0 || !boolean(plugins[0], "enabled") {
			fail(409, "Plugin source is unavailable")
		}
		allowed := false
		for _, permission := range stringsArray(plugins[0]["permissions"]) {
			allowed = allowed || permission == pluginLLMAnalyze
		}
		if !allowed {
			fail(404, "Source analysis unavailable")
		}
		analysis := obj(event, "analysis_result")
		requested := time.Now().UTC().Format(time.RFC3339Nano)
		analysis["manual_analysis_requested_at"] = requested
		analysis["manual_analysis_result"] = "pending"
		q.update("communication_events", event["id"], M{"analysis_result": analysis})
		return M{"queued": true, "requested_at": requested}
	})
}
