package server

import (
	"time"
)

// A bounded, keyset-paginated snapshot lets each mobile section finish independently.
// Clients replace a section only after its final page has been stored. A new snapshot
// reconciles records deleted or moved outside the selected history window.
func (s *Server) mobileReplicaRoutes() {
	s.route("GET /api/v1/mobile/replica/{kind}", false, func(q *request) any {
		kind := q.r.PathValue("kind")
		if kind != "tasks" && kind != "delegations" && kind != "meetings" && kind != "results" && kind != "threads" {
			fail(404, "Unknown replica section")
		}
		days := q.paramInt("days", 30, 1, 365)
		limit := q.paramInt("limit", 20, 1, 50)
		after := q.r.URL.Query().Get("after")
		if after != "" && !validUUID(after) {
			fail(422, "Invalid cursor")
		}
		if after == "" {
			after = "00000000-0000-0000-0000-000000000000"
		}
		// Changes are timestamped by PostgreSQL. Using the application's clock
		// can skip a later database update when the two hosts' clocks differ.
		snapshot := *timestamp(q.one("SELECT clock_timestamp() AS snapshot")["snapshot"])
		var since *time.Time
		if supplied := q.r.URL.Query().Get("since"); supplied != "" {
			parsed, err := time.Parse(time.RFC3339Nano, supplied)
			if err != nil || parsed.After(time.Now().Add(time.Minute)) {
				fail(422, "Invalid replica checkpoint")
			}
			utc := parsed.UTC()
			since = &utc
		}
		if supplied := q.r.URL.Query().Get("snapshot"); supplied != "" {
			parsed, err := time.Parse(time.RFC3339Nano, supplied)
			if err != nil || parsed.After(time.Now().Add(time.Minute)) {
				fail(422, "Invalid snapshot")
			}
			snapshot = parsed.UTC()
		}
		cutoff := snapshot.AddDate(0, 0, -days)
		var rows []M
		var total M
		switch kind {
		case "tasks":
			condition := "created_at<=$1 AND (status NOT IN ('COMPLETED','CANCELLED') OR coalesce(completed_at,updated_at)>=$2)"
			total = q.one("SELECT count(*) AS n FROM tasks WHERE "+condition, snapshot, cutoff)
			rows = q.rows("SELECT * FROM tasks WHERE "+condition+" AND id>$3::uuid ORDER BY id LIMIT $4", snapshot, cutoff, after, limit+1)
		case "delegations":
			condition := "created_at<=$1 AND (status NOT IN ('COMPLETED','CANCELLED') OR updated_at>=$2)"
			total = q.one("SELECT count(*) AS n FROM delegations WHERE "+condition, snapshot, cutoff)
			rows = q.rows("SELECT * FROM delegations WHERE "+condition+" AND id>$3::uuid ORDER BY id LIMIT $4", snapshot, cutoff, after, limit+1)
		case "meetings":
			q.calendarMeetingSnapshot(snapshot)
			condition := "m.created_at<=$1 AND m.starts_at>=$2 AND m.status<>'CANCELLED' AND NOT(m.id=ANY($3::uuid[]))"
			hidden := q.hiddenCalendarMeetingIDs()
			total = q.one("SELECT count(*) AS n FROM meetings m WHERE "+condition, snapshot, cutoff, hidden)
			rows = q.rows("SELECT m.*,s.label AS source_label FROM meetings m LEFT JOIN communication_sources s ON s.id=m.source_id WHERE "+condition+" AND m.id>$4::uuid ORDER BY m.id LIMIT $5", snapshot, cutoff, hidden, after, limit+1)
		case "results":
			q.calendarMeetingSnapshot(snapshot)
			condition := "r.created_at<=$1 AND coalesce(cm.starts_at,r.starts_at)>=$2 AND r.parent_result_id IS NULL"
			total = q.one("SELECT count(*) AS n FROM meeting_results r LEFT JOIN meetings cm ON cm.id=r.calendar_meeting_id WHERE "+condition, snapshot, cutoff)
			rows = q.rows("SELECT r.*,e.analysis_state,e.raw_headers,e.occurred_at AS received_at,e.author,e.participants,coalesce(s.label,r.source_id) AS source_label FROM meeting_results r JOIN communication_events e ON e.id=r.source_event_id LEFT JOIN communication_sources s ON s.id=r.source_id LEFT JOIN meetings cm ON cm.id=r.calendar_meeting_id WHERE "+condition+" AND r.id>$3::uuid ORDER BY r.id LIMIT $4", snapshot, cutoff, after, limit+1)
		case "threads":
			condition := "t.created_at<=$1 AND t.last_event_at>=$2 AND EXISTS (SELECT 1 FROM communication_events e WHERE e.source_id=t.source_id AND e.thread_external_id=t.thread_external_id AND " + visibleEvent + ")"
			total = q.one("SELECT count(*) AS n FROM conversation_threads t WHERE "+condition, snapshot, cutoff)
			rows = q.rows("SELECT t.*,coalesce(s.label,t.source_id) AS source_label FROM conversation_threads t LEFT JOIN communication_sources s ON s.id=t.source_id WHERE "+condition+" AND t.id>$3::uuid ORDER BY t.id LIMIT $4", snapshot, cutoff, after, limit+1)
		}
		more := len(rows) > limit
		if more {
			rows = rows[:limit]
		}
		items := []M{}
		ids := []string{}
		own := q.ownMeetingAddresses()
		for _, row := range rows {
			id := str(row, "id")
			var summary, detail M
			if kind == "meetings" {
				visible, ok := meetingForDisplay(row, own)
				if !ok {
					continue
				}
				row = visible
			}
			ids = append(ids, id)
			if since != nil && !q.mobileReplicaChanged(kind, row, *since) {
				continue
			}
			switch kind {
			case "tasks":
				summary = q.taskRead(row)
				var source any
				if row["source_event_id"] != nil {
					e := q.get("communication_events", row["source_event_id"])
					e["source_label"] = q.get("communication_sources", e["source_id"])["label"]
					source = project("TaskSourceRead", e)
				}
				detail = M{"task": summary, "source": source}
			case "delegations":
				delete(row, "search_vector")
				summary = row
				detail = copyMap(row)
				detail["history"] = q.rows("SELECT * FROM delegation_history WHERE delegation_id=$1 ORDER BY created_at,id", id)
			case "meetings":
				summary = project("MeetingRead", row)
				context := q.rows("SELECT * FROM meeting_contexts WHERE meeting_id=$1", id)
				detail = M{"meeting": summary, "status": "NOT_REQUESTED", "summary": nil, "references": []any{}, "generated_at": nil, "error": nil}
				if len(context) != 0 {
					for _, key := range []string{"status", "summary", "references", "generated_at", "error"} {
						detail[key] = context[0][key]
					}
				}
			case "results":
				summary = q.resultRead(copyMap(row), false)
				detail = q.resultRead(row, true)
			case "threads":
				summary = project("ConversationThreadRead", row)
				detail = project("ConversationThreadDetail", row)
				events := q.rows("SELECT e.id,e.source_id,e.source_type,e.event_type,e.direction,e.subject,e.author,e.participants,e.occurred_at,e.body,e.source_url FROM communication_events e WHERE e.source_id=$1 AND e.thread_external_id=$2 AND "+visibleEvent+" AND e.occurred_at>=$3 AND e.occurred_at<=$4 ORDER BY e.occurred_at DESC,e.id DESC", row["source_id"], row["thread_external_id"], cutoff, snapshot)
				for _, e := range events {
					e["preview"] = bounded(str(e, "body"), 1000)
				}
				detail["events"] = events
				detail["has_more_events"] = false
			}
			items = append(items, M{"id": id, "summary": summary, "detail": detail})
		}
		next := ""
		if more && len(rows) > 0 {
			next = str(rows[len(rows)-1], "id")
		}
		return M{"kind": kind, "snapshot": snapshot, "total": total["n"], "ids": ids, "items": items, "next_after": next, "has_more": more}
	})
}

