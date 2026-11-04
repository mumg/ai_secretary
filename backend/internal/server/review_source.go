package server

import (
	"net/url"
	"strings"
)

func reviewSourceURL(value any) string {
	if value == nil {
		return ""
	}
	raw, ok := value.(string)
	if !ok || len(raw) > 8192 {
		fail(422, "Invalid review source URL")
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		fail(422, "Expected an HTTP(S) review source URL without credentials")
	}
	return raw
}

func (q *request) reviewSource(item, run M) M {
	if run != nil && run["object_type"] == "chat" && run["mode"] != "simulation" {
		rows := q.rows(`SELECT session_id FROM chat_requests WHERE id::text=$1`, str(run, "object_id"))
		if len(rows) > 0 {
			return M{"kind": "chat", "id": rows[0]["session_id"], "title": q.contactText("Чат с AI", "AI Chat", "AI 聊天")}
		}
	}
	if raw := str(item, "source_url"); raw != "" {
		return M{"url": raw}
	}
	if run != nil {
		// Simulation IDs can belong to a private sandbox rather than live data.
		if run["mode"] == "simulation" {
			return nil
		}
		return q.workflowReviewSource(run)
	}
	return q.legacyReviewSource(item)
}

// Resolve provenance separately from editable approval content. In particular,
// edits to a workflow envelope must not redirect the link to its original input.
func (q *request) reviewEventSource(id string) M {
	if !validUUID(id) {
		return nil
	}
	rows := q.rows(`SELECT id,subject FROM communication_events WHERE id=$1`, id)
	if len(rows) == 0 {
		return nil
	}
	return M{"kind": "event", "id": rows[0]["id"], "title": rows[0]["subject"]}
}

func (q *request) workflowReviewSource(run M) M {
	input := obj(run, "input")
	for _, value := range []M{obj(input, "original"), obj(obj(input, "context"), "task"), obj(obj(input, "context"), "assignment"), obj(input, "context")} {
		if source := q.reviewEventSource(str(value, "source_event_id")); source != nil {
			return source
		}
	}
	switch workflowObjectType(str(run, "object_type")) {
	case "event", "email", "message", "meeting_transcript", "meeting_invitation", "external_task", "merge_request":
		if source := q.reviewEventSource(str(obj(input, "source"), "object_id")); source != nil {
			return source
		}
		return q.reviewEventSource(str(run, "object_id"))
	}
	return nil
}

func (q *request) legacyReviewSource(item M) M {
	if item["run_id"] != nil {
		rows := q.rows(`SELECT e.id,e.subject FROM workflow_runs r JOIN plugin_installations p ON p.id=r.source_plugin_id JOIN communication_events e ON e.source_id=p.source_id AND e.external_id=r.external_id WHERE r.id=$1`, item["run_id"])
		if len(rows) > 0 {
			return M{"kind": "event", "id": rows[0]["id"], "title": rows[0]["subject"]}
		}
	}
	payload := obj(item, "payload")
	for _, value := range []M{payload, obj(payload, "task"), obj(payload, "assignment"), obj(payload, "outgoing"), obj(payload, "result")} {
		if source := q.reviewEventSource(str(value, "source_event_id")); source != nil {
			return source
		}
	}
	return nil
}
