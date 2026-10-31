package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

// Document extraction is a generic host service. Plugins decide which source
// attachments to download and when their text belongs in an analysis.
func (s *Server) pluginDocumentRoutes() {
	s.route("POST /api/v1/plugins/{plugin}/documents:extract", true, func(q *request) any {
		source, raw := q.signedPlugin(pluginDocumentExtract)
		var body struct {
			RequestID  string `json:"request_id"`
			Filename   string `json:"filename"`
			DataBase64 string `json:"data_base64"`
		}
		if json.Unmarshal(raw, &body) != nil {
			fail(422, "Invalid plugin document")
		}
		if body.RequestID != "" {
			return q.sourceFileResult(source, body.RequestID)
		}
		if len(body.Filename) == 0 || len(body.Filename) > 255 ||
			strings.ContainsAny(body.Filename, "/\\\x00\r\n") ||
			len(body.DataBase64) == 0 || len(body.DataBase64) > 22<<20 {
			fail(422, "Invalid plugin document")
		}
		suffix := strings.ToLower(filepath.Ext(body.Filename))
		data, err := base64.StdEncoding.DecodeString(body.DataBase64)
		if err != nil || len(data) == 0 || len(data) > 16<<20 {
			fail(422, "Invalid plugin document")
		}
		readers := []M{}
		for _, reader := range q.ragFileReaders("") {
			if str(reader, "file_transport") == "binary" {
				readers = append(readers, reader)
			}
		}
		if reader := ragReaderForFile(readers, body.Filename, int64(len(data))); reader != nil {
			return q.sourceFileExtract(source, body.Filename, data, reader)
		}
		if ragHasReader(readers, body.Filename) {
			fail(413, "Document exceeds the selected converter limit")
		}
		if suffix != ".pdf" && suffix != ".docx" && suffix != ".xlsx" {
			fail(415, "Unsupported document type")
		}
		var upload bytes.Buffer
		writer := multipart.NewWriter(&upload)
		part, err := writer.CreateFormFile("file", body.Filename)
		check(err)
		_, err = part.Write(data)
		check(err)
		check(writer.Close())
		req, err := http.NewRequestWithContext(q.Context, "POST", strings.TrimRight(s.Config.ParserURL, "/")+"/extract", &upload)
		check(err)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		response, err := (&http.Client{Timeout: 90 * time.Second}).Do(req)
		if err != nil {
			slog.Warn("plugin document extraction failed", "error", err)
			fail(502, "Document parser unavailable")
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			slog.Warn("plugin document extraction rejected", "http_status", response.StatusCode)
			fail(502, "Document parser rejected the file")
		}
		var result struct {
			Text      string `json:"text"`
			Truncated bool   `json:"truncated"`
		}
		if json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&result) != nil || len(result.Text) > 1<<20 {
			fail(502, "Invalid document parser response")
		}
		return M{"text": result.Text, "truncated": result.Truncated}
	})
}
