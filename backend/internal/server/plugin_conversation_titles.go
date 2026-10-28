package server

// Plugins own the wording of their conversation titles. The host only stores
// source-scoped metadata; no source-specific naming or inflection occurs here.
func (q *request) pluginConversationTitles(source string, value any) int {
	items, ok := value.([]any)
	if !ok || len(items) > 100 {
		fail(422, "Invalid conversation titles")
	}
	seen := map[string]bool{}
	renamed := 0
	for _, value := range items {
		raw, ok := value.(map[string]any)
		if !ok {
			fail(422, "Invalid conversation title")
		}
		item := M(raw)
		textField(item, "thread_external_id", 1, 512, true)
		textField(item, "title", 1, 2000, true)
		key, title := str(item, "thread_external_id"), str(item, "title")
		if seen[key] {
			fail(422, "Duplicate conversation title")
		}
		seen[key] = true
		// Avoid taking locks away from running analysis. Skipped rows are refreshed
		// on the plugin's next synchronization; messages and cursors are not replayed.
		rows := q.rows(`SELECT id,title FROM conversation_threads WHERE source_id=$1 AND thread_external_id=$2 FOR NO KEY UPDATE SKIP LOCKED`, source, key)
		if len(rows) == 0 {
			continue
		}
		q.exec(`WITH available AS (SELECT id FROM communication_events WHERE source_id=$1 AND thread_external_id=$2 AND subject IS DISTINCT FROM $3 FOR NO KEY UPDATE SKIP LOCKED) UPDATE communication_events e SET subject=$3 FROM available a WHERE e.id=a.id`, source, key, title)
		if str(rows[0], "title") != title {
			q.exec(`UPDATE conversation_threads SET title=$2,updated_at=now() WHERE id=$1`, rows[0]["id"], title)
			renamed++
		}
	}
	return renamed
}
