package server

import (
	"bufio"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

var chatInputTypes = map[string]string{".pdf": "application/pdf", ".txt": "text/plain", ".md": "text/markdown", ".csv": "text/csv", ".yaml": "application/yaml", ".yml": "application/yaml", ".json": "application/json"}

func slicesContainsFile(files []M, id string) bool {
	for _, file := range files {
		if file["id"] == id {
			return true
		}
	}
	return false
}

func (q *request) chatFileContext(row M) []M {
	files := workflowRecords(row["attachments"])
	if str(row, "session_id") == "" {
		return files
	}
	for _, previous := range q.rows("SELECT attachments FROM chat_requests WHERE session_id=$1 AND (created_at,id)<($3::timestamptz,$2::uuid) AND (status='COMPLETED' OR control_state='CANCELLED') ORDER BY created_at DESC,id DESC LIMIT 10", row["session_id"], row["id"], row["created_at"]) {
		for _, file := range workflowRecords(previous["attachments"]) {
			if len(files) < 20 && !slicesContainsFile(files, str(file, "id")) {
				files = append(files, file)
			}
		}
	}
	return files
}

// Saved outputs belong to the session independently of the text history.
// Expose editable documents at their current revision and keep display rasters
// in preview context, where their source relation is visible.
func (q *request) chatSessionSavedFiles(row M) []M {
	if !validUUID(str(row, "session_id")) {
		return nil
	}
	files := []M{}
	for _, file := range q.rows(`SELECT f.* FROM chat_session_files sf
 JOIN plugin_files f ON f.id=sf.file_id
 WHERE sf.session_id=$1 AND f.deleted_at IS NULL AND f.created_at<=$2
   AND NOT EXISTS (SELECT FROM chat_preview_pages p WHERE p.image_file_id=f.id)
   AND NOT EXISTS (SELECT FROM plugin_editor_previews p WHERE p.image_file_id=f.id)
   AND NOT EXISTS (SELECT FROM plugin_editor_versions v JOIN plugin_editor_documents d ON d.id=v.document_id
       WHERE v.file_id=f.id AND d.current_file_id<>f.id)
 ORDER BY f.created_at DESC,f.id LIMIT 20`, row["session_id"], row["created_at"]) {
		files = append(files, q.pluginFileMetadata(file))
	}
	return files
}

func (q *request) chatFileMetadata(file M) M {
	result := q.pluginFileMetadata(file)
	readers := []string{}
	for _, reader := range q.ragFileReaders("") {
		if str(reader, "file_transport") == "binary" && ragReaderForFile([]M{reader}, str(file, "filename"), int64(num(file, "size_bytes"))) != nil {
			readers = append(readers, str(reader, "id"))
		}
	}
	if chatInputTypes[strings.ToLower(filepath.Ext(str(file, "filename")))] != "" {
		readers = append(readers, "core.files.read_text")
	}
	result["read_tools"] = readers
	return result
}

func (q *request) chatRequestFiles(body M, session string) []M {
	if body["file_ids"] == nil {
		return []M{}
	}
	ids, ok := body["file_ids"].([]any)
	if !ok || len(ids) > 10 || len(ids) > 0 && session == "" {
		fail(422, "Attach up to 10 files to a chat session")
	}
	files := []M{}
	seen := map[string]bool{}
	total := 0
	for _, raw := range ids {
		id, ok := raw.(string)
		if !ok || !validUUID(id) || seen[id] {
			fail(422, "Invalid attachment identifier")
		}
		seen[id] = true
		file := q.one("SELECT f.* FROM plugin_files f JOIN chat_session_files c ON c.file_id=f.id WHERE c.session_id=$1 AND f.id=$2 AND f.deleted_at IS NULL FOR UPDATE OF f", session, id)
		total += int(num(file, "size_bytes"))
		if int64(num(file, "size_bytes")) > maxPluginFileBytes {
			fail(413, "File exceeds 2 GiB")
		}
		files = append(files, q.chatFileMetadata(file))
	}
	return files
}

func (s *Server) chatFileRoutes() {
	s.desktopFileRoutes()
	s.chatPreviewRoutes()
	s.route("POST /api/v1/chat/sessions/{session}/files", true, func(q *request) any {
		session := q.id("session")
		q.chatSession(session)
		var input io.Reader
		size := q.r.ContentLength
		name := ""
		if q.r.Header.Get("Content-Type") == "application/json" {
			body := q.body()
			root := q.desktopTransfer(body)
			defer root.Close()
			name = str(body, "filename")
			file := must(root.Open("payload"))
			defer file.Close()
			info := must(file.Stat())
			if !info.Mode().IsRegular() {
				fail(422, "Expected a regular file")
			}
			input, size = file, info.Size()
		} else {
			if q.r.Header.Get("Content-Type") != "application/octet-stream" {
				fail(415, "Expected a file")
			}
			name = q.r.URL.Query().Get("filename")
			input = q.r.Body
		}
		media := q.editorFileMedia(M{}, name)
		if media == "" {
			media = chatInputTypes[strings.ToLower(filepath.Ext(name))]
		}
		file := q.saveToolFileStream(M{}, M{"filename": name, "destination": "temporary"}, input, size, nil, true, media)
		q.exec("INSERT INTO chat_session_files(session_id,file_id) VALUES($1,$2)", session, file["id"])
		q.status = 201
		return q.chatFileMetadata(file)
	})
}

func (q *request) hostFileReadText(parameters M) M {
	file := q.one("SELECT * FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", str(parameters, "file_id"))
	ext := strings.ToLower(filepath.Ext(str(file, "filename")))
	if chatInputTypes[ext] == "" {
		fail(422, "Use the file reader declared by the installed plugin")
	}
	if ext != ".pdf" {
		return q.hostFileReadTextPage(file, parameters)
	}
	data := q.pluginFileReadBytes(file)
	text := ""
	truncated := false
	if ext == ".pdf" {
		cached := q.rows("SELECT text,truncated FROM chat_file_text WHERE file_id=$1", file["id"])
		if len(cached) > 0 {
			text = str(cached[0], "text")
			truncated = boolean(cached[0], "truncated")
		} else {
			var err error
			text, truncated, err = q.server.ragExtract(q.Context, str(file, "filename"), data)
			check(err)
			if len([]rune(text)) > 200000 {
				text = string([]rune(text)[:200000])
				truncated = true
			}
			q.exec("INSERT INTO chat_file_text(file_id,text,truncated) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", file["id"], text, truncated)
		}
	} else {
		if !utf8.Valid(data) || slices.Contains(data, byte(0)) {
			fail(422, "Text attachments must use UTF-8")
		}
		text = string(data)
	}
	offset := int(num(parameters, "offset"))
	limit := int(num(parameters, "limit"))
	if limit == 0 {
		limit = 12000
	}
	runes := []rune(text)
	if offset < 0 || offset > len(runes) || limit < 1 || limit > 20000 {
		fail(422, "Invalid text page")
	}
	end := min(len(runes), offset+limit)
	var next any
	if end < len(runes) {
		next = end
	}
	return M{"file_id": file["id"], "filename": file["filename"], "text": string(runes[offset:end]), "offset": offset, "total": len(runes), "next_offset": next, "truncated": truncated}
}

func chatAttachmentHistory(row M) string {
	if len(workflowRecords(row["attachments"])) == 0 {
		return ""
	}
	return "\nПрикреплённые файлы: " + string(workflowJSON(row["attachments"]))
}

func (q *request) hostFileReadTextPage(file, parameters M) M {
	q.referenceChatFile(str(file, "id"), nil)
	offset, limit := int(num(parameters, "offset")), int(num(parameters, "limit"))
	if limit == 0 {
		limit = 12000
	}
	if offset < 0 || limit < 1 || limit > 20000 {
		fail(422, "Invalid text page")
	}
	root := q.pluginFileRoot()
	defer root.Close()
	input := must(root.Open(str(file, "storage_key")))
	defer input.Close()
	reader := bufio.NewReader(input)
	position := 0
	out := []rune{}
	eof := false
	for position < offset+limit+1 {
		r, width, err := reader.ReadRune()
		if err == io.EOF {
			eof = true
			break
		}
		check(err)
		if r == 0 || r == utf8.RuneError && width == 1 {
			fail(422, "Text attachments must use UTF-8")
		}
		if position >= offset {
			out = append(out, r)
		}
		position++
	}
	if position < offset {
		fail(422, "Invalid text page")
	}
	var next, total any
	if !eof && len(out) > limit {
		out = out[:limit]
		next = offset + limit
	} else {
		total = position
	}
	return M{"file_id": file["id"], "filename": file["filename"], "text": string(out), "offset": offset, "total": total, "next_offset": next, "has_more": next != nil, "truncated": false}
}
