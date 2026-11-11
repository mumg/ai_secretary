package server

import (
	"context"
	"encoding/base64"
	"io"
	"mime"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

const ragFileJobColumns = "id,folder_id,path,file_hash,reader_key,plugin_id,tool_id,digest,modified_at,run_id,state,attempts,retry_at,deadline"

// Sources own scanning and project access. Binary processors receive only the
// selected document bytes; legacy file-API readers retain their older grants.
func (q *request) ragFileReaders(project string) []M {
	readers := []M{}
	for _, tool := range q.workflowCatalog() {
		reader := obj(tool, "file_reader")
		if len(reader) == 0 || str(tool, "plugin_id") == "" || boolean(tool, "side_effects") || !boolean(tool, "idempotent") {
			continue
		}
		if str(tool, "file_transport") != "binary" && project != "" && !slices.Contains(stringsArray(q.pluginFilePolicy(str(tool, "plugin_id"))["project_ids"]), project) {
			continue
		}
		readers = append(readers, tool)
	}
	sort.Slice(readers, func(i, j int) bool { return str(readers[i], "id") < str(readers[j], "id") })
	return readers
}
func ragFileMIME(path string) string {
	extension := strings.ToLower(filepath.Ext(path))
	if known := pluginFileTypes[extension]; known != "" {
		return known
	}
	value, _, _ := mime.ParseMediaType(mime.TypeByExtension(extension))
	return strings.ToLower(value)
}
func ragReaderForFile(readers []M, path string, size int64) M {
	media := ragFileMIME(path)
	for _, tool := range readers {
		reader := obj(tool, "file_reader")
		if !ragReaderExtension(reader, path) || float64(size) > num(reader, "max_file_bytes") {
			continue
		}
		if media != "" && media != "application/octet-stream" && !slices.Contains(stringsArray(reader["mime_types"]), media) {
			continue
		}
		return tool
	}
	return nil
}
func ragReaderExtension(reader M, path string) bool {
	for _, extension := range stringsArray(reader["extensions"]) {
		if strings.HasSuffix(strings.ToLower(path), extension) {
			return true
		}
	}
	return false
}
func ragHasReader(readers []M, path string) bool {
	for _, reader := range readers {
		if ragReaderExtension(obj(reader, "file_reader"), path) {
			return true
		}
	}
	return false
}
func ragReaderKey(reader M) string {
	if reader == nil {
		return ""
	}
	return hash(M{"tool": reader["id"], "digest": reader["digest"], "reader": reader["file_reader"]})
}
func (q *request) ragMarkFileStale(folder, path, message string) {
	q.exec("UPDATE rag_documents SET metadata=metadata||jsonb_build_object('stale',true,'extraction_error',$2::text) WHERE kind='file' AND origin_id=$1", folder+":"+filepath.ToSlash(path), message)
}
func (q *request) ragCancelFileRun(job M) {
	if job["run_id"] == nil {
		return
	}
	runs := q.wfRows("SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE", job["run_id"])
	if len(runs) > 0 && !slices.Contains([]string{"COMPLETED", "FAILED", "CANCELLED", "REJECTED"}, str(runs[0], "state")) {
		q.workflowCancel(runs[0], true)
	}
}

// Called inside the scan transaction. No reader can claim work before both the
// input and its durable workflow are committed. Binary data never enters the
// workflow envelope or model context.
func (q *request) ragQueueFile(folder M, path, fileHash string, data []byte, modified time.Time, reader M) string {
	previous := q.rows("SELECT "+ragFileJobColumns+" FROM rag_file_extractions WHERE folder_id=$1 AND path=$2 FOR UPDATE", folder["id"], path)
	key := ragReaderKey(reader)
	attempts := 1
	if len(previous) > 0 {
		old := previous[0]
		if old["file_hash"] == fileHash && old["reader_key"] == key {
			if old["state"] == "WAITING" {
				return "pending"
			}
			if old["state"] == "FAILED" {
				until := timestamp(old["retry_at"])
				if num(old, "attempts") >= 3 || until != nil && until.After(time.Now()) {
					return "failed"
				}
				attempts = int(num(old, "attempts")) + 1
			}
		}
		q.ragCancelFileRun(old)
	}
	q.ragMarkFileStale(str(folder, "id"), path, "Ожидает чтения обновлённого файла")
	if !boolean(q.one("SELECT pg_try_advisory_xact_lock(hashtext('rag-file-input-budget')) AS locked"), "locked") {
		return "deferred"
	}
	budget := q.one("SELECT count(*) AS count,coalesce(sum(octet_length(payload)),0) AS bytes FROM (SELECT payload FROM rag_file_extractions WHERE payload IS NOT NULL AND NOT(folder_id=$1 AND path=$2) UNION ALL SELECT payload FROM source_file_extractions WHERE payload IS NOT NULL) inputs", folder["id"], path)
	if num(budget, "count") >= 32 || num(budget, "bytes")+float64(len(data)) > 128<<20 {
		return "deferred"
	}
	id := newID()
	if len(previous) > 0 {
		q.exec("DELETE FROM rag_file_extractions WHERE id=$1", previous[0]["id"])
	}
	q.exec(`INSERT INTO rag_file_extractions(id,folder_id,path,file_hash,reader_key,plugin_id,tool_id,digest,filename,media_type,payload,modified_at,state,attempts)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'WAITING',$13)`, id, folder["id"], path, fileHash, key, reader["plugin_id"], reader["id"], reader["digest"], filepath.Base(path), ragFileMIME(path), data, modified, attempts)
	run := q.ragStartReaderRun(id, filepath.Base(path), fileHash, str(folder, "source_id"), "rag_file", reader)
	q.exec("UPDATE rag_file_extractions SET run_id=$2 WHERE id=$1", id, run["id"])
	return "pending"
}

func (q *request) ragStartReaderRun(id, filename, fileHash, sourceID, objectType string, reader M) M {
	graph := workflowLinear([]string{"core.trigger", str(reader, "id"), "core.finish"})
	graph.Nodes[1].TypeVersion = int(num(reader, "version"))
	graph.Nodes[1].Name = str(reader, "name")
	graph.Nodes[1].Parameters = M{"file_id": id}
	q.validateWorkflow(graph)
	// A fixed disabled definition gives runs an audit identity without creating
	// a user automation or binding it to unrelated document events.
	skeleton := workflowLinear([]string{"core.trigger", "core.finish"})
	q.wfExec(`INSERT INTO wf_definitions(id,name,description,draft,published_version,builtin,enabled)
 VALUES('builtin.rag_file_reader','Чтение файлов для базы знаний','Извлечение текста инструментом плагина',$1,1,true,false) ON CONFLICT(id) DO NOTHING`, workflowJSON(skeleton))
	q.wfExec(`INSERT INTO wf_versions(definition_id,version,graph) VALUES('builtin.rag_file_reader',1,$1) ON CONFLICT DO NOTHING`, workflowJSON(skeleton))
	env := M{"date": time.Now().UTC().Format(time.RFC3339), "source": M{"id": sourceID, "kind": "file.extraction"}, "sender": nil, "participants": []any{}, "title": filename, "original": M{"id": id, "filename": filename, "file_hash": fileHash}, "context": M{}}
	run := q.workflowStart(q.workflowDefinition("builtin.rag_file_reader"), graph, graph.Nodes[0].ID, env, "rag-file:"+id, "live", objectType, id, "", nil)
	return run
}

func (q *request) pluginRAGFileInput(plugin, step M, fileID string) M {
	if !validUUID(fileID) {
		return nil
	}
	rows := q.rows(`SELECT j.id,j.filename,j.media_type,j.file_hash,encode(j.payload,'base64') AS data_base64 FROM rag_file_extractions j
 JOIN rag_folders f ON f.id=j.folder_id JOIN communication_sources src ON src.id=f.source_id
 WHERE j.id=$1 AND j.run_id=$2 AND j.plugin_id=$3 AND j.digest=$4 AND j.tool_id=$5 AND j.state='WAITING' AND j.payload IS NOT NULL
 AND f.enabled AND src.enabled AND NOT src.configuration_deleted
 AND ($6 OR f.project_id IS NULL OR EXISTS(SELECT 1 FROM plugin_file_settings ps WHERE ps.plugin_id=$3 AND ps.project_ids ? f.project_id::text))`, fileID, step["run_id"], plugin["id"], plugin["package_sha256"], obj(step, "operation")["component"], str(obj(plugin, "package_manifest"), "file_transport") == "binary")
	if len(rows) == 0 {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(str(rows[0], "data_base64"))
	if err != nil || len(data) > maxPluginFileBytes || ragDigest(string(data)) != rows[0]["file_hash"] {
		fail(409, "Invalid extraction input")
	}
	return M{"file": M{"id": fileID, "filename": rows[0]["filename"], "media_type": rows[0]["media_type"], "size_bytes": len(data), "sha256": rows[0]["file_hash"]}, "data_base64": base64.StdEncoding.EncodeToString(data)}
}
func ragFileStillCurrent(folder, job M) bool {
	if ragExcluded(str(job, "path"), stringsArray(folder["excludes"])) || !boolean(folder, "include_code") && ragCodeFile(str(job, "path")) && !ragFolderIndexedFile(str(job, "path"), folder) {
		return false
	}
	root, err := os.OpenRoot(str(folder, "root"))
	if err != nil {
		return false
	}
	defer root.Close()
	info, err := root.Lstat(str(job, "path"))
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	file, err := root.Open(str(job, "path"))
	if err != nil {
		return false
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(file, maxPluginFileBytes+1))
	return err == nil && len(data) <= maxPluginFileBytes && ragDigest(string(data)) == job["file_hash"]
}
func (q *request) ragFailFile(job M, message string, terminal bool) {
	q.ragCancelFileRun(job)
	q.exec(`UPDATE rag_file_extractions SET state='FAILED',payload=NULL,error=$2,attempts=CASE WHEN $3 THEN 3 ELSE attempts END,retry_at=now()+interval '2 minutes',updated_at=now() WHERE id=$1`, job["id"], message, terminal)
	q.ragMarkFileStale(str(job, "folder_id"), str(job, "path"), message)
	q.exec("UPDATE rag_folders SET error=$2,next_scan_at=least(next_scan_at,now()+interval '2 minutes') WHERE id=$1", job["folder_id"], message)
}
func (s *Server) processRAGFileExtraction(ctx context.Context) bool {
	worked, _ := s.job(ctx, func(q *request) bool {
		if q.processingPaused() {
			return false
		}
		if q.expireSourceFileExtraction() {
			return true
		}
		// Removing a folder deletes its input immediately; cancel remaining work.
		orphans := q.wfRows(`SELECT * FROM wf_runs r WHERE r.object_type='rag_file' AND r.state NOT IN ('COMPLETED','FAILED','CANCELLED','REJECTED') AND NOT EXISTS(SELECT 1 FROM rag_file_extractions j WHERE j.run_id=r.id) LIMIT 1 FOR UPDATE SKIP LOCKED`)
		if len(orphans) > 0 {
			q.workflowCancel(orphans[0], true)
			return true
		}
		folders := q.rows(`SELECT f.* FROM rag_folders f WHERE EXISTS(SELECT 1 FROM rag_file_extractions j
   LEFT JOIN wf_runs r ON r.id=j.run_id LEFT JOIN plugin_installations p ON p.id=j.plugin_id LEFT JOIN communication_sources src ON src.id=p.source_id
   WHERE j.folder_id=f.id AND j.state='WAITING' AND (r.id IS NULL OR r.state IN ('COMPLETED','FAILED','CANCELLED','REJECTED') OR j.deadline<now()
    OR NOT f.enabled OR NOT EXISTS(SELECT 1 FROM communication_sources fs WHERE fs.id=f.source_id AND fs.enabled AND NOT fs.configuration_deleted) OR p.id IS NULL OR NOT p.enabled OR (p.source_id IS NOT NULL AND (NOT coalesce(src.enabled,false) OR src.configuration_deleted)) OR p.package_sha256<>j.digest OR (p.package_manifest->>'file_transport' IS DISTINCT FROM 'binary' AND NOT (p.permissions ? 'files.read')) OR NOT (p.permissions ? 'workflow.execute')
    OR (p.package_manifest->>'file_transport' IS DISTINCT FROM 'binary' AND f.project_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM plugin_file_settings ps WHERE ps.plugin_id=j.plugin_id AND ps.project_ids ? f.project_id::text))))
   ORDER BY f.next_scan_at LIMIT 1 FOR UPDATE OF f SKIP LOCKED`)
		if len(folders) == 0 {
			return false
		}
		folder := folders[0]
		sourceEnabled := boolean(q.one("SELECT EXISTS(SELECT 1 FROM communication_sources WHERE id=$1 AND enabled AND NOT configuration_deleted) AS enabled", folder["source_id"]), "enabled")
		readers := q.ragFileReaders(str(folder, "project_id"))
		// Holding the folder first uses the scanner's lock order.
		for _, job := range q.rows("SELECT "+ragFileJobColumns+" FROM rag_file_extractions WHERE folder_id=$1 AND state='WAITING' ORDER BY created_at FOR UPDATE", folder["id"]) {
			current := M(nil)
			for _, r := range readers {
				if r["id"] == job["tool_id"] {
					current = r
					break
				}
			}
			if !sourceEnabled || !boolean(folder, "enabled") || current == nil || current["digest"] != job["digest"] {
				q.ragFailFile(job, "Обработчик файла отключён, изменён или больше не имеет доступа", true)
				return true
			}
			runs := q.wfRows("SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE", job["run_id"])
			if len(runs) == 0 {
				q.ragFailFile(job, "Процесс чтения файла недоступен", false)
				return true
			}
			run := runs[0]
			if run["state"] == "COMPLETED" {
				if !ragFileStillCurrent(folder, job) {
					q.ragFailFile(job, "Файл изменился или удалён во время чтения", false)
					q.exec("UPDATE rag_folders SET next_scan_at=now() WHERE id=$1", folder["id"])
					return true
				}
				result := obj(obj(obj(run, "output"), "context"), "tool_result")
				text := str(result, "text")
				truncated, valid := result["truncated"].(bool)
				if !valid || len([]rune(text)) > 200000 || strings.TrimSpace(text) == "" {
					q.ragFailFile(job, "Инструмент вернул пустой или некорректный текст файла", false)
					return true
				}
				q.ragPutDocument("file", str(folder, "id")+":"+filepath.ToSlash(str(job, "path")), str(folder, "source_id"), str(folder, "id"), filepath.ToSlash(str(job, "path")), text, M{"kind": "document", "path": filepath.ToSlash(str(job, "path")), "file_hash": job["file_hash"], "reader_key": job["reader_key"], "extraction_tool": job["tool_id"], "extraction_digest": job["digest"], "truncated": truncated, "modified_at": job["modified_at"]})
				q.exec("UPDATE rag_file_extractions SET state='COMPLETED',payload=NULL,error='',updated_at=now() WHERE id=$1", job["id"])
				q.exec("UPDATE rag_folders SET next_scan_at=now() WHERE id=$1", folder["id"])
				return true
			}
			if slices.Contains([]string{"FAILED", "CANCELLED", "REJECTED"}, str(run, "state")) {
				q.ragFailFile(job, "Инструмент не завершил чтение файла", run["state"] != "FAILED")
				return true
			}
			if deadline := timestamp(job["deadline"]); deadline != nil && deadline.Before(time.Now()) {
				q.ragFailFile(job, "Истекло время ожидания чтения файла", false)
				return true
			}
		}
		return false
	})
	return worked
}
