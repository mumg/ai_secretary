package server

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

var uuidValue = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func validUUID(value string) bool { return uuidValue.MatchString(value) }

const visibleEvent = `e.event_type NOT IN ('meeting_invitation','meeting_transcript') AND upper(coalesce(e.raw_headers::jsonb->>'Calendar-Method',''))<>'REPLY' AND (e.analysis_state NOT IN ('SKIPPED','IGNORED') OR e.analysis_result::jsonb->>'generated_meeting_summary'='true') AND NOT e.is_mailing`

func page(items []M, offset, limit int) M {
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	return M{"items": items, "offset": offset, "limit": limit, "has_more": more}
}
func bounded(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
func (q *request) pagination() (int, int, string) {
	offset := q.paramInt("offset", 0, 0, 2147483647)
	limit := q.paramInt("limit", 20, 1, 100)
	query := clean(q.r.URL.Query().Get("q"))
	if len([]rune(query)) > 200 {
		fail(422, "Query too long")
	}
	return offset, limit, query
}
func (q *request) resultCalendarDate(field, layout string) time.Time {
	loc := q.now().Location()
	value := q.r.URL.Query().Get(field)
	day, err := time.ParseInLocation(layout, value, loc)
	if err != nil || day.Format(layout) != value {
		fail(422, "Invalid "+field+" for meeting results")
	}
	return day
}
func hash(value any) string {
	b := must(json.Marshal(value))
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (q *request) meetingContext(id string, refresh bool) M {
	id = q.canonicalCalendarMeetingID(id)
	m := q.one("SELECT m.*,s.label AS source_label FROM meetings m LEFT JOIN communication_sources s ON s.id=m.source_id WHERE m.id=$1 FOR UPDATE OF m", id)
	visible := false
	m, visible = meetingForDisplay(m, q.ownMeetingAddresses())
	if !visible {
		fail(404, "Meeting not found")
	}
	linked := q.rows("SELECT id FROM meeting_results WHERE calendar_meeting_id=ANY($1::uuid[]) AND parent_result_id IS NULL ORDER BY CASE origin_type WHEN 'mts_transcript' THEN 0 ELSE 1 END, starts_at DESC LIMIT 1", q.calendarMeetingGroup(id))
	var resultID any
	needsSummarySend := false
	resultHasSummary := false
	resultSendStatus := "NOT_SENT"
	if len(linked) > 0 {
		resultID = linked[0]["id"]
		result := q.get("meeting_results", resultID)
		q.resultMailState(result)
		needsSummarySend = boolean(result, "needs_summary_send")
		resultHasSummary = str(result, "summary") != ""
		resultSendStatus = str(result, "send_status")
	}
	fingerprint := hash([]any{m["title"], m["starts_at"], m["ends_at"], m["status"], m["organizer"], m["attendees"], m["source_event_id"], m["mts_link_keys"]})
	q.exec(`INSERT INTO meeting_contexts (meeting_id,status,"references",meeting_fingerprint) VALUES ($1,'NOT_REQUESTED','[]',$2) ON CONFLICT(meeting_id) DO NOTHING`, id, fingerprint)
	q.exec("UPDATE meeting_contexts SET meeting_fingerprint=$2,status='NOT_REQUESTED',input_fingerprint=NULL,generation=NULL,next_refresh_at=NULL,notify_after=NULL,error=NULL,updated_at=now() WHERE meeting_id=$1 AND meeting_fingerprint<>$2", id, fingerprint)
	ended := timestamp(m["ends_at"]) != nil && !timestamp(m["ends_at"]).After(time.Now())
	cancelled := m["status"] == "CANCELLED"
	if refresh && !ended && !cancelled {
		q.exec("UPDATE meeting_contexts SET requested_at=coalesce(requested_at,now()),status=CASE WHEN status='PROCESSING' THEN status ELSE 'PENDING' END,next_refresh_at=NULL,error=NULL,input_fingerprint=NULL,notify_after=NULL,updated_at=now() WHERE meeting_id=$1", id)
	}
	row := q.one("SELECT * FROM meeting_contexts WHERE meeting_id=$1", id)
	status := row["status"]
	if cancelled {
		status = "CANCELLED"
	} else if ended {
		status = "ENDED"
	}
	return M{"meeting": project("MeetingRead", m), "meeting_result_id": resultID, "meeting_result_has_summary": resultHasSummary, "meeting_result_send_status": resultSendStatus, "needs_summary_send": needsSummarySend, "status": status, "summary": row["summary"], "references": row["references"], "generated_at": row["generated_at"], "error": row["error"], "stale": row["summary"] != nil && row["input_fingerprint"] == nil}
}
func (q *request) resultRead(m M, detail bool) M {
	if id := str(m, "calendar_meeting_id"); id != "" {
		m["calendar_meeting_id"] = q.canonicalCalendarMeetingID(id)
	}
	if m["calendar_meeting_id"] != nil {
		meeting := q.get("meetings", str(m, "calendar_meeting_id"))
		m["title"] = meeting["title"]
		m["starts_at"] = meeting["starts_at"]
		m["ends_at"] = meeting["ends_at"]
		m["time_basis"] = "session"
	}
	children := q.rows("SELECT r.*,e.author,e.occurred_at,e.participants,coalesce(s.label,r.source_id) AS source_label FROM meeting_results r JOIN communication_events e ON e.id=r.source_event_id LEFT JOIN communication_sources s ON s.id=r.source_id WHERE parent_result_id=$1 ORDER BY e.occurred_at", m["id"])
	for _, key := range []string{"decisions", "agreements"} {
		values := stringsArray(m[key])
		seen := map[string]bool{}
		out := []string{}
		for _, child := range children {
			values = append(values, stringsArray(child[key])...)
		}
		for _, value := range values {
			normalized := strings.ToLower(clean(value))
			if normalized != "" && !seen[normalized] {
				seen[normalized] = true
				out = append(out, value)
			}
		}
		m[key] = out
	}
	m["supplement_count"] = len(children)
	m["time_known"] = m["origin_type"] != "email_followup" || m["calendar_meeting_id"] != nil
	if m["time_basis"] == nil {
		m["time_basis"] = "session"
	}
	if m["calendar_meeting_id"] == nil && obj(obj(m, "raw_headers"), "MTS-Link")["time_basis"] == "transcript" {
		m["time_basis"] = "transcript"
	}
	summary := str(m, "summary")
	if summary == "" {
		for _, child := range children {
			if str(child, "summary") != "" {
				summary = str(child, "summary")
				break
			}
		}
	}
	if summary == "" {
		summary = "Резюме не сформировано"
	}
	values := stringsArray(m["agreements"])
	if len(values) == 0 {
		values = stringsArray(m["decisions"])
	}
	if len(values) > 0 {
		summary = strings.Join(values[:min(3, len(values))], " • ")
	}
	m["brief_summary"] = bounded(clean(summary), 360)
	q.resultMailState(m)
	if !detail {
		return project("MeetingResultRead", m)
	}
	if m["parent_result_id"] == nil {
		important := objectImportant(m)
		if m["manual_important"] == nil {
			important = important || slices.ContainsFunc(children, objectImportant)
		}
		m["important"] = important
	}
	participants := []any{}
	if m["calendar_meeting_id"] != nil {
		meeting := q.get("meetings", m["calendar_meeting_id"])
		if meeting["organizer"] != nil {
			participants = append(participants, meeting["organizer"])
		}
		if a, ok := meeting["attendees"].([]any); ok {
			participants = append(participants, a...)
		}
	}
	if a, ok := m["participants"].([]any); ok {
		participants = append(participants, a...)
	}
	for _, c := range children {
		if a, ok := c["participants"].([]any); ok {
			participants = append(participants, a...)
		}
	}
	unique := []any{}
	seen := map[string]bool{}
	for _, p := range participants {
		v, ok := displayMeetingPerson(q.enrichLocalDirectoryPerson(str(m, "source_id"), meetingPerson(p)))
		if !ok {
			continue
		}
		key := str(v, "address")
		if key == "" {
			key = str(v, "external_id")
		}
		if key == "" {
			key = str(v, "name")
		}
		key = strings.ToLower(key)
		if key != "" && !seen[key] {
			seen[key] = true
			unique = append(unique, v)
		}
	}
	m["participants"] = unique
	summaries := []M{}
	if m["origin_type"] == "email_followup" {
		children = append([]M{m}, children...)
	}
	for _, c := range children {
		if c["origin_type"] == "email_followup" {
			c["occurred_at"] = c["occurred_at"]
			if c["occurred_at"] == nil {
				c["occurred_at"] = c["received_at"]
			}
			if c["summary"] == nil {
				c["summary"] = "Резюме не сформировано"
			}
			summaries = append(summaries, project("ParticipantMeetingSummary", c))
		}
	}
	m["participant_summaries"] = summaries
	read := project("MeetingResultDetail", m)
	if m["parent_result_id"] != nil {
		delete(read, "important")
	}
	return read
}
func (s *Server) archiveRoutes() {
	s.route("GET /api/v1/threads", false, func(q *request) any {
		offset, limit, query := q.pagination()
		rows := q.rows("SELECT t.*,coalesce(s.label,t.source_id) AS source_label FROM conversation_threads t LEFT JOIN communication_sources s ON s.id=t.source_id WHERE EXISTS (SELECT 1 FROM communication_events e WHERE e.source_id=t.source_id AND e.thread_external_id=t.thread_external_id AND "+visibleEvent+") AND ($1='' OR "+searchClause("t", "$1")+") ORDER BY t.last_event_at DESC,t.id DESC OFFSET $2 LIMIT $3", query, offset, limit+1)
		out := []M{}
		for _, r := range rows {
			out = append(out, project("ConversationThreadRead", r))
		}
		return page(out, offset, limit)
	})
	s.route("GET /api/v1/threads/{id}", false, func(q *request) any {
		m := q.one("SELECT t.*,coalesce(s.label,t.source_id) AS source_label FROM conversation_threads t LEFT JOIN communication_sources s ON s.id=t.source_id WHERE t.id=$1", q.id("id"))
		offset := q.paramInt("events_offset", 0, 0, 2147483647)
		limit := q.paramInt("events_limit", 100, 1, 100)
		condition := "e.source_id=$1 AND e.thread_external_id=$2 AND " + visibleEvent
		events := q.rows("SELECT * FROM communication_events e WHERE "+condition+" ORDER BY e.occurred_at DESC,e.id DESC OFFSET $3 LIMIT $4", m["source_id"], m["thread_external_id"], offset, limit)
		out := []M{}
		for _, e := range events {
			e["preview"] = bounded(str(e, "body"), 1000)
			out = append(out, project("ConversationEventRead", e))
		}
		m["event_count"] = q.one("SELECT count(*) AS n FROM communication_events e WHERE "+condition, m["source_id"], m["thread_external_id"])["n"]
		m["events"] = out
		m["has_more_events"] = num(m, "event_count") > float64(offset+limit)
		m["events_offset"] = offset
		m["events_limit"] = limit
		return project("ConversationThreadDetail", chatSummaryPresentation(m))
	})
	s.route("GET /api/v1/meetings", false, func(q *request) any {
		offset, limit, query := q.pagination()
		history := q.r.URL.Query().Get("history") == "1"
		linkSearch := q.r.URL.Query().Get("scope") == "all"
		condition, order := "m.ends_at>now() AND ", "m.starts_at,m.id"
		if linkSearch {
			condition, order = "", "abs(extract(epoch from (m.starts_at-now()))),m.id"
		} else if history {
			condition, order = "m.starts_at<=now() AND ", "m.starts_at DESC,m.id DESC"
		}
		search := searchClause("m", "$1")
		if linkSearch {
			search = "NOT EXISTS (SELECT 1 FROM regexp_split_to_table(lower($1), '[^[:alnum:]]+') AS fragment WHERE fragment<>'' AND position(fragment in lower(m.title))=0) OR " + search
		}
		sql := "SELECT m.*,s.label AS source_label FROM meetings m LEFT JOIN communication_sources s ON s.id=m.source_id WHERE " + condition + "m.status<>'CANCELLED' AND NOT(m.id=ANY($4::uuid[])) AND ($1='' OR " + search + ") ORDER BY " + order + " OFFSET $2 LIMIT $3"
		out := []M{}
		hidden := q.hiddenCalendarMeetingIDs()
		own, visibleOffset := q.ownMeetingAddresses(), 0
		for rawOffset := 0; len(out) <= limit; {
			rows := q.rows(sql, query, rawOffset, 200, hidden)
			if len(rows) == 0 {
				break
			}
			rawOffset += len(rows)
			for _, meeting := range rows {
				m, visible := meetingForDisplay(q.enrichDirectoryMeeting(meeting), own)
				if !visible {
					continue
				}
				if visibleOffset < offset {
					visibleOffset++
					continue
				}
				out = append(out, project("MeetingRead", m))
				if len(out) > limit {
					break
				}
			}
			if len(rows) < 200 {
				break
			}
		}
		return page(out, offset, limit)
	})
	s.route("GET /api/v1/meetings/{id}/context", true, func(q *request) any { return q.meetingContext(q.id("id"), false) })
	s.route("POST /api/v1/meetings/{id}/context/refresh", true, func(q *request) any { return q.meetingContext(q.id("id"), true) })
	const resultStart = "coalesce(cm.starts_at,r.starts_at)"
	const resultKnownDate = "(cm.id IS NOT NULL OR r.origin_type<>'email_followup')"
	const resultMeetings = " FROM meeting_results r LEFT JOIN meetings cm ON cm.id=r.calendar_meeting_id"
	const resultVisible = " WHERE r.parent_result_id IS NULL AND " + resultStart + "<=now()"
	const resultSQL = "SELECT r.*,e.analysis_state,e.raw_headers,e.occurred_at AS received_at,e.author,e.participants,coalesce(s.label,r.source_id) AS source_label" +
		resultMeetings + " JOIN communication_events e ON e.id=r.source_event_id LEFT JOIN communication_sources s ON s.id=r.source_id" + resultVisible
	s.route("GET /api/v1/meeting-results/calendar", false, func(q *request) any {
		month := q.resultCalendarDate("month", "2006-01")
		days := []string{}
		for _, row := range q.rows("SELECT DISTINCT to_char("+resultStart+" AT TIME ZONE $3,'YYYY-MM-DD') AS day"+resultMeetings+resultVisible+
			" AND "+resultKnownDate+" AND "+resultStart+">=$1 AND "+resultStart+"<$2 ORDER BY day", month, month.AddDate(0, 1, 0), month.Location().String()) {
			days = append(days, str(row, "day"))
		}
		return days
	})
	s.route("GET /api/v1/meeting-results", false, func(q *request) any {
		offset, limit, query := q.pagination()
		sql := resultSQL + " AND ($1='' OR " + searchClause("r", "$1") + " OR " + searchClause("cm", "$1") + " OR EXISTS(SELECT 1 FROM meeting_results c WHERE c.parent_result_id=r.id AND " + searchClause("c", "$1") + "))"
		args := []any{query, offset, limit + 1}
		if q.r.URL.Query().Get("day") != "" {
			day := q.resultCalendarDate("day", "2006-01-02")
			sql += " AND " + resultKnownDate + " AND " + resultStart + ">=$4 AND " + resultStart + "<$5"
			args = append(args, day, day.AddDate(0, 0, 1))
		}
		rows := q.rows(sql+" ORDER BY "+resultStart+" DESC,r.id DESC OFFSET $2 LIMIT $3", args...)
		out := []M{}
		for _, r := range rows {
			out = append(out, q.resultRead(r, false))
		}
		return page(out, offset, limit)
	})
	s.route("GET /api/v1/meeting-results/{id}", false, func(q *request) any { return q.resultRead(q.one(resultSQL+" AND r.id=$1", q.id("id")), true) })
	s.route("PATCH /api/v1/meeting-results/{id}", true, func(q *request) any {
		id := q.id("id")
		result := q.one("SELECT * FROM meeting_results WHERE id=$1 FOR UPDATE", id)
		body := q.body()
		if len(body) != 3 {
			fail(422, "Expected summary, decisions and agreements")
		}
		summary, ok := body["summary"].(string)
		if !ok || len([]rune(summary)) > 30000 || strings.ContainsRune(summary, 0) {
			fail(422, "Invalid summary")
		}
		for _, field := range []string{"decisions", "agreements"} {
			items, ok := body[field].([]any)
			if !ok || len(items) > 100 {
				fail(422, "Invalid "+field)
			}
			for _, item := range items {
				value, ok := item.(string)
				if !ok || len([]rune(value)) > 2000 || strings.ContainsRune(value, 0) {
					fail(422, "Invalid "+field)
				}
			}
		}
		if summary != str(result, "summary") || hash(body["decisions"]) != hash(result["decisions"]) || hash(body["agreements"]) != hash(result["agreements"]) {
			q.exec("UPDATE meeting_result_mailings SET status='CANCELLED' WHERE result_id=$1 AND status='PENDING'", id)
			q.update("meeting_results", id, M{"summary": summary, "decisions": body["decisions"], "agreements": body["agreements"], "edited_at": time.Now().UTC(), "edit_revision": int(num(result, "edit_revision")) + 1})
		}
		return q.resultRead(q.one(resultSQL+" AND r.id=$1", id), true)
	})
	s.route("POST /api/v1/meeting-results/{id}/send", true, func(q *request) any {
		id := q.id("id")
		result := q.one("SELECT * FROM meeting_results WHERE id=$1 FOR UPDATE", id)
		run := q.workflowStartResultSummaryAction(result)
		return M{"id": run["id"], "status": "PENDING", "requested_at": run["created_at"]}
	})
	s.route("PUT /api/v1/meeting-results/{id}/calendar-meeting", true, func(q *request) any {
		id := q.id("id")
		result := q.get("meeting_results", id)
		if result["origin_type"] != "email_followup" && result["origin_type"] != "mts_transcript" {
			fail(409, "Only meeting results can be linked manually")
		}
		body := q.body()
		if len(body) != 1 {
			fail(422, "Expected meeting_id")
		}
		var meetingID any
		update := M{"calendar_meeting_id": nil, "calendar_link_manual": true, "parent_result_id": nil}
		if raw := body["meeting_id"]; raw != nil {
			value, ok := raw.(string)
			if !ok || !validUUID(value) {
				fail(422, "Invalid meeting ID")
			}
			meeting := q.get("meetings", value)
			if meeting["status"] == "CANCELLED" || timestamp(meeting["starts_at"]).After(time.Now()) {
				fail(409, "Only a past, non-cancelled meeting can be linked")
			}
			meetingID = value
			update["calendar_meeting_id"] = value
			if result["origin_type"] == "email_followup" {
				update["starts_at"] = meeting["starts_at"]
				update["ends_at"] = meeting["ends_at"]
			}
		} else {
			if result["origin_type"] == "email_followup" {
				event := q.get("communication_events", result["source_event_id"])
				update["starts_at"] = event["occurred_at"]
				update["ends_at"] = event["occurred_at"]
			}
		}
		if result["calendar_meeting_id"] != meetingID {
			q.exec("UPDATE meeting_result_mailings SET status='CANCELLED' WHERE result_id=$1 AND status='PENDING'", id)
			update["edited_at"] = time.Now().UTC()
			update["edit_revision"] = int(num(result, "edit_revision")) + 1
		}
		q.update("meeting_results", id, update)
		q.consolidateResults()
		return M{"calendar_meeting_id": meetingID, "calendar_link_manual": true}
	})
}
