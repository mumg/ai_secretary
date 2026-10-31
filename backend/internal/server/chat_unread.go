package server

// Keep acknowledgements tied to the version actually displayed. A late receipt
// for an older answer must not hide a result produced after a resume or retry.
const unreadChatResult = "status IN ('COMPLETED','FAILED') AND result_revision > read_revision"

func (s *Server) chatUnreadRoutes() {
	s.route("PUT /api/v1/chat/requests/{id}/viewed", true, func(q *request) any {
		id := q.id("id")
		body := q.body()
		revision := num(body, "result_revision")
		if revision < 1 || revision > 2147483647 || revision != float64(int64(revision)) {
			fail(422, "Invalid result revision")
		}
		q.get("chat_requests", id)
		q.exec(`UPDATE chat_requests SET read_revision=GREATEST(read_revision,$2)
 WHERE id=$1 AND result_revision >= $2 AND read_revision < $2`, id, int64(revision))
		return M{"request": pick(q.get("chat_requests", id), "id", "result_revision", "read_revision"), "new_counts": q.newObjectCounts()}
	})
}
