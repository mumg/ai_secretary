package server

func (q *request) enqueueChatRequest(m M) M {
	validateChat(m)
	m["object_context"] = M{}
	attachments := q.chatRequestFiles(m, str(m, "session_id"))

	if m["session_id"] != nil {
		textField(m, "session_id", 36, 36, true)
		session := q.chatSession(str(m, "session_id"))
		m["tag_ids"], m["all_projects"], m["history"] = session["tag_ids"], session["all_projects"], []any{}
		m["object_context"] = q.chatScopedObjectPage(str(session, "context_type"), str(session, "context_id"), m, 0, 30)
		title := str(session, "title")
		if title == "Новый чат" {
			title = bounded(str(m, "query"), 80)
		}
		q.update("chat_sessions", session["id"], M{"title": title})
		// The single composer also carries corrections and decisions for an
		// unfinished process, including a paused one.
		for _, active := range q.rows(`SELECT * FROM chat_requests WHERE session_id=$1 AND (status='PROCESSING' OR (status='PENDING' AND control_state IN ('PAUSED','INPUT_PENDING'))) ORDER BY created_at DESC LIMIT 1 FOR UPDATE`, session["id"]) {
			files := workflowRecords(active["attachments"])
			for _, file := range attachments {
				if !slicesContainsFile(files, str(file, "id")) {
					files = append(files, file)
				}
			}
			if len(files) > 20 {
				fail(413, "The active request already has 20 attachments")
			}
			q.exec("UPDATE chat_requests SET attachments=$2 WHERE id=$1", active["id"], workflowJSON(files))
			q.grantSystemDiagnostics("chat:" + str(active, "id"))
			if len(attachments) > 0 {
				q.historyEvent(active["id"], "user.attachments", attachments)
			}
			q.chatMessage(str(active, "id"), str(m, "query"))
			q.status = 202
			return q.chatRequestRead(q.get("chat_requests", str(active, "id")))
		}

	} else {
		q.discardInvalidChatHistory(m)
	}
	m["debug"] = false
	q.status = 202
	row := q.insert("chat_requests", pick(m, "query", "history", "tag_ids", "all_projects", "session_id", "debug"))
	q.historySession = str(row, "session_id")
	q.historyEvent(row["id"], "user.message", M{"query": m["query"], "history": m["history"], "attachments": attachments, "object_context": m["object_context"], "tag_ids": m["tag_ids"], "all_projects": m["all_projects"]})
	q.grantSystemDiagnostics("chat:" + str(row, "id"))
	q.exec("UPDATE chat_requests SET attachments=$2 WHERE id=$1", row["id"], workflowJSON(attachments))
	row["attachments"] = attachments
	q.exec(`UPDATE chat_requests SET object_context=$2 WHERE id=$1`, row["id"], workflowJSON(m["object_context"]))
	q.exec("INSERT INTO chat_request_live(request_id) VALUES($1)", row["id"])
	q.exec("SELECT pg_notify('improver_processing_wake','')")
	return q.chatRequestRead(row)
}
