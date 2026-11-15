package server

import "encoding/base64"

func artifactPreviewComponent() M {
	return M{"id": "core.files.preview", "name": "Показать сохранённое изображение в чате", "version": 1, "builtin": true, "tool": true, "side_effects": true, "idempotent": true, "requires_permission": "none", "preview_format": "pages",
		"llm_instructions":  "Показывает уже сохранённый PNG текущего чата без повторного рендеринга. Передай file_id PNG из результата инструмента. source_file_id необязателен: исходный документ этого PNG для открытия в редакторе. Принимает только PNG до 4 МиБ. Успех подтверждают status=rendered и preview_id, относящиеся к текущему запросу.",
		"parameters_schema": toolObject(M{"file_id": M{"type": "string", "format": "uuid"}, "source_file_id": M{"type": "string", "format": "uuid"}, "title": M{"type": "string", "maxLength": 500}}, "file_id"),
		"output_schema":     M{"type": "object"}, "outputs": []string{"Далее"}, "reads": []string{}, "writes": []string{"context.tool_result"},
		"artifact_io": M{"operation": "show", "input_kind": "file", "input_parameter": "file_id", "input_media_types": []string{"image/png"}, "output_kind": "preview", "output_media_type": "image/png", "updates_input": false}}
}

func (q *request) workflowArtifactPreview(n workflowNode, env, step, run M) (string, []int) {
	if run["mode"] != "live" || !q.workflowActionFresh(run) {
		fail(409, "Предпросмотр не относится к действующему поручению")
	}
	parameters := workflowNodeParameters(n)
	for key, value := range parameters {
		parameters[key] = workflowParameter(value, env)
	}
	if problem := workflowSchemaProblem(obj(artifactPreviewComponent(), "parameters_schema"), parameters); problem != "" {
		fail(422, problem)
	}
	session := q.previewSession(obj(env, "original"))
	files := q.rows("SELECT f.* FROM plugin_files f JOIN chat_session_files c ON c.file_id=f.id WHERE c.session_id=$1 AND f.id=$2 AND f.deleted_at IS NULL", session, parameters["file_id"])
	if len(files) == 0 {
		fail(404, "Изображение не найдено в текущем чате")
	}
	file := files[0]
	if file["media_type"] != "image/png" {
		fail(422, "Для показа нужен сохранённый PNG")
	}
	data := q.pluginFileReadBytes(file)
	if !validPreviewPNG(data) {
		fail(422, "Повреждённый PNG или превышен размер предпросмотра")
	}
	if id := str(parameters, "source_file_id"); id != "" {
		if len(q.rows("SELECT f.id FROM plugin_files f JOIN chat_session_files c ON c.file_id=f.id WHERE c.session_id=$1 AND f.id=$2 AND f.deleted_at IS NULL", session, id)) == 0 {
			fail(404, "Исходник не найден в текущем чате")
		}
	}
	op := M{"parameters": parameters, "preview_format": "pages", "component": n.Type}
	step = workflowClone(step)
	step["operation"] = op
	step["input"] = env
	result := q.pluginPreviewOutput(M{"id": "core", "builtin": true, "package_sha256": hash("core.files.preview.v1")}, step, run, M{"preview_output": M{"format": "pages", "pages": []M{{"key": "image", "position": 0, "title": str(parameters, "title"), "notes": "", "media_type": "image/png", "data_base64": base64.StdEncoding.EncodeToString(data)}}}})
	obj(env, "context")["tool_result"] = obj(result, "context")["tool_result"]
	return "COMPLETED", []int{0}
}
