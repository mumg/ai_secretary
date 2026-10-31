package server

import (
	"io"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

var chatInputTypes = map[string]string{".pdf": "application/pdf", ".txt": "text/plain", ".md": "text/markdown", ".csv": "text/csv"}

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
	for _, previous := range q.rows("SELECT attachments FROM chat_requests WHERE session_id=$1 AND id<>$2 AND status='COMPLETED' AND created_at<=$3 ORDER BY created_at DESC,id DESC LIMIT 10", row["session_id"], row["id"], row["created_at"]) {
		for _, file := range workflowRecords(previous["attachments"]) {
			if len(files) < 20 && !slicesContainsFile(files, str(file, "id")) {
				files = append(files, file)
			}
		}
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
	if slices.Contains([]string{".pdf", ".txt", ".md", ".csv"}, strings.ToLower(filepath.Ext(str(file, "filename")))) {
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
		file := q.one("SELECT f.* FROM plugin_files f JOIN chat_session_files c ON c.file_id=f.id WHERE c.session_id=$1 AND f.id=$2 AND f.deleted_at IS NULL", session, id)
		total += int(num(file, "size_bytes"))
		if total > 32<<20 {
			fail(413, "Attachments exceed 32 MiB")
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
		var data []byte
		name := ""
		if q.r.Header.Get("Content-Type") == "application/json" {
			body := q.body()
			root := q.desktopTransfer(body)
			defer root.Close()
			name = str(body, "filename")
			data = desktopInputBytes(root)
		} else {
			if q.r.Header.Get("Content-Type") != "application/octet-stream" {
				fail(415, "Expected a file")
			}
			name = q.r.URL.Query().Get("filename")
			data = must(io.ReadAll(io.LimitReader(q.r.Body, maxPluginFileBytes+1)))
		}
		if len(data) > maxPluginFileBytes {
			fail(413, "File exceeds 16 MiB")
		}
		file := q.saveToolFile(M{}, M{"filename": name, "destination": "temporary"}, data, nil, true)
		q.exec("INSERT INTO chat_session_files(session_id,file_id) VALUES($1,$2)", session, file["id"])
		q.status = 201
		return q.chatFileMetadata(file)
	})
}

func (q *request) hostFileReadText(parameters M) M {
	file := q.one("SELECT * FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", str(parameters, "file_id"))
	ext := strings.ToLower(filepath.Ext(str(file, "filename")))
	if !slices.Contains([]string{".pdf", ".txt", ".md", ".csv"}, ext) {
		fail(422, "Use the file reader declared by the installed plugin")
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
