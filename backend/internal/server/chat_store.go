package server

func (q *request) updateChatRequest(id any, values M) M {
	current := q.one("SELECT control_state FROM chat_requests WHERE id=$1 FOR NO KEY UPDATE", id)
	if current["control_state"] == "CANCELLED" {
		fail(409, "Execution was cancelled")
	}
	row := q.update("chat_requests", id, values)
	q.historyEvent(id, "chat.update", values)
	if values["status"] == "COMPLETED" {
		q.chatSaveArtifactSnapshot(row)
		q.notifications = append(q.notifications, [2]string{"CHAT_RESPONSE_READY", str(row, "id")})
	}
	return row
}
