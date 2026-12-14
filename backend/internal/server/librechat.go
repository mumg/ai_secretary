package server

import "net/url"

func (q *request) libreChatStatus(row M) M {
	session := str(row, "bound_session")
	state := q.chatWorkState(row)
	q.chatPublicFailureFields(row)
	messages := []string{}
	for _, message := range q.rows(`SELECT title FROM chat_activity
WHERE request_id=$1 AND kind IN ('assistant','pause') ORDER BY id`, row["id"]) {
		if text := q.chatPublicFailureText(str(message, "title")); text != "" {
			messages = append(messages, text)
		}
	}
	pages := []M{}
	for _, page := range q.rows(`SELECT v.id,p.page_key,p.title
FROM chat_previews v
JOIN chat_preview_pages p ON p.preview_id=v.id
JOIN plugin_files f ON f.id=p.image_file_id AND f.deleted_at IS NULL
WHERE v.session_id=$1 AND v.request_id=$2 AND v.created_at >= $3
ORDER BY v.created_at,v.id,p.position`, session, row["id"], row["turn_started"]) {
		media := "/api/v1/chat/sessions/" + session + "/previews/" + str(page, "id") + "/pages/" + url.PathEscape(str(page, "page_key"))
		pages = append(pages, M{"title": page["title"], "url": media})
	}
	files := []M{}
	if state == "complete" {
		for _, file := range q.rows(`SELECT DISTINCT f.id,f.filename
FROM plugin_files f
JOIN wf_steps step ON step.id=f.operation_id
JOIN wf_runs run ON run.id=step.run_id
WHERE run.object_type='chat' AND run.object_id=$1 AND f.deleted_at IS NULL
  AND f.created_at >= $2
  AND NOT EXISTS (SELECT 1 FROM chat_preview_pages p WHERE p.image_file_id=f.id)
ORDER BY f.filename,f.id`, row["id"], row["turn_started"]) {
			path := "/api/v1/files/" + str(file, "id") + "/download"
			files = append(files, M{"name": file["filename"], "path": path, "url": path})
		}
	}
	return M{"state": state, "answer": row["answer"], "error": row["error"], "messages": messages, "pages": pages, "files": files}
}
