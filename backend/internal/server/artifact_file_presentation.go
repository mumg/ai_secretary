package server

import (
	"strings"
	"unicode/utf8"
)

func artifactFallbackComponents() []M {
	components := []M{}
	for _, spec := range []struct{ id, name, media, format string }{
		{"core.files.text_preview", "Показать читаемый исходник с кнопкой копирования", "text/plain", "text"},
		{"core.files.download_link", "Предоставить ссылку на скачивание сохранённого файла", artifactDownloadMedia, "download"},
	} {
		a := M{"operation": "show", "input_kind": "file", "input_parameter": "file_id", "input_media_types": []string{"*/*"}, "output_kind": "preview", "output_media_type": spec.media, "updates_input": false}
		if spec.format == "text" {
			a["input_readable"] = true
		}
		components = append(components, M{"id": spec.id, "name": spec.name, "version": 1, "builtin": true, "tool": true, "side_effects": true, "idempotent": true, "requires_permission": "none", "preview_format": spec.format,
			"llm_instructions":  "Используй сохранённый file_id текущего чата. Резервный показ при отсутствии совместимого рендера: читаемый исходник — текст с копированием, любой файл — ссылка на скачивание. Не конвертирует файл и не публикует его во внешнем сервисе.",
			"parameters_schema": toolObject(M{"file_id": M{"type": "string", "format": "uuid"}, "title": M{"type": "string", "maxLength": 500}}, "file_id"),
			"output_schema":     M{"type": "object"}, "outputs": []string{"Далее"}, "reads": []string{}, "writes": []string{"context.tool_result"}, "artifact_io": a})
	}
	return components
}

func (q *request) artifactFileFormat(file M, session string) M {
	rows := q.rows(`SELECT r.validation FROM chat_artifact_revisions r JOIN chat_artifacts a ON a.id=r.artifact_id WHERE r.file_id=$1 AND a.session_id=$2 ORDER BY r.created_at DESC LIMIT 1`, file["id"], session)
	if len(rows) > 0 {
		if format := obj(obj(rows[0], "validation"), "format"); len(format) > 0 {
			return format
		}
	}
	return artifactFormat(str(file, "media_type"), q.artifactPipelineCatalog())
}

// Check metadata before reading: a declared text file can still be too large
// for a chat preview. Integrity and actual UTF-8 bytes are verified afterwards.
func (q *request) artifactFileText(file M) string {
	const limit = 2 << 20
	if num(file, "size_bytes") > limit {
		fail(422, "Требуется полный UTF-8 исходник до 2 МиБ без нулевых байтов")
	}
	data := q.pluginFileReadBytes(file)
	if len(data) > limit || !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		fail(422, "Требуется полный UTF-8 исходник до 2 МиБ без нулевых байтов")
	}
	return string(data)
}

func (q *request) workflowArtifactFilePresentation(n workflowNode, env, step, run M) (string, []int) {
	if run["mode"] != "live" || !q.workflowActionFresh(run) {
		fail(409, "Показ файла не относится к действующему поручению")
	}
	parameters := workflowNodeParameters(n)
	for key, value := range parameters {
		parameters[key] = workflowParameter(value, env)
	}
	for _, definition := range artifactFallbackComponents() {
		if definition["id"] == n.Type {
			if problem := workflowSchemaProblem(obj(definition, "parameters_schema"), parameters); problem != "" {
				fail(422, problem)
			}
		}
	}
	original := obj(env, "original")
	session := q.previewSession(original)
	files := q.rows(`SELECT f.* FROM plugin_files f JOIN chat_session_files c ON c.file_id=f.id WHERE c.session_id=$1 AND f.id=$2 AND f.deleted_at IS NULL`, session, parameters["file_id"])
	if len(files) == 0 {
		fail(404, "Файл не найден в текущем чате")
	}
	file := files[0]
	mode, language := "download", ""
	if n.Type == "core.files.text_preview" {
		format := q.artifactFileFormat(file, session)
		if !boolean(format, "readable") {
			fail(422, "Формат файла не объявлен читаемым")
		}
		q.artifactFileText(file)
		mode, language = "text", str(format, "language")
	}
	contextRef := M{"file_id": file["id"], "presentation": mode, "language": language}
	digest := hash(M{"file_id": file["id"], "sha256": file["sha256"], "presentation": mode})
	existing := q.rows("SELECT * FROM chat_previews WHERE operation_id=$1", step["id"])
	var row M
	if len(existing) > 0 {
		row = existing[0]
		if row["render_hash"] != digest || row["session_id"] != session || row["request_id"] != original["id"] {
			fail(409, "Повтор показа относится к другому файлу или поручению")
		}
	} else {
		q.one("SELECT id FROM chat_sessions WHERE id=$1 FOR UPDATE", session)
		if num(q.one("SELECT count(*) AS n FROM chat_previews WHERE session_id=$1", session), "n") >= 100 {
			fail(422, "В разговоре уже 100 предпросмотров")
		}
		title := str(parameters, "title")
		if title == "" {
			title = str(file, "filename")
		}
		id := newID()
		q.exec(`INSERT INTO chat_previews(id,session_id,request_id,operation_id,plugin_id,package_digest,title,context_ref,render_hash) VALUES($1,$2,$3,$4,'core',$5,$6,$7,$8)`, id, session, original["id"], step["id"], hash(n.Type+".v1"), title, workflowJSON(contextRef), digest)
		row = q.one("SELECT * FROM chat_previews WHERE id=$1", id)
	}
	obj(env, "context")["tool_result"] = q.previewPublic(row)
	return "COMPLETED", []int{0}
}
