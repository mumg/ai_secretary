package server

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/contracts"
)

// Meeting transcripts are a separate plugin capability: ordinary conversation
// ingestion cannot create the meeting result used by calendar linking and
// meeting analysis.
func (s *Server) pluginMeetingRoutes() {
	s.route("POST /api/v1/plugins/{plugin}/meetings:batch", true, func(q *request) any {
		plugin, raw := q.signedPlugin(pluginMeetingWrite)
		var payload struct {
			Transcripts []M `json:"transcripts"`
		}
		if json.Unmarshal(raw, &payload) != nil || len(payload.Transcripts) == 0 || len(payload.Transcripts) > 30 {
			fail(422, "Invalid transcript batch")
		}
		var requestBody M
		if json.Unmarshal(raw, &requestBody) != nil || contracts.ValidateRequest(q.r.Pattern, requestBody) != nil {
			fail(422, "Transcript batch does not match the API schema")
		}
		sourceID := str(plugin, "source_id")
		created, unchanged := 0, 0
		seen := map[string]bool{}
		for _, item := range payload.Transcripts {
			for key, limit := range map[string]int{"transcript_id": 128, "event_session_id": 128, "activity_session_id": 128,
				"event_id": 128, "title": 500, "owner_name": 500, "meeting_url": 4000, "status": 64,
				"visibility": 64, "time_basis": 32} {
				textField(item, key, 0, limit, false)
			}
			textField(item, "body", 1, 31<<20, true)
			for _, key := range []string{"starts_at", "ends_at", "occurred_at"} {
				dateField(item, key, true)
			}
			transcriptID := strings.TrimSpace(str(item, "transcript_id"))
			sessionID := strings.TrimSpace(str(item, "event_session_id"))
			start, end := timestamp(item["starts_at"]), timestamp(item["ends_at"])
			if transcriptID == "" || sessionID == "" || seen[transcriptID] || start == nil || end == nil || !end.After(*start) {
				fail(422, "Invalid transcript identity or time range")
			}
			seen[transcriptID] = true
			participants := item["participants"]
			if participants == nil {
				participants = []any{}
			}
			people, ok := participants.([]any)
			if !ok || len(people) > 200 {
				fail(422, "Invalid transcript participants")
			}
			for _, person := range people {
				member, ok := person.(map[string]any)
				if !ok || len(member) > 3 {
					fail(422, "Invalid transcript participant")
				}
				for key, value := range member {
					if key != "name" && key != "role" && key != "external_id" {
						fail(422, "Invalid transcript participant field")
					}
					if text, ok := value.(string); !ok || len(text) > 512 {
						fail(422, "Invalid transcript participant value")
					}
				}
			}
			external := "transcript:" + transcriptID
			if existing := q.rows("SELECT * FROM communication_events WHERE source_id=$1 AND external_id=$2 FOR UPDATE", sourceID, external); len(existing) > 0 {
				if existing[0]["event_type"] != "meeting_transcript" {
					fail(409, "Transcript external ID belongs to another event")
				}
				// Preserve analysis and previously linked calendar results on replay.
				if eventID := str(item, "event_id"); eventID != "" {
					headers := obj(existing[0], "raw_headers")
					mts := obj(headers, "MTS-Link")
					if str(mts, "event_id") != eventID {
						mts["event_id"] = eventID
						headers["MTS-Link"] = mts
						event := q.update("communication_events", existing[0]["id"], M{"raw_headers": headers})
						for _, result := range q.rows("SELECT * FROM meeting_results WHERE source_event_id=$1", existing[0]["id"]) {
							keys := setOf(stringsArray(result["mts_link_keys"]))
							keys["id:"+strings.ToLower(eventID)] = true
							result = q.update("meeting_results", result["id"], M{"mts_link_keys": keys.sorted()})
							q.linkTranscript(result, event, q.calendarCandidates())
						}
					}
				}
				unchanged++
				continue
			}
			title := str(item, "title")
			if title == "" {
				title = "Результаты встречи"
			}
			status := str(item, "status")
			if status == "" {
				status = "ready"
			}
			body := str(item, "body")
			link := str(item, "meeting_url")
			activity := str(item, "activity_session_id")
			keys := q.mtsReferenceKeys([]string{link}, sessionID, activity, str(item, "event_id"))
			header := M{"transcript_id": transcriptID, "event_session_id": sessionID,
				"activity_session_id": activity, "event_id": item["event_id"], "status": status,
				"visibility": item["visibility"], "is_published": item["is_published"],
				"structured_utterances_only": true, "time_basis": item["time_basis"]}
			event := q.createEvent(M{"source_id": sourceID, "source_type": "plugin",
				"external_id": external, "event_type": "meeting_transcript", "direction": "INCOMING",
				"thread_external_id": "mts-link:" + sessionID, "subject": title, "author": item["owner_name"],
				"participants": participants, "occurred_at": item["occurred_at"], "body": body,
				"source_url": link, "raw_headers": M{"MTS-Link": header},
				"content_hash": fmt.Sprintf("%x", sha256.Sum256([]byte(body)))})
			result := q.insert("meeting_results", M{"source_id": sourceID, "transcript_id": transcriptID,
				"event_session_id": sessionID, "activity_session_id": activity, "source_event_id": event["id"],
				"origin_type": "mts_transcript", "title": title, "starts_at": *start, "ends_at": *end,
				"owner_name": item["owner_name"], "meeting_url": link, "mts_link_keys": keys,
				"transcript_status": status, "auto_send_eligible": str(obj(q.settings(), "meeting_results"), "automation") != "none"})
			q.workflowEmit("meeting_result.created", result)
			created++
		}
		q.update("communication_sources", sourceID, M{"last_sync_at": time.Now().UTC(), "last_error": nil, "sync_failure_count": 0})
		q.status = http.StatusOK
		return M{"source_id": sourceID, "created": created, "unchanged": unchanged}
	})
}
