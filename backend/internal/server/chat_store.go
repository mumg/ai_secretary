package server

func (q *request) updateChatRequest(id any, values M) M {
	row := q.update("chat_requests", id, values)
	if values["status"] == "COMPLETED" {
		q.notifications = append(q.notifications, [2]string{"CHAT_RESPONSE_READY", str(row, "id")})
	}
	return row
}
