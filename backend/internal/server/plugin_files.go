package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const maxPluginFileBytes = 2 << 30
const maxInlinePluginFileBytes = 16 << 20

var pluginFileTypes = map[string]string{
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".png":  "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
}

type pluginFileDownload struct {
	data                []byte
	filename, mediaType string
}

func (f pluginFileDownload) write(w http.ResponseWriter) {
	w.Header().Set("Content-Type", f.mediaType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.filename}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Length", fmt.Sprint(len(f.data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(f.data)
}

func (q *request) pluginFileOwner(id string) M {
	return q.one("SELECT * FROM plugin_installations WHERE id=$1 AND NOT is_template AND NOT is_adapter FOR UPDATE", id)
}
func (q *request) pluginFilePolicy(id string) M {
	rows := q.rows("SELECT project_ids,default_project_id FROM plugin_file_settings WHERE plugin_id=$1", id)
	if len(rows) == 0 {
		return M{"project_ids": []string{}, "default_project_id": nil}
	}
	return rows[0]
}
func (q *request) pluginFileMetadata(file M) M {
	result := pick(file, "id", "filename", "media_type", "size_bytes", "sha256", "storage_kind", "project_id", "created_at")
	result["download_url"] = "/api/v1/files/" + str(file, "id") + "/download"
	if editor := q.editorDescriptor(file); editor != nil {
		result["editor"] = editor
	}
	return result
}
func (q *request) pluginFileList(id string, offset int, scoped bool) M {
	if offset < 0 || offset > 100000 {
		fail(422, "Invalid file offset")
	}
	policy := q.pluginFilePolicy(id)
	allowed := []M{}
	for _, project := range q.projectRows() {
		if slices.Contains(stringsArray(policy["project_ids"]), str(project, "id")) {
			allowed = append(allowed, pick(project, "id", "name", "path"))
		}
	}
	policy["projects"] = allowed
	rows := q.rows(`SELECT * FROM plugin_files WHERE plugin_id=$1 AND deleted_at IS NULL AND
  (NOT $4 OR storage_kind='temporary' OR project_id::text=ANY($3::text[])) ORDER BY created_at DESC,id LIMIT 51 OFFSET $2`, id, offset, stringsArray(policy["project_ids"]), scoped)
	more := len(rows) > 50
	if more {
		rows = rows[:50]
	}
	items := []M{}
	for _, r := range rows {
		items = append(items, q.pluginFileMetadata(r))
	}
	var next any
	if more {
		next = offset + 50
	}
	return M{"items": items, "next_offset": next, "storage": policy}
}
func (q *request) pluginFileLease(plugin M, body M, write bool) M {
	if !validUUID(str(body, "step_id")) || !validUUID(str(body, "lease_token")) {
		fail(422, "A running tool lease is required")
	}
	step := q.one("SELECT * FROM wf_steps WHERE id=$1 FOR UPDATE", body["step_id"])
	operation := obj(step, "operation")
	lease := timestamp(step["lease_until"])
	if str(operation, "plugin_id") != str(plugin, "id") || operation["digest"] != plugin["package_sha256"] || step["lease_token"] != body["lease_token"] || step["state"] != "WAITING_PLUGIN" || lease == nil || !lease.After(time.Now()) {
		fail(409, "Stale or foreign tool lease")
	}
	run := q.one("SELECT * FROM wf_runs WHERE id=$1", step["run_id"])
	if slices.Contains([]string{"COMPLETED", "FAILED", "CANCELLED", "REJECTED"}, str(run, "state")) || run["mode"] != "live" {
		fail(409, "Tool is no longer active")
	}
	if str(run, "object_type") == "chat" && len(q.rows("SELECT id FROM chat_requests WHERE id::text=$1 AND control_state<>'RUNNING'", run["object_id"])) > 0 {
		fail(409, "Chat is paused or cancelled")
	}
	if write && (!boolean(operation, "side_effects") || !q.workflowActionFresh(run)) {
		fail(409, "File creation is not authorized by this tool operation")
	}
	return step
}
func (q *request) pluginFileRoot() *os.Root {
	directory := filepath.Join(q.server.Config.DataDir, "plugin-files")
	check(os.MkdirAll(directory, 0700))
	return must(os.OpenRoot(directory))
}
func (q *request) pluginFileReadBytes(file M) []byte {
	q.referenceChatFile(str(file, "id"), nil)
	root := q.pluginFileRoot()
	defer root.Close()
	f := must(root.Open(str(file, "storage_key")))
	defer f.Close()
	data := must(io.ReadAll(io.LimitReader(f, maxPluginFileBytes+1)))
	sum := sha256.Sum256(data)
	if len(data) > maxPluginFileBytes || hex.EncodeToString(sum[:]) != str(file, "sha256") {
		fail(409, "Stored file failed integrity verification")
	}
	return data
}
func (q *request) pluginFileSave(plugin M, body M, data []byte, operation any) M {
	return q.saveToolFile(plugin, body, data, operation, false)
}
func (q *request) saveToolFile(plugin M, body M, data []byte, operation any, host bool) M {
	filename := str(body, "filename")
	extension := strings.ToLower(path.Ext(filename))
	mediaType := q.editorFileMedia(plugin, filename)
	if host && mediaType == "" {
		mediaType = chatInputTypes[extension]
	}
	return q.saveToolFileMedia(plugin, body, data, operation, host, mediaType)
}

