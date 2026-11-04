package server

import (
	"encoding/json"
	"io"
	"net/http"
	"time"
)

// Delivery receipts never mark the underlying object read. Each receipt names
// the exact immutable revision, so a late acknowledgement cannot hide an update.
func (s *Server) desktopNotificationRoutes() {
	s.route("POST /api/v1/ui/desktop-notifications/register", true, func(q *request) any {
		id := str(q.body(), "device_id")
		if !validUUID(id) {
			fail(422, "Invalid device ID")
		}
		created, err := q.db.Exec(q.Context, "INSERT INTO desktop_notification_devices(id) VALUES($1) ON CONFLICT DO NOTHING", id)
		check(err)
		if created.RowsAffected() > 0 {
			q.exec(`INSERT INTO desktop_notification_deliveries(device_id,kind,object_id,revision) SELECT $1,kind,object_id,revision FROM ui_notification_objects`, id)
		}
		return M{"device_id": id, "new_counts": q.newObjectCounts()}
	})
	s.route("GET /api/v1/ui/desktop-notifications/{device}", false, func(q *request) any {
		id := q.id("device")
		q.one("SELECT id FROM desktop_notification_devices WHERE id=$1", id)
		rows := q.rows(`SELECT n.kind,n.object_id,n.revision,n.title,n.session_id,n.changed_at FROM ui_notification_objects n
 LEFT JOIN desktop_notification_deliveries d ON d.device_id=$1 AND d.kind=n.kind AND d.object_id=n.object_id
 WHERE n.unread AND d.revision IS DISTINCT FROM n.revision
 AND (n.kind<>'result' OR EXISTS(SELECT 1 FROM meeting_results r LEFT JOIN meetings m ON m.id=r.calendar_meeting_id WHERE r.id=n.object_id AND r.parent_result_id IS NULL AND coalesce(m.starts_at,r.starts_at)<=now()))
 ORDER BY n.changed_at,n.kind,n.object_id LIMIT 51`, id)
		more := len(rows) > 50
		if more {
			rows = rows[:50]
		}
		return M{"items": rows, "has_more": more, "new_counts": q.newObjectCounts()}
	})
	s.route("POST /api/v1/ui/desktop-notifications/{device}/delivered", true, func(q *request) any {
		id := q.id("device")
		q.one("SELECT id FROM desktop_notification_devices WHERE id=$1", id)
		items := workflowRecords(q.body()["items"])
		if len(items) > 50 {
			fail(422, "Too many receipts")
		}
		for _, item := range items {
			kind := str(item, "kind")
			if kind != "task" && kind != "delegation" && kind != "result" && kind != "chat" {
				fail(422, "Invalid notification kind")
			}
			object, revision := str(item, "object_id"), str(item, "revision")
			if !validUUID(object) || !validUUID(revision) {
				fail(422, "Invalid notification receipt")
			}
			q.exec(`INSERT INTO desktop_notification_deliveries(device_id,kind,object_id,revision)
 SELECT $1,kind,object_id,revision FROM ui_notification_objects WHERE kind=$2 AND object_id=$3 AND revision=$4
 ON CONFLICT(device_id,kind,object_id) DO UPDATE SET revision=excluded.revision`, id, kind, object, revision)
		}
		return M{"ok": true}
	})
	s.route("PUT /api/v1/meeting-results/{id}/viewed", true, func(q *request) any { return q.markNotificationViewed("meeting_results", q.id("id")) })
}
func (q *request) markNotificationViewed(table, id string) M {
	row := q.get(table, id)
	var body M
	if q.r.ContentLength != 0 {
		defer q.r.Body.Close()
		d := json.NewDecoder(http.MaxBytesReader(q.w, q.r.Body, 8192))
		if err := d.Decode(&body); err != nil && err != io.EOF {
			fail(422, "Expected JSON object")
		}
		var extra any
		if d.Decode(&extra) != io.EOF {
			fail(422, "Invalid JSON body")
		}
	}
	value, versioned := body["notification_revision"]
	revision := str(body, "notification_revision")
	if value != nil && !validUUID(revision) {
		fail(422, "Invalid notification revision")
	}
	var token any
	if revision != "" {
		token = revision
	}
	if row["viewed_at"] == nil {
		q.exec("UPDATE "+table+" SET viewed_at=$2 WHERE id=$1 AND viewed_at IS NULL AND (NOT $3::boolean OR notification_revision IS NOT DISTINCT FROM $4::uuid)", id, time.Now().UTC(), versioned, token)
	}
	return q.get(table, id)
}
