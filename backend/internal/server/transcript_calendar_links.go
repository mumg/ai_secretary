package server

// Rotate a bounded scan per source so unresolved/ambiguous old records cannot
// starve later transcripts. Repeating the scan also picks up calendar changes.
func (q *request) linkUnmatchedTranscripts() {
	sources := q.rows(`SELECT DISTINCT source_id FROM meeting_results WHERE origin_type='mts_transcript' AND calendar_meeting_id IS NULL AND NOT calendar_link_manual ORDER BY source_id`)
	if len(sources) == 0 {
		return
	}
	candidates := q.calendarCandidates()
	changed := false
	const cursorKey = "transcript-calendar-links:v1"
	for _, source := range sources {
		id := str(source, "source_id")
		cursor := q.cursor(id, cursorKey)
		if !validUUID(cursor) {
			cursor = ""
		}
		rows := q.rows(`SELECT * FROM meeting_results WHERE source_id=$1 AND origin_type='mts_transcript'
 AND calendar_meeting_id IS NULL AND NOT calendar_link_manual AND ($2='' OR id>NULLIF($2,'')::uuid)
 ORDER BY id LIMIT 100`, id, cursor)
		if len(rows) == 0 {
			if cursor != "" {
				q.setCursor(id, cursorKey, "")
			}
			continue
		}
		for _, result := range rows {
			event := M{"id": result["source_event_id"]}
			if q.linkTranscriptCalendar(result, event, candidates, false) {
				changed = true
			}
		}
		q.setCursor(id, cursorKey, str(rows[len(rows)-1], "id"))
	}
	if changed {
		q.consolidateResults()
	}
}