func (q *request) mobileReplicaChanged(kind string, row M, since time.Time) bool {
	for _, key := range []string{"created_at", "updated_at", "viewed_at"} {
		if value := timestamp(row[key]); value != nil && !value.Before(since) {
			return true
		}
	}
	id := row["id"]
	var query string
	switch kind {
	case "tasks":
		query = `SELECT (EXISTS(SELECT 1 FROM reminders WHERE task_id=$1 AND updated_at >= $2)
			OR EXISTS(SELECT 1 FROM communication_events e WHERE e.id=$3::uuid AND e.updated_at >= $2)
			OR EXISTS(SELECT 1 FROM communication_events e JOIN communication_sources s ON s.id=e.source_id WHERE e.id=$3::uuid AND s.updated_at >= $2)) AS changed`
		return boolean(q.one(query, id, since, row["source_event_id"]), "changed")
	case "delegations":
		query = `SELECT EXISTS(SELECT 1 FROM delegation_history WHERE delegation_id=$1 AND updated_at >= $2) AS changed`
	case "meetings":
		query = `SELECT (EXISTS(SELECT 1 FROM meeting_contexts WHERE meeting_id=$1 AND updated_at >= $2)
			OR EXISTS(SELECT 1 FROM communication_sources WHERE id=$3 AND updated_at >= $2)) AS changed`
		return boolean(q.one(query, id, since, row["source_id"]), "changed")
	case "results":
		if id := str(row, "calendar_meeting_id"); id != "" && q.canonicalCalendarMeetingID(id) != id {
			return true
		}
		query = `SELECT (EXISTS(SELECT 1 FROM communication_events WHERE id=$3::uuid AND updated_at >= $2)
			OR EXISTS(SELECT 1 FROM communication_sources WHERE id=$4 AND updated_at >= $2)
			OR EXISTS(SELECT 1 FROM meetings WHERE id=$5::uuid AND updated_at >= $2)
			OR EXISTS(SELECT 1 FROM meeting_results WHERE parent_result_id=$1 AND updated_at >= $2)) AS changed`
		return boolean(q.one(query, id, since, row["source_event_id"], row["source_id"], row["calendar_meeting_id"]), "changed")
	case "threads":
		query = `SELECT (EXISTS(SELECT 1 FROM communication_events WHERE source_id=$1 AND thread_external_id=$2 AND updated_at >= $3)
			OR EXISTS(SELECT 1 FROM communication_sources WHERE id=$1 AND updated_at >= $3)) AS changed`
		return boolean(q.one(query, row["source_id"], row["thread_external_id"], since), "changed")
	}
	return boolean(q.one(query, id, since), "changed")
}
