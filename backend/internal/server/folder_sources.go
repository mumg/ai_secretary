package server

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

func serverFolder(path string) string {
	if !filepath.IsAbs(path) {
		fail(422, "Укажите абсолютный путь к папке на сервере")
	}
	root, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		fail(422, "Папка недоступна на сервере")
	}
	f, err := os.Open(root)
	if err != nil {
		fail(422, "Папка недоступна на сервере")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.IsDir() {
		fail(422, "Указанный путь не является папкой")
	}
	if _, err = f.Readdirnames(1); err != nil && err != io.EOF {
		fail(422, "Не удалось прочитать папку на сервере")
	}
	return root
}

// include_code opts a folder into indexing source code; documents are always
// indexed. Absent or null keeps the default (documents only) so older clients
// cannot silently re-enable code.
func folderIncludeCode(settings M) bool {
	value, ok := settings["include_code"]
	if !ok || value == nil {
		return false
	}
	includeCode, valid := value.(bool)
	if !valid {
		fail(422, "Invalid include_code")
	}
	return includeCode
}

func folderAnalyzeDocuments(settings M, fallback bool) bool {
	value, ok := settings["analyze_documents"]
	if !ok {
		return fallback
	}
	flag, valid := value.(bool)
	if !valid {
		fail(422, "Invalid analyze_documents")
	}
	return flag
}

func (q *request) saveFolderSource(m, existing M) M {
	if str(m, "source_type") != "folder" || (existing != nil && str(existing, "source_type") != "folder") {
		fail(422, "Тип источника нельзя изменить")
	}
	textField(m, "id", 1, 128, true)
	if !sourceID.MatchString(str(m, "id")) {
		fail(422, "Invalid source ID")
	}
	textField(m, "label", 1, 200, true)
	if _, ok := m["enabled"]; !ok {
		m["enabled"] = true
	}
	if _, ok := m["enabled"].(bool); !ok {
		fail(422, "Invalid enabled")
	}
	settings := obj(m, "settings")
	textField(settings, "root", 1, 4096, true)
	root := str(settings, "root")
	var folder M
	if existing != nil {
		folder = q.one("SELECT * FROM rag_folders WHERE source_id=$1 FOR UPDATE", existing["id"])
		// Keep disabled/unavailable folders editable without rebinding their retained index.
		if root != str(folder, "root") {
			canonical, err := filepath.EvalSymlinks(root)
			if err != nil || canonical != str(folder, "root") {
				fail(422, "Для другого пути подключите отдельный источник")
			}
			root = canonical
		}
	} else {
		root = serverFolder(root)
	}
	patterns := stringsArray(settings["excludes"])
	if len(patterns) > 100 {
		fail(422, "Too many exclusion patterns")
	}
	for _, pattern := range patterns {
		if _, err := filepath.Match(pattern, ""); err != nil {
			fail(422, "Invalid exclusion pattern")
		}
	}
	includeCode := folderIncludeCode(settings)
	analyzeDocuments := folderAnalyzeDocuments(settings, boolean(folder, "analyze_documents"))
	ids := []any{}
	if value, ok := m["tag_ids"]; ok && value != nil {
		var valid bool
		ids, valid = value.([]any)
		if !valid {
			fail(422, "tag_ids must be an array")
		}
	} else if existing != nil {
		for _, tag := range q.rows("SELECT tag_id FROM communication_source_tags WHERE source_id=$1", existing["id"]) {
			ids = append(ids, tag["tag_id"])
		}
	}
	if len(ids) > 1 {
		fail(422, "Выберите одно пространство для папки")
	}
	var parent any
	if len(ids) == 1 {
		parent = q.memoryProject(ids[0])
	}
	values := M{"id": m["id"], "label": m["label"], "source_type": "folder", "enabled": m["enabled"], "settings": M{"root": root, "excludes": patterns, "include_code": includeCode, "analyze_documents": analyzeDocuments}}
	var row M
	if existing == nil {
		row = q.insert("communication_sources", values)
		q.exec("INSERT INTO rag_folders(label,root,project_id,excludes,include_code,source_id,enabled,analyze_documents) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", m["label"], root, parent, patterns, includeCode, m["id"], m["enabled"], analyzeDocuments)
	} else {
		delete(values, "id")
		row = q.update("communication_sources", existing["id"], values)
		q.exec("UPDATE rag_folders SET label=$2,project_id=$3,excludes=$4,include_code=$5,enabled=$6,analyze_documents=$7,next_scan_at=now() WHERE id=$1", folder["id"], m["label"], parent, patterns, includeCode, m["enabled"], analyzeDocuments)
		q.ragFolderAnalysisChanged(str(folder, "id"), folder, parent, analyzeDocuments)
	}
	q.tags(str(row, "id"), ids)
	return q.sourceRead(row, false)
}
func (s *Server) folderSourceRoutes() {
	s.route("GET /api/v1/admin/folders/browse", false, func(q *request) any {
		path := q.r.URL.Query().Get("path")
		if path == "" {
			path, _ = os.UserHomeDir()
			if path == "" {
				path = string(filepath.Separator)
			}
		}
		root := serverFolder(path)
		entries, err := os.ReadDir(root)
		if err != nil {
			fail(422, "Не удалось прочитать папку на сервере")
		}
		items := []M{}
		for _, entry := range entries {
			if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
				items = append(items, M{"name": entry.Name(), "path": filepath.Join(root, entry.Name())})
			}
		}
		return M{"path": root, "parent": filepath.Dir(root), "items": items}
	})
	s.route("POST /api/v1/admin/sources/{source}/scan", true, func(q *request) any {
		row := q.get("communication_sources", q.r.PathValue("source"))
		if str(row, "source_type") != "folder" {
			fail(422, "Это не источник-папка")
		}
		q.exec("UPDATE rag_folders SET next_scan_at=now() WHERE source_id=$1", row["id"])
		q.exec("UPDATE rag_documents SET retry_at=now() WHERE source_id=$1 AND state='FAILED'", row["id"])
		return q.sourceRead(row, false)
	})
}
