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
		calendar := q.calendarCandidates()
		created, updated, unchanged := 0, 0, 0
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
			utterances := array(item["utterances"])
			if len(utterances) > 10000 {
				fail(422, "Too many transcript utterances")
			}
			for _, value := range utterances {
				record, ok := value.(map[string]any)
				if !ok {
					fail(422, "Invalid utterance")
				}
				textField(record, "text", 1, 31<<20, true)
				textField(record, "speaker_name", 0, 512, true)
				textField(record, "speaker_id", 0, 512, true)
				if record["spoken_at"] != nil {
					dateField(record, "spoken_at", true)
				}
			}
			external := "transcript:" + transcriptID
			body := str(item, "body")
			bodyHash := fmt.Sprintf("%x", sha256.Sum256([]byte(body)))
			title := str(item, "title")
			if title == "" {
				title = "Результаты встречи"
			}
			if existing := q.rows("SELECT * FROM communication_events WHERE source_id=$1 AND external_id=$2 FOR UPDATE", sourceID, external); len(existing) > 0 {
				if existing[0]["event_type"] != "meeting_transcript" {
					fail(409, "Transcript external ID belongs to another event")
				}
				// Preserve analysis and linked results on replay. A changed source
				// transcript gets a new immutable correction snapshot and analysis.
				if str(existing[0], "body") != body {
					q.exec(`UPDATE communication_events SET body=$2,content_hash=$3,subject=$4,participants=$5,
						analysis_state='PENDING',analysis_error=NULL,next_analysis_at=NULL,analyzed_at=NULL,
						wf_run_id=NULL,updated_at=now() WHERE id=$1`, existing[0]["id"], body, bodyHash,
						title, must(json.Marshal(participants)))
					q.exec(`UPDATE meeting_results SET summary=NULL,analyzed_at=NULL,updated_at=now()
						WHERE source_event_id=$1 AND edited_at IS NULL`, existing[0]["id"])
					updated++
				} else {
					unchanged++
				}
				if item["utterances"] != nil {
					q.storeTranscriptUtterances(existing[0]["id"], bodyHash, utterances)
				}
				if eventID := str(item, "event_id"); eventID != "" {
					headers := obj(existing[0], "raw_headers")
					mts := obj(headers, "MTS-Link")
					if str(mts, "event_id") != eventID {
						mts["event_id"] = eventID
						headers["MTS-Link"] = mts
						q.update("communication_events", existing[0]["id"], M{"raw_headers": headers})
						for _, result := range q.rows("SELECT * FROM meeting_results WHERE source_event_id=$1", existing[0]["id"]) {
							keys := setOf(stringsArray(result["mts_link_keys"]))
							keys["id:"+strings.ToLower(eventID)] = true
							q.update("meeting_results", result["id"], M{"mts_link_keys": keys.sorted()})
						}
					}
				}
				event := q.get("communication_events", existing[0]["id"])
				for _, result := range q.rows("SELECT * FROM meeting_results WHERE source_event_id=$1", event["id"]) {
					q.linkTranscriptCalendar(result, event, calendar, false)
				}
				continue
			}
			status := str(item, "status")
			if status == "" {
				status = "ready"
			}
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
				"content_hash": bodyHash})
			if item["utterances"] != nil {
				q.storeTranscriptUtterances(event["id"], bodyHash, utterances)
			}
			result := q.insert("meeting_results", M{"source_id": sourceID, "transcript_id": transcriptID,
				"event_session_id": sessionID, "activity_session_id": activity, "source_event_id": event["id"],
				"origin_type": "mts_transcript", "title": title, "starts_at": *start, "ends_at": *end,
				"owner_name": item["owner_name"], "meeting_url": link, "mts_link_keys": keys,
				"transcript_status": status, "auto_send_eligible": str(obj(q.settings(), "meeting_results"), "automation") != "none"})
			q.linkTranscriptCalendar(result, event, calendar, false)
			q.workflowEmit("meeting_result.created", q.get("meeting_results", result["id"]))
			created++
		}
		q.update("communication_sources", sourceID, M{"last_sync_at": time.Now().UTC(), "last_error": nil, "sync_failure_count": 0})
		q.status = http.StatusOK
		return M{"source_id": sourceID, "created": created, "updated": updated, "unchanged": unchanged}
	})
}

func (q *request) storeTranscriptUtterances(eventID any, hash string, utterances []any) {
	for i, value := range utterances {
		item := value.(map[string]any)
		q.exec(`INSERT INTO transcript_utterances(event_id,original_hash,ordinal,text,speaker_id,speaker_name,spoken_at)
			VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(event_id,original_hash,ordinal)
			DO UPDATE SET text=excluded.text,speaker_id=excluded.speaker_id,
			speaker_name=excluded.speaker_name,spoken_at=excluded.spoken_at`, eventID, hash, i,
			item["text"], item["speaker_id"], item["speaker_name"], item["spoken_at"])
	}
	q.exec(`DELETE FROM transcript_utterances WHERE event_id=$1 AND original_hash=$2 AND ordinal>=$3`,
		eventID, hash, len(utterances))
}
