package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"
)

func declaredEditors(manifest M) []pluginEditor {
	var editors []pluginEditor
	_ = json.Unmarshal(workflowJSON(manifest["editors"]), &editors)
	return editors
}
func (q *request) editorForFile(file M) (M, pluginEditor) {
	ext := strings.ToLower(path.Ext(str(file, "filename")))
	if pluginFileTypes[ext] != "" || chatInputTypes[ext] != "" {
		return nil, pluginEditor{}
	}
	for _, p := range q.rows("SELECT id,package_manifest,package_sha256 FROM plugin_installations WHERE enabled AND NOT is_template AND NOT is_adapter AND package_manifest ? 'editors' ORDER BY id") {
		for _, e := range declaredEditors(obj(p, "package_manifest")) {
			if slices.Contains(e.Extensions, ext) {
				return p, e
			}
		}
	}
	return nil, pluginEditor{}
}
func (q *request) editorFileMedia(plugin M, filename string) string {
	ext := strings.ToLower(path.Ext(filename))
	if v := pluginFileTypes[ext]; v != "" {
		return v
	}
	if v := chatInputTypes[ext]; v != "" {
		return v
	}
	if str(plugin, "id") != "" {
		for _, e := range declaredEditors(obj(plugin, "package_manifest")) {
			if slices.Contains(e.Extensions, ext) {
				return e.MediaType
			}
		}
		return ""
	}
	_, e := q.editorForFile(M{"filename": filename})
	return e.MediaType
}
func (q *request) editorDescriptor(file M) M {
	p, e := q.editorForFile(file)
	if p == nil {
		return nil
	}
	result := M{"plugin_id": p["id"], "id": e.ID, "name": e.Name}
	rows := q.rows("SELECT d.id AS document_id,d.revision,d.current_file_id,v.revision AS file_revision FROM plugin_editor_versions v JOIN plugin_editor_documents d ON d.id=v.document_id WHERE v.file_id=$1", file["id"])
	if len(rows) > 0 {
		for k, v := range rows[0] {
			result[k] = v
		}
	}
	return result
}

func (q *request) trackEditorFile(file, parameters M) {
	p, e := q.editorForFile(file)
	if p == nil {
		return
	}
	previous := str(parameters, "file_id")
	if previous != "" {
		rows := q.rows(`SELECT d.* FROM plugin_editor_versions v JOIN plugin_editor_documents d ON d.id=v.document_id WHERE v.file_id=$1 FOR UPDATE OF d`, previous)
		if len(rows) > 0 && rows[0]["plugin_id"] == p["id"] && rows[0]["editor_id"] == e.ID {
			d := rows[0]
			if d["current_file_id"] != previous {
				fail(409, "Файл уже изменён. Откройте актуальную ревизию перед сохранением.")
			}
			revision := int(num(d, "revision")) + 1
			q.exec("INSERT INTO plugin_editor_versions(file_id,document_id,revision) VALUES($1,$2,$3)", file["id"], d["id"], revision)
			q.exec("UPDATE plugin_editor_documents SET current_file_id=$2,revision=$3 WHERE id=$1", d["id"], file["id"], revision)
			q.exec("INSERT INTO chat_session_files(session_id,file_id) SELECT session_id,$2 FROM chat_session_files WHERE file_id=$1 ON CONFLICT DO NOTHING", previous, file["id"])
			return
		}
	}
	id := newID()
	q.exec("INSERT INTO plugin_editor_documents(id,plugin_id,editor_id,current_file_id) VALUES($1,$2,$3,$4)", id, p["id"], e.ID, file["id"])
	q.exec("INSERT INTO plugin_editor_versions(file_id,document_id,revision) VALUES($1,$2,1)", file["id"], id)
}