// pluginFileNameProblem names what is wrong with a tool file name. An empty
// answer means the name itself is acceptable.
func pluginFileNameProblem(filename string) string {
	switch {
	case filename == "":
		return "имя файла не указано"
	case len([]byte(filename)) > 200:
		return "имя файла длиннее 200 байт"
	case strings.ContainsAny(filename, "/\\:\x00\r\n<>\"|?*"):
		return `в имени файла есть путь или символы из набора / \ : < > " | ? *`
	case strings.IndexFunc(filename, unicode.IsControl) >= 0:
		return "имя файла содержит управляющие символы"
	case strings.Trim(filename, " .") != filename:
		return "имя файла начинается или заканчивается точкой либо пробелом; укажите имя до расширения"
	}
	return ""
}

// Explicit media types are reserved for core-owned file transformations.
func (q *request) saveToolFileMedia(plugin M, body M, data []byte, operation any, host bool, mediaType string) M {
	return q.saveToolFileStream(plugin, body, bytes.NewReader(data), int64(len(data)), operation, host, mediaType)
}

func (q *request) saveToolFileStream(plugin M, body M, input io.Reader, size int64, operation any, host bool, mediaType string) M {
	filename := str(body, "filename")
	if reason := pluginFileNameProblem(filename); reason != "" || mediaType == "" || size == 0 || size > maxPluginFileBytes {
		if reason == "" {
			if mediaType == "" {
				reason = "расширение не относится к поддерживаемым форматам"
			} else {
				reason = "размер файла должен быть от 1 байта до 2 ГБ"
			}
		}
		// The reason returns to the model that chose the name: a name that is
		// only an extension passes the plugin contract and reads as a format
		// problem without it.
		fail(422, "Укажите простое имя файла поддерживаемого формата, без пути, размером до 2 ГБ: "+reason)
	}
	stem := strings.ToUpper(strings.TrimRight(strings.SplitN(filename, ".", 2)[0], " ."))
	if slices.Contains([]string{"CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9"}, stem) {
		fail(422, "Reserved filename")
	}
	policy := q.pluginFilePolicy(str(plugin, "id"))
	if host {
		policy = M{}
	}
	project := str(body, "project_id")
	destination := str(body, "destination")
	if destination == "" {
		if project != "" {
			destination = "project"
		} else if str(policy, "default_project_id") != "" {
			destination = "project"
			project = str(policy, "default_project_id")
		} else {
			destination = "temporary"
		}
	}
	if destination == "project" {
		if project == "" {
			project = str(policy, "default_project_id")
		}
		if !validUUID(project) || !host && !slices.Contains(stringsArray(policy["project_ids"]), project) {
			fail(403, "Project folder is not granted to this plugin")
		}
		q.memoryProject(project)
	} else if destination == "temporary" {
		// Explicit temporary output never inherits or uses a project hint.
		project = ""
	} else {
		fail(422, "Invalid file destination")
	}
	if operation != nil {
		rows := q.rows("SELECT * FROM plugin_files WHERE operation_id=$1", operation)
		if len(rows) > 0 {
			previous := rows[0]
			if previous["deleted_at"] != nil {
				fail(409, "The output of this operation was deleted; start a new operation to create another file")
			}
			if previous["plugin_id"] != plugin["id"] || previous["filename"] != filename || previous["storage_kind"] != destination || str(previous, "project_id") != project {
				fail(409, "File operation already has a different result")
			}
			if host {
				sum := sha256.New()
				copied := must(io.Copy(sum, io.LimitReader(input, maxPluginFileBytes+1)))
				if copied > maxPluginFileBytes || previous["sha256"] != hex.EncodeToString(sum.Sum(nil)) {
					fail(409, "File operation already has different bytes")
				}
			}
			return q.pluginFileMetadata(previous)
		}
	}
	q.exec("SELECT pg_advisory_xact_lock(hashtext($1))", "file-quota:"+str(plugin, "id"))
	usage := q.one("SELECT count(*) AS n,coalesce(sum(size_bytes),0) AS bytes FROM plugin_files WHERE plugin_id IS NOT DISTINCT FROM $1::text AND deleted_at IS NULL", plugin["id"])
	if num(usage, "n") >= 2000 {
		fail(413, "Plugin file storage quota exceeded; remove unused files")
	}
	id := newID()
	folder := path.Join("temporary", str(plugin, "id"), id)
	if project != "" {
		folder = path.Join("projects", project, id)
	}
	key := path.Join(folder, filename)
	root := q.pluginFileRoot()
	defer root.Close()
	check(root.MkdirAll(folder, 0700))
	file := must(root.OpenFile(key, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600))
	sum := sha256.New()
	copied, writeErr := io.Copy(io.MultiWriter(file, sum), io.LimitReader(input, maxPluginFileBytes+1))
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil || copied < 1 || copied > maxPluginFileBytes || size >= 0 && size != copied {
		_ = root.Remove(key)
		check(writeErr)
		check(closeErr)
		fail(413, "File exceeds 2 GiB or does not match its declared size")
	}
	q.fileFinalizers = append(q.fileFinalizers, func(committed bool) {
		if !committed {
			cleanup, err := os.OpenRoot(filepath.Join(q.server.Config.DataDir, "plugin-files"))
			if err == nil {
				defer cleanup.Close()
				_ = cleanup.Remove(key)
				_ = cleanup.Remove(folder)
			}
		}
	})
	var projectValue any
	if project != "" {
		projectValue = project
	}
	_, err := q.db.Exec(q.Context, `INSERT INTO plugin_files(id,plugin_id,operation_id,project_id,storage_kind,filename,media_type,size_bytes,sha256,storage_key)
  VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, plugin["id"], operation, projectValue, destination, filename, mediaType, copied, hex.EncodeToString(sum.Sum(nil)), key)
	if err != nil {
		_ = root.Remove(key)
		check(err)
	}
	q.referenceChatFile(id, operation)
	saved := q.one("SELECT * FROM plugin_files WHERE id=$1", id)
	q.trackEditorFile(saved, body)
	return q.pluginFileMetadata(saved)
}
func (s *Server) pluginFileRoutes() {
	s.chatFileRoutes()
	s.route("GET /api/v1/admin/plugin-files/{plugin}", true, func(q *request) any {
		p := q.pluginFileOwner(q.r.PathValue("plugin"))
		offset := 0
		if raw := q.r.URL.Query().Get("offset"); raw != "" {
			var err error
			offset, err = strconv.Atoi(raw)
			if err != nil {
				fail(422, "Invalid file offset")
			}
		}
		result := q.pluginFileList(str(p, "id"), offset, false)
		result["projects"] = q.projectRows()
		return result
	})
	s.route("PUT /api/v1/admin/plugin-files/{plugin}/storage", true, func(q *request) any {
		p := q.pluginFileOwner(q.r.PathValue("plugin"))
		if str(obj(p, "package_manifest"), "file_transport") == "binary" {
			fail(409, "Этот плагин не требует настройки файлов и папок")
		}
		b := q.body()
		ids := stringsArray(b["project_ids"])
		if len(ids) > 50 {
			fail(422, "Too many project folders")
		}
		for _, id := range ids {
			q.memoryProject(id)
		}
		var selected any
		if id := str(b, "default_project_id"); id != "" {
			if !slices.Contains(ids, id) {
				fail(422, "Default folder must be granted")
			}
			selected = id
		}
		q.exec(`INSERT INTO plugin_file_settings(plugin_id,project_ids,default_project_id) VALUES($1,$2,$3)
   ON CONFLICT(plugin_id) DO UPDATE SET project_ids=EXCLUDED.project_ids,default_project_id=EXCLUDED.default_project_id`, p["id"], must(json.Marshal(ids)), selected)
		return q.pluginFilePolicy(str(p, "id"))
	})
	s.route("POST /api/v1/admin/plugin-files/{plugin}", true, func(q *request) any {
		p := q.pluginFileOwner(q.r.PathValue("plugin"))
		// Share the installation lock with signed writes and destination changes.
		q.one("SELECT id FROM plugin_installations WHERE id=$1 FOR UPDATE", p["id"])
		name := q.r.URL.Query().Get("filename")
		return q.saveToolFileStream(p, M{"filename": name}, q.r.Body, q.r.ContentLength, nil, false, pluginFileTypes[strings.ToLower(path.Ext(name))])
	})
	s.route("GET /api/v1/files/{id}", false, func(q *request) any {
		return q.pluginFileMetadata(q.one("SELECT * FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", q.id("id")))
	})
	s.route("GET /api/v1/files/{id}/download", false, func(q *request) any {
		file := q.one("SELECT * FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", q.id("id"))
		return streamedPluginFile{file: q.pluginFileOpen(file), metadata: file}
	})
	s.route("DELETE /api/v1/admin/plugin-files/{plugin}/{id}", true, func(q *request) any {
		p := q.pluginFileOwner(q.r.PathValue("plugin"))
		q.one("SELECT id FROM plugin_installations WHERE id=$1 FOR UPDATE", p["id"])
		file := q.one("SELECT * FROM plugin_files WHERE id=$1 AND plugin_id=$2", q.id("id"), p["id"])
		q.exec("UPDATE plugin_files SET deleted_at=coalesce(deleted_at,now()) WHERE id=$1", file["id"])
		q.fileFinalizers = append(q.fileFinalizers, func(committed bool) {
			if committed {
				root := must(os.OpenRoot(filepath.Join(q.server.Config.DataDir, "plugin-files")))
				defer root.Close()
				if err := root.Remove(str(file, "storage_key")); err != nil && !os.IsNotExist(err) {
					check(err)
				}
				_ = root.Remove(path.Dir(str(file, "storage_key")))
			}
		})
		return M{"deleted": true}
	})
	for _, action := range []string{"list", "read", "write"} {
		s.route("POST /api/v1/plugins/{plugin}/files:"+action, true, func(q *request) any {
			permission := pluginFilesRead
			if action == "write" {
				permission = pluginFilesWrite
			}
			p, raw := q.signedPlugin(permission)
			var b M
			if json.Unmarshal(raw, &b) != nil || b == nil {
				fail(422, "Invalid file request")
			}
			step := q.pluginFileLease(p, b, action == "write")
			switch action {
			case "list":
				result := q.pluginFileList(str(p, "id"), int(num(b, "offset")), true)
				previous := q.rows("SELECT * FROM plugin_files WHERE plugin_id=$1 AND operation_id=$2", p["id"], step["id"])
				policy := q.pluginFilePolicy(str(p, "id"))
				if len(previous) > 0 && previous[0]["deleted_at"] == nil && (previous[0]["storage_kind"] == "temporary" || slices.Contains(stringsArray(policy["project_ids"]), str(previous[0], "project_id"))) {
					result["operation_file"] = q.pluginFileMetadata(previous[0])
				}
				return result
			case "read":
				// Connectors may read a host file explicitly passed to this leased
				// operation, using the same bounded input resolution as processors.
				if workflowHasFileID(obj(obj(step, "operation"), "parameters"), str(b, "file_id")) {
					inputs, problem := q.pluginBinaryInputs(p, step)
					if problem != "" {
						if strings.HasPrefix(problem, "Input file is unavailable") {
							fail(404, problem)
						}
						fail(422, problem)
					}
					if input := inputs[str(b, "file_id")]; input != nil {
						return input
					}
				}
				if input := q.pluginSkillFileInput(step, str(b, "file_id")); input != nil {
					return input
				}
				if input := q.pluginRAGFileInput(p, step, str(b, "file_id")); input != nil {
					return input
				}
				policy := q.pluginFilePolicy(str(p, "id"))
				file := q.one(`SELECT * FROM plugin_files WHERE id=$1 AND plugin_id=$2 AND deleted_at IS NULL AND (storage_kind='temporary' OR project_id::text=ANY($3::text[]))`, str(b, "file_id"), p["id"], stringsArray(policy["project_ids"]))
				return M{"file": q.pluginFileMetadata(file), "data_base64": base64.StdEncoding.EncodeToString(q.pluginFileReadBytes(file))}
			default:
				data, err := base64.StdEncoding.DecodeString(str(b, "data_base64"))
				if err != nil {
					fail(422, "Invalid file encoding")
				}
				return q.pluginFileSave(p, b, data, step["id"])
			}
		})
	}
}

// Explicit argument binding does not grant connectors file browsing or paths.
func workflowHasFileID(value any, id string) bool {
	if !validUUID(id) {
		return false
	}
	switch v := value.(type) {
	case M:
		for k, x := range v {
			if k == "file_id" && x == id {
				return true
			}
			if workflowHasFileID(x, id) {
				return true
			}
		}
	case map[string]any:
		return workflowHasFileID(M(v), id)
	case []any:
		for _, x := range v {
			if workflowHasFileID(x, id) {
				return true
			}
		}
	}
	return false
}
