package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

func ragExcluded(path string, patterns []string) bool {
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		p := strings.ToLower(part)
		if strings.HasPrefix(p, ".") || strings.HasPrefix(p, "id_rsa") || strings.HasPrefix(p, "id_ed25519") {
			return true
		}
		switch p {
		case "node_modules", "vendor", "dist", "build", "target", "__pycache__", "secrets", "credentials", "venv":
			return true
		}
	}
	name := strings.ToLower(filepath.Base(path))
	if strings.Contains(name, "secret") || strings.Contains(name, "credential") {
		return true
	}
	for _, pattern := range patterns {
		if yes, _ := filepath.Match(pattern, filepath.ToSlash(path)); yes {
			return true
		}
		if yes, _ := filepath.Match(pattern, filepath.Base(path)); yes {
			return true
		}
	}
	return false
}

// Documents are indexed from every connected folder. Source code and
// machine-generated text join the corpus only when the folder opts in.
// Lockfiles and logs never join: they are build noise, not knowledge.
func ragDocTextFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext != "" && strings.Contains(" .md .txt .rst ", " "+ext+" ")
}
func ragCodeFile(path string) bool {
	if strings.Contains(strings.ToLower(filepath.Base(path)), "-lock.") {
		return false
	}
	ext := strings.ToLower(filepath.Ext(path))
	return ext != "" && strings.Contains(" .go .py .js .mjs .cjs .ts .tsx .jsx .java .kt .kts .swift .c .h .cpp .rs .sql .yaml .yml .toml .json .xml .html .css .sh .ps1 ", " "+ext+" ")
}
func ragStructuredFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ragCodeFile(path) && (ext == ".yaml" || ext == ".yml" || ext == ".json")
}
func ragFolderIndexedFile(path string, folder M) bool {
	return ragIndexedFile(path, boolean(folder, "include_code")) || boolean(folder, "analyze_documents") && ragStructuredFile(path)
}
func ragTextFile(path string) bool { return ragDocTextFile(path) || ragCodeFile(path) }
func ragDocumentFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ragDocTextFile(path) || (ext != "" && strings.Contains(" .pdf .docx .xlsx .pptx ", " "+ext+" "))
}
func ragIndexedFile(path string, includeCode bool) bool {
	return ragDocumentFile(path) || (includeCode && ragCodeFile(path))
}
func (s *Server) ragExtract(ctx context.Context, path string, data []byte) (string, bool, error) {
	if ragTextFile(path) {
		if !utf8.Valid(data) || bytes.ContainsRune(data, 0) {
			return "", false, fmt.Errorf("not a UTF-8 text file")
		}
		return string(data), false, nil
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".pdf" && ext != ".docx" && ext != ".xlsx" {
		return "", false, fmt.Errorf("unsupported format")
	}
	var upload bytes.Buffer
	writer := multipart.NewWriter(&upload)
	part, err := writer.CreateFormFile("file", filepath.Base(path))
	if err != nil {
		return "", false, err
	}
	_, _ = part.Write(data)
	_ = writer.Close()
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(s.Config.ParserURL, "/")+"/extract", &upload)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := (&http.Client{Timeout: 40 * time.Second}).Do(req)
	if err != nil {
		return "", false, fmt.Errorf("document parser unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return "", false, fmt.Errorf("document parser returned %d", response.StatusCode)
	}
	var result struct {
		Text      string `json:"text"`
		Truncated bool   `json:"truncated"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&result) != nil {
		return "", false, fmt.Errorf("invalid parser response")
	}
	return result.Text, result.Truncated, nil
}

func (s *Server) processRAGFolder(ctx context.Context) bool {
	worked, _ := s.job(ctx, func(q *request) bool {
		if q.processingPaused() {
			return false
		}
		rows := q.rows("SELECT * FROM rag_folders WHERE enabled AND next_scan_at<=now() ORDER BY next_scan_at LIMIT 1 FOR UPDATE SKIP LOCKED")
		if len(rows) == 0 {
			return false
		}
		folder := rows[0]
		id := str(folder, "id")
		q.exec("UPDATE rag_folders SET next_scan_at=now()+interval '2 minutes' WHERE id=$1", id)
		root, err := os.OpenRoot(str(folder, "root"))
		if err != nil {
			q.exec("UPDATE rag_folders SET error='Папка недоступна; сохранённые материалы могут быть устаревшими' WHERE id=$1", id)
			return true
		}
		defer root.Close()
		seen := []string{}
		failures := 0
		count := 0
		includeCode := boolean(folder, "include_code")
		readers := q.ragFileReaders(str(folder, "project_id"))
		previous := map[string]bool{}
		for _, doc := range q.rows("SELECT metadata->>'path' AS path FROM rag_documents WHERE folder_id=$1", id) {
			previous[str(doc, "path")] = true
		}
		deferred := false
		// Root confinement applies to both the walk and each actual read. Symlinks
		// are ignored, including files replaced by symlinks during a scan.
		err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil {
				return walkErr
			}
			if path == "." {
				return nil
			}
			if entry.Type()&fs.ModeSymlink != 0 || ragExcluded(path, stringsArray(folder["excludes"])) {
				if entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if entry.IsDir() {
				return nil
			}
			name := strings.ToLower(filepath.Base(path))
			if strings.Contains(name, "-lock.") || strings.HasSuffix(name, ".log") {
				return nil
			}
			if (!includeCode && ragCodeFile(path) && !ragFolderIndexedFile(path, folder)) || (!ragFolderIndexedFile(path, folder) && !ragHasReader(readers, path) && !previous[filepath.ToSlash(path)]) {
				return nil
			}
			// The file budget counts only indexable files: a folder with many
			// pictures or binaries must not fail the walk before reaching
			// its documents.
			count++
			if count > 10000 {
				return fmt.Errorf("file limit reached")
			}
			origin := id + ":" + filepath.ToSlash(path)
			seen = append(seen, origin)
			info, e := entry.Info()
			if e != nil {
				return e
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			if info.Size() > 25<<20 {
				q.ragMarkFileStale(id, path, "File exceeds extraction limit")
				failures++
				return nil
			}
			file, e := root.Open(path)
			if e != nil {
				q.ragMarkFileStale(id, path, "File cannot be read")
				failures++
				return nil
			}
			opened, e := file.Stat()
			if e != nil || !os.SameFile(info, opened) {
				q.ragMarkFileStale(id, path, "File changed while opening")
				_ = file.Close()
				failures++
				return nil
			}
			data, e := io.ReadAll(io.LimitReader(file, (25<<20)+1))
			after, statErr := file.Stat()
			_ = file.Close()
			if e != nil || len(data) > 25<<20 {
				q.ragMarkFileStale(id, path, "File read is incomplete")
				failures++
				return nil
			}
			current, currentErr := root.Stat(path)
			if statErr != nil || currentErr != nil || !os.SameFile(opened, current) ||
				opened.Size() != after.Size() || !opened.ModTime().Equal(after.ModTime()) ||
				after.Size() != current.Size() || !after.ModTime().Equal(current.ModTime()) {
				q.ragMarkFileStale(id, path, "File changed while reading")
				failures++
				deferred = true
				return nil
			}
			fileHash := ragDigest(string(data))
			reader := ragReaderForFile(readers, path, int64(len(data)))
			old := q.rows("SELECT id FROM rag_documents WHERE kind='file' AND origin_id=$1 AND metadata->>'file_hash'=$2 AND coalesce(metadata->>'reader_key','')=$3 AND metadata->>'stale' IS DISTINCT FROM 'true'", origin, fileHash, ragReaderKey(reader))
			if len(old) > 0 {
				return nil
			}
			if reader != nil {
				switch q.ragQueueFile(folder, path, fileHash, data, info.ModTime(), reader) {
				case "failed":
					failures++
				case "deferred":
					deferred = true
				}
				return nil
			}
			// An old reader must not overwrite a newer built-in extraction.
			for _, job := range q.rows("SELECT "+ragFileJobColumns+" FROM rag_file_extractions WHERE folder_id=$1 AND path=$2 FOR UPDATE", id, path) {
				q.ragCancelFileRun(job)
				q.exec("DELETE FROM rag_file_extractions WHERE id=$1", job["id"])
			}
			if !ragFolderIndexedFile(path, folder) {
				failures++
				q.ragMarkFileStale(id, path, "Доступный обработчик формата не найден")
				return nil
			}
			text, truncated, e := s.ragExtract(ctx, path, data)
			if e != nil {
				failures++
				q.exec("UPDATE rag_documents SET metadata=metadata||jsonb_build_object('stale',true,'extraction_error',$2::text) WHERE kind='file' AND origin_id=$1", origin, e.Error())
				return nil
			}
			text = bounded(text, 200000)
			if strings.TrimSpace(text) == "" {
				q.ragMarkFileStale(id, path, "File contains no readable text")
				failures++
				return nil
			}
			q.ragPutDocument("file", origin, str(folder, "source_id"), id, filepath.ToSlash(path), text, M{"kind": "document", "path": filepath.ToSlash(path), "file_hash": fileHash, "truncated": truncated || len([]rune(text)) >= 200000, "modified_at": info.ModTime()})
			return nil
		})
		if err != nil {
			q.exec("UPDATE rag_folders SET error='Обход не завершён; удаление не выполнялось' WHERE id=$1", id)
			return true
		}
		gone := q.rows("SELECT metadata FROM rag_documents WHERE folder_id=$1 AND NOT(origin_id=ANY($2::text[])) AND metadata->'knowledge_analysis'->>'version'=version", id, seen)
		q.exec("DELETE FROM rag_documents WHERE folder_id=$1 AND NOT(origin_id=ANY($2::text[]))", id, seen)
		// Files that used a deleted file's objects as owners are analyzed again.
		q.knowledgeRefreshDependents(folder["project_id"], nil, nil, knowledgeObjectIDs(gone))
		for _, job := range q.rows("SELECT "+ragFileJobColumns+" FROM rag_file_extractions WHERE folder_id=$1 AND NOT($1::text||':'||path=ANY($2::text[])) FOR UPDATE", id, seen) {
			q.ragCancelFileRun(job)
			q.exec("DELETE FROM rag_file_extractions WHERE id=$1", job["id"])
		}
		if deferred {
			q.exec("UPDATE rag_folders SET next_scan_at=now()+interval '15 seconds' WHERE id=$1", id)
		}
		var message any
		if failures > 0 {
			message = fmt.Sprintf("Не удалось прочитать файлов: %d", failures)
		}
		q.exec("UPDATE rag_folders SET scanned_at=now(),error=$2 WHERE id=$1", id, message)
		return true
	})
	return worked
}

func (s *Server) ragFolderRoutes() {
	s.folderSourceRoutes()
	s.route("GET /api/v1/rag/folders", false, func(q *request) any {
		return q.rows(`SELECT f.*,t.name AS project_name,
      (SELECT count(*) FROM rag_documents d WHERE d.folder_id=f.id) AS document_count,
      (SELECT count(*) FROM rag_file_extractions j WHERE j.folder_id=f.id AND j.state='WAITING') AS files_reading,
      (SELECT count(*) FROM rag_file_extractions j WHERE j.folder_id=f.id AND j.state='FAILED') AS files_failed
      FROM rag_folders f LEFT JOIN tags t ON t.id=f.project_id ORDER BY f.label,f.id`)
	})
	s.route("POST /api/v1/rag/folders", true, func(q *request) any {
		m := q.body()
		textField(m, "label", 1, 200, true)
		textField(m, "root", 1, 4096, true)
		root := str(m, "root")
		if !filepath.IsAbs(root) {
			fail(422, "Folder path must be absolute on the server")
		}
		root, err := filepath.EvalSymlinks(filepath.Clean(root))
		if err != nil {
			fail(422, "Folder is unavailable on the server")
		}
		info, err := os.Stat(root)
		if err != nil {
			fail(422, "Folder is unavailable on the server")
		}
		if !info.IsDir() {
			fail(422, "Not a directory")
		}
		project := q.memoryProject(m["project_id"])
		patterns := stringsArray(m["excludes"])
		if len(patterns) > 100 {
			fail(422, "Too many exclusion patterns")
		}
		for _, pattern := range patterns {
			if _, err := filepath.Match(pattern, ""); err != nil {
				fail(422, "Invalid exclusion pattern")
			}
		}
		includeCode := folderIncludeCode(m)
		analyzeDocuments := folderAnalyzeDocuments(m, false)
		source := q.insert("communication_sources", M{"id": "folder-" + newID(), "label": m["label"], "source_type": "folder", "enabled": true, "settings": M{"root": root, "excludes": patterns, "include_code": includeCode, "analyze_documents": analyzeDocuments}})
		ids := []any{}
		if project != nil {
			ids = append(ids, project)
		}
		q.tags(str(source, "id"), ids)
		q.status = 201
		return q.ragReturning(`WITH changed AS (INSERT INTO rag_folders(label,root,project_id,excludes,include_code,source_id,analyze_documents)
          VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING *) SELECT * FROM changed`, m["label"], root, project, patterns, includeCode, source["id"], analyzeDocuments)
	})
	s.route("PATCH /api/v1/rag/folders/{id}", true, func(q *request) any {
		id := q.id("id")
		old := q.one("SELECT * FROM rag_folders WHERE id=$1 FOR UPDATE", id)
		m := q.body()
		project := old["project_id"]
		if v, ok := m["project_id"]; ok {
			project = q.memoryProject(v)
		}
		enabled := boolean(old, "enabled")
		if v, ok := m["enabled"]; ok {
			b, valid := v.(bool)
			if !valid {
				fail(422, "Invalid enabled")
			}
			enabled = b
		}
		includeCode := boolean(old, "include_code")
		if _, ok := m["include_code"]; ok {
			includeCode = folderIncludeCode(m)
		}
		ids := []any{}
		if project != nil {
			ids = append(ids, project)
		}
		q.tags(str(old, "source_id"), ids)
		sourceSettings := obj(q.get("communication_sources", old["source_id"]), "settings")
		sourceSettings["include_code"] = includeCode
		analyzeDocuments := folderAnalyzeDocuments(m, boolean(old, "analyze_documents"))
		sourceSettings["analyze_documents"] = analyzeDocuments
		q.ragFolderAnalysisChanged(id, old, project, analyzeDocuments)
		q.update("communication_sources", old["source_id"], M{"enabled": enabled, "settings": sourceSettings})
		return q.ragReturning(`WITH changed AS (UPDATE rag_folders SET project_id=$2,enabled=$3,include_code=$4,analyze_documents=$5,next_scan_at=now() WHERE id=$1 RETURNING *) SELECT * FROM changed`, id, project, enabled, includeCode, analyzeDocuments)
	})
	s.route("POST /api/v1/rag/folders/{id}/scan", true, func(q *request) any {
		id := q.id("id")
		q.one("SELECT id FROM rag_folders WHERE id=$1 FOR UPDATE", id)
		q.exec("UPDATE rag_file_extractions SET attempts=0,retry_at=now() WHERE folder_id=$1 AND state='FAILED'", id)
		q.exec("UPDATE rag_documents SET retry_at=now() WHERE folder_id=$1 AND state='FAILED'", id)
		return q.ragReturning("WITH changed AS (UPDATE rag_folders SET next_scan_at=now() WHERE id=$1 RETURNING *) SELECT * FROM changed", id)
	})
	s.route("DELETE /api/v1/rag/folders/{id}", true, func(q *request) any {
		folder := q.one("SELECT * FROM rag_folders WHERE id=$1", q.id("id"))
		q.exec("DELETE FROM communication_sources WHERE id=$1", folder["source_id"])
		q.status = 204
		return nil
	})
}

type folderMetricsProvider struct{}

func (folderMetricsProvider) Definitions() []sourceMetricDefinition {
	return []sourceMetricDefinition{
		{Key: "source_files_reading", Label: "Ожидают чтения", Format: "integer", Summary: true},
		{Key: "source_files_failed", Label: "Ошибок чтения", Format: "integer", Summary: true},
		{Key: "source_documents", Label: "Документов", Format: "integer", Summary: true},
		{Key: "source_documents_indexed", Label: "Проиндексировано", Format: "integer", Summary: true},
		{Key: "source_documents_pending", Label: "Ожидают индексации", Format: "integer", Summary: true},
		{Key: "source_documents_failed", Label: "Ошибок индексации", Format: "integer", Summary: true},
	}
}
func (folderMetricsProvider) Collect(q *request) map[string]M {
	result := map[string]M{}
	for _, row := range q.rows(`SELECT f.source_id,
  (SELECT count(*) FROM rag_file_extractions j WHERE j.folder_id=f.id AND j.state='WAITING') AS source_files_reading,
  (SELECT count(*) FROM rag_file_extractions j WHERE j.folder_id=f.id AND j.state='FAILED') AS source_files_failed,
  count(d.id) AS source_documents,
  count(d.id) FILTER (WHERE d.state='READY') AS source_documents_indexed,
  count(d.id) FILTER (WHERE d.state='PENDING') AS source_documents_pending,
  count(d.id) FILTER (WHERE d.state='FAILED') AS source_documents_failed
  FROM rag_folders f LEFT JOIN rag_documents d ON d.folder_id=f.id GROUP BY f.id,f.source_id`) {
		id := str(row, "source_id")
		delete(row, "source_id")
		result[id] = row
	}
	return result
}
