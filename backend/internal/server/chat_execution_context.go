package server

const chatExecutionContextKind = "chat_execution_context"

// Publish the final working state, not a summary reconstructed from dialogue.
// A text-only reply must not replace the last state that produced a result.
func (q *request) chatSaveExecutionContext(original, context M) {
	if !validUUID(str(original, "id")) {
		return
	}
	agent, artifact := obj(context, "tool_agent"), obj(context, "artifact_pipeline")
	steps := chatConfirmedSteps(agent)
	document := pick(obj(artifact, "document"), "id", "revision", "file_id", "context_id", "context_revision", "title", "media_type")
	if len(steps) == 0 && len(document) == 0 {
		return
	}
	request := q.one("SELECT session_id,created_at FROM chat_requests WHERE id=$1", original["id"])
	session := str(request, "session_id")
	if !validUUID(session) {
		return
	}
	q.one("SELECT id FROM chat_sessions WHERE id=$1 FOR NO KEY UPDATE", session)
	value := M{"kind": chatExecutionContextKind, "request_id": original["id"],
		"goal": obj(agent, "understanding")["goal"], "confirmed_steps": steps, "document": document}
	if value["goal"] == nil {
		value["goal"] = obj(artifact, "semantic_plan")["goal"]
	}
	rows := q.rows("SELECT id,value FROM chat_context_items WHERE session_id=$1 AND value->>'kind'=$2", session, chatExecutionContextKind)
	if len(rows) == 0 {
		q.exec("INSERT INTO chat_context_items(id,session_id,title,value) VALUES($1,$2,$3,$4)", newID(), session, "Последний подтверждённый результат разговора", workflowJSON(value))
		return
	}
	previous := rows[0]
	if hash(value) == hash(previous["value"]) {
		return
	}
	q.exec(`UPDATE chat_context_items i SET value=$2,revision=revision+1,updated_at=now()
 WHERE i.id=$1 AND NOT EXISTS (SELECT FROM chat_requests r
 WHERE r.id::text=i.value->>'request_id' AND (r.created_at,r.id)>($3::timestamptz,$4::uuid))`,
		previous["id"], workflowJSON(value), request["created_at"], original["id"])
}

func (q *request) chatExecutionContext(original M) M {
	if !validUUID(str(original, "id")) {
		return nil
	}
	rows := q.rows(`SELECT i.id,i.revision,i.value,source.context_valid FROM chat_context_items i
 JOIN chat_requests source ON source.id::text=i.value->>'request_id' AND source.session_id=i.session_id
 JOIN chat_requests current ON current.session_id=i.session_id
 WHERE current.id=$1 AND i.value->>'kind'=$2 AND (source.created_at,source.id)<(current.created_at,current.id)
 ORDER BY i.updated_at DESC LIMIT 1`, original["id"], chatExecutionContextKind)
	if len(rows) == 0 {
		return nil
	}
	value := workflowClone(obj(rows[0], "value"))
	delete(value, "kind")
	value["context_ref"] = pick(rows[0], "id", "revision")
	if !boolean(rows[0], "context_valid") {
		// Files and document pointers are separately scoped to this session.
		// Do not use prior claims about sources after their context has expired.
		delete(value, "confirmed_steps")
		value["source_context_stale"] = true
	}
	return value
}
