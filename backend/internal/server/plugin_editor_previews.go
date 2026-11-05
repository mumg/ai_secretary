package server

import (
	"encoding/base64"
	"fmt"
)

func (q *request) editorPreviewFiles(fileID any) []M {
	items := []M{}
	for _, row := range q.rows(`SELECT f.*,p.position,p.title FROM plugin_editor_previews p JOIN plugin_files f ON f.id=p.image_file_id WHERE p.source_file_id=$1 AND f.deleted_at IS NULL ORDER BY p.position`, fileID) {
		item := q.pluginFileMetadata(row)
		item["position"] = row["position"]
		item["title"] = row["title"]
		items = append(items, item)
	}
	return items
}
func (s *Server) editorPreviewRoutes() {
	s.route("GET /api/v1/files/{id}/editor-preview", true, func(q *request) any {
		file := q.one("SELECT * FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", q.id("id"))
		descriptor := q.editorDescriptor(file)
		if descriptor == nil {
			fail(404, "No editor for this file")
		}
		current := descriptor["current_file_id"]
		if current == nil {
			current = file["id"]
		}
		return M{"file_id": current, "revision": descriptor["revision"], "pages": q.editorPreviewFiles(current)}
	})
	s.route("POST /api/v1/files/{id}/editor-preview", true, func(q *request) any {
		file := q.one("SELECT * FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", q.id("id"))
		descriptor := q.editorDescriptor(file)
		if descriptor == nil || descriptor["current_file_id"] != file["id"] {
			fail(409, "Render the current file revision")
		}
		if previous := q.editorPreviewFiles(file["id"]); len(previous) > 0 {
			return M{"file_id": file["id"], "revision": descriptor["revision"], "pages": previous}
		}
		if num(file, "size_bytes") > 2<<20 {
			fail(413, "Editor source exceeds 2 MiB")
		}
		p, e := q.installedEditor(str(descriptor, "plugin_id"), str(descriptor, "id"), "")
		result := q.runEditor(p, e, "preview", M{"data_base64": base64.StdEncoding.EncodeToString(q.pluginFileReadBytes(file)), "page": "all"})
		current := q.one("SELECT * FROM plugin_editor_documents WHERE id=$1 FOR UPDATE", descriptor["document_id"])
		if current["current_file_id"] != file["id"] {
			fail(409, "Document changed during rendering")
		}
		if previous := q.editorPreviewFiles(file["id"]); len(previous) > 0 {
			return M{"file_id": file["id"], "revision": descriptor["revision"], "pages": previous}
		}
		pages := workflowRecords(result["pages"])
		if len(pages) == 0 || len(pages) > 100 {
			fail(422, "Invalid editor preview pages")
		}
		total := 0
		seen := map[int]bool{}
		for i, page := range pages {
			position := int(num(page, "position"))
			title := str(page, "title")
			if len(str(page, "data_base64")) > base64.StdEncoding.EncodedLen(4<<20) {
				fail(413, "Preview page exceeds limit")
			}
			data, err := base64.StdEncoding.DecodeString(str(page, "data_base64"))
			total += len(data)
			if err != nil || !validPreviewPNG(data) || total > 16<<20 || page["media_type"] != "image/png" || page["position"] == nil || float64(position) != num(page, "position") || position < 0 || position > 100000 || seen[position] || len([]rune(title)) > 500 {
				fail(422, "Invalid editor preview")
			}
			seen[position] = true
			saved := q.saveToolFile(p, M{"filename": fmt.Sprintf("preview-%s-%d.png", file["id"], i+1), "destination": file["storage_kind"], "project_id": file["project_id"]}, data, nil, true)
			q.exec("INSERT INTO chat_session_files(session_id,file_id) SELECT session_id,$2 FROM chat_session_files WHERE file_id=$1 ON CONFLICT DO NOTHING", file["id"], saved["id"])
			q.exec("INSERT INTO plugin_editor_previews(source_file_id,position,image_file_id,title) VALUES($1,$2,$3,$4)", file["id"], position, saved["id"], title)
		}
		return M{"file_id": file["id"], "revision": descriptor["revision"], "pages": q.editorPreviewFiles(file["id"])}
	})
}