func (q *request) installedEditor(plugin, id, digest string) (M, pluginEditor) {
	p := q.one("SELECT id,package_manifest,package_sha256 FROM plugin_installations WHERE id=$1 AND enabled AND NOT is_template AND NOT is_adapter", plugin)
	if digest != "" && digest != str(p, "package_sha256") {
		fail(409, "Editor package changed; reopen the editor")
	}
	for _, e := range declaredEditors(obj(p, "package_manifest")) {
		if e.ID == id {
			return p, e
		}
	}
	fail(404, "Editor unavailable")
	return nil, pluginEditor{}
}
func (q *request) runEditor(p M, e pluginEditor, op string, args M) M {
	if !slices.Contains(e.Operations, op) {
		fail(422, "Editor operation is not declared")
	}
	var raw []byte
	if _, cached := cachedEditorResources(str(p, "package_sha256"), e.Assets); !cached {
		check(q.db.QueryRow(q.Context, "SELECT package_bytes FROM plugin_installations WHERE id=$1 AND package_sha256=$2 AND enabled", p["id"], p["package_sha256"]).Scan(&raw))
	}
	result, err := executePluginEditor(q.Context, raw, str(p, "package_sha256"), e, op, args)
	if err != nil {
		fail(422, err.Error())
	}
	if str(result, "error") != "" {
		fail(422, str(result, "error"))
	}
	return result
}

func (s *Server) pluginEditorRoutes() {
	s.editorPreviewRoutes()
	s.route("GET /api/v1/files/formats", false, func(q *request) any {
		formats := M{}
		for k, v := range pluginFileTypes {
			formats[k] = v
		}
		for k, v := range chatInputTypes {
			formats[k] = v
		}
		for _, p := range q.rows("SELECT package_manifest FROM plugin_installations WHERE enabled AND NOT is_template AND package_manifest ? 'editors'") {
			for _, e := range declaredEditors(obj(p, "package_manifest")) {
				for _, ext := range e.Extensions {
					formats[ext] = e.MediaType
				}
			}
		}
		return M{"extensions": formats}
	})
	s.route("POST /api/v1/plugins/{plugin}/editor:execute", false, func(q *request) any {
		p, raw := q.signedPlugin(pluginWorkflowExecute)
		var body M
		if json.Unmarshal(raw, &body) != nil {
			fail(422, "Invalid editor request")
		}
		q.pluginFileLease(p, body, false)
		installed, e := q.installedEditor(str(p, "id"), str(body, "editor_id"), str(p, "package_sha256"))
		ctx, cancel := context.WithCancel(q.Context)
		defer cancel()
		q.Context = ctx
		// Do not hold workflow locks while a browser is working. Cancellation and
		// lease/package changes revoke the isolated invocation promptly.
		go func() {
			ticker := time.NewTicker(100 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					var active bool
					err := s.Pool.QueryRow(ctx, `SELECT s.state='WAITING_PLUGIN' AND s.lease_token=$2 AND s.lease_until>now()
 AND r.state NOT IN ('COMPLETED','FAILED','CANCELLED','REJECTED') AND p.enabled AND p.package_sha256=$3
 AND NOT EXISTS(SELECT 1 FROM chat_requests c WHERE r.object_type='chat' AND c.id::text=r.object_id AND c.control_state<>'RUNNING')
 FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id JOIN plugin_installations p ON p.id=s.operation->>'plugin_id' WHERE s.id=$1`, body["step_id"], body["lease_token"], p["package_sha256"]).Scan(&active)
					if err != nil || !active {
						cancel()
						return
					}
				}
			}
		}()
		result := q.runEditor(installed, e, str(body, "operation"), obj(body, "arguments"))
		q.pluginFileLease(p, body, false)
		return result
	})
	s.route("GET /api/v1/files/{id}/editor", true, func(q *request) any {
		file := q.one("SELECT * FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", q.id("id"))
		descriptor := q.editorDescriptor(file)
		if descriptor == nil {
			fail(404, "No editor for this file")
		}
		if descriptor["current_file_id"] != nil {
			file = q.one("SELECT * FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", descriptor["current_file_id"])
		} else {
			q.trackEditorFile(file, M{})
			descriptor = q.editorDescriptor(file)
		}
		if num(file, "size_bytes") > 2<<20 {
			fail(413, "Interactive editor input exceeds 2 MiB")
		}
		p, e := q.installedEditor(str(descriptor, "plugin_id"), str(descriptor, "id"), "")
		return M{"file": q.pluginFileMetadata(file), "revision": descriptor["revision"], "package_digest": p["package_sha256"], "editor": descriptor, "entry_url": "/api/v1/editor-assets/" + str(p, "id") + "/" + str(p, "package_sha256") + "/" + e.ID + "/" + e.Entrypoint, "data_base64": base64.StdEncoding.EncodeToString(q.pluginFileReadBytes(file))}
	})
	s.route("POST /api/v1/files/{id}/editor", true, func(q *request) any {
		body := q.body()
		file := q.one("SELECT * FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", q.id("id"))
		descriptor := q.editorDescriptor(file)
		if descriptor == nil || !boolean(body, "save_copy") && (descriptor["current_file_id"] != file["id"] || num(descriptor, "revision") != num(body, "revision")) {
			fail(409, "Файл уже изменён. Сохраните свой вариант отдельно или загрузите актуальную ревизию.")
		}
		p, e := q.installedEditor(str(descriptor, "plugin_id"), str(descriptor, "id"), str(body, "package_digest"))
		data, err := base64.StdEncoding.DecodeString(str(body, "data_base64"))
		if err != nil || len(data) == 0 || len(data) > 2<<20 {
			fail(422, "Invalid editor document")
		}
		validated := q.runEditor(p, e, "validate", M{"data_base64": base64.StdEncoding.EncodeToString(data)})
		data, err = base64.StdEncoding.DecodeString(str(validated, "data_base64"))
		if err != nil || len(data) == 0 || len(data) > 2<<20 {
			fail(422, "Editor validation returned invalid bytes")
		}
		parameters := M{"filename": file["filename"], "destination": file["storage_kind"], "project_id": file["project_id"], "file_id": file["id"]}
		saveCopy := boolean(body, "save_copy")
		if saveCopy {
			delete(parameters, "file_id")
		}
		saved := q.saveToolFileMedia(p, parameters, data, nil, true, e.MediaType)
		marked := must(q.db.Exec(q.Context, "UPDATE plugin_editor_versions SET saved_by_user=true WHERE file_id=$1", saved["id"]))
		if marked.RowsAffected() == 0 {
			fail(409, "Редактор изменился. Откройте файл заново.")
		}
		q.exec("INSERT INTO chat_session_files(session_id,file_id) SELECT session_id,$2 FROM chat_session_files WHERE file_id=$1 ON CONFLICT DO NOTHING", file["id"], saved["id"])
		if !saveCopy {
			q.chatPublishEditorArtifactRevision(saved)
		}
		return saved
	})
	// Assets contain no user data. A sandboxed (opaque-origin) frame may read only
	// this immutable package path, never the authenticated application API.
	s.mux.HandleFunc("GET /api/v1/editor-assets/{plugin}/{digest}/{editor}/{asset...}", func(w http.ResponseWriter, r *http.Request) {
		var raw []byte
		var manifest M
		var digest string
		err := s.Pool.QueryRow(r.Context(), "SELECT package_manifest,package_sha256 FROM plugin_installations WHERE id=$1 AND enabled AND NOT is_template", r.PathValue("plugin")).Scan(&manifest, &digest)
		if err != nil || digest != r.PathValue("digest") {
			http.NotFound(w, r)
			return
		}
		for _, e := range declaredEditors(manifest) {
			if e.ID == r.PathValue("editor") {
				asset := r.PathValue("asset")
				if _, ok := cachedEditorResources(digest, e.Assets); !ok {
					if err := s.Pool.QueryRow(r.Context(), "SELECT package_bytes FROM plugin_installations WHERE id=$1 AND package_sha256=$2 AND enabled", r.PathValue("plugin"), digest).Scan(&raw); err != nil {
						http.NotFound(w, r)
						return
					}
				}
				b, err := packageEditorResources(raw, digest, e, asset)
				if err != nil {
					http.NotFound(w, r)
					return
				}
				base := "/api/v1/editor-assets/" + r.PathValue("plugin") + "/" + digest + "/" + e.ID + "/"
				// CSP paths stay on this package; 'self' would grant API access.
				resource := r.Host + base
				w.Header().Set("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; script-src "+resource+" 'unsafe-inline' 'unsafe-eval'; style-src "+resource+" 'unsafe-inline'; img-src "+resource+" data: blob:; font-src "+resource+" data:; connect-src "+resource+"; frame-src "+resource+"; worker-src "+resource+" blob:; base-uri 'none'; form-action 'none'; object-src 'none'")
				w.Header().Set("Access-Control-Allow-Origin", "*")
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Cache-Control", "private, max-age=3600")
				media := mime.TypeByExtension(path.Ext(asset))
				if media == "" {
					media = "application/octet-stream"
				}
				w.Header().Set("Content-Type", media)
				_, _ = w.Write(b)
				return
			}
		}
		http.NotFound(w, r)
	})
}
