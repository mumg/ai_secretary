package server

import (
	"encoding/base64"
	"sort"
)

func pluginBinary(plugin M) bool {
	return str(obj(plugin, "package_manifest"), "file_transport") == "binary"
}

// Only explicit file_id arguments are resolved. A processor has no file browsing
// or read API: the host delivers a bounded immutable snapshot for this call.
func (q *request) pluginBinaryInputs(plugin, step M) (inputs M, problem string) {
	defer func() {
		if p := recover(); p != nil {
			if e, ok := p.(apiError); ok && e.Status < 500 {
				inputs = nil
				problem = e.Detail
			} else {
				panic(p)
			}
		}
	}()
	ids := map[string]bool{}
	var visit func(any)
	visit = func(value any) {
		switch v := value.(type) {
		case M:
			for key, item := range v {
				if key == "file_id" {
					id, ok := item.(string)
					if !ok || !validUUID(id) {
						fail(422, "Invalid input file identifier")
					}
					ids[id] = true
				}
				visit(item)
			}
		case map[string]any:
			visit(M(v))
		case []any:
			for _, item := range v {
				visit(item)
			}
		}
	}
	visit(obj(obj(step, "operation"), "parameters"))
	if len(ids) > 20 {
		fail(413, "Too many binary inputs")
	}
	keys := []string{}
	for id := range ids {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	inputs = M{}
	total := 0
	for _, id := range keys {
		if rows := q.rows("SELECT size_bytes FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", id); len(rows) > 0 && num(rows[0], "size_bytes") > maxInlinePluginFileBytes {
			fail(413, "Large files require workspace file transport")
		}
		input := q.pluginSourceFileInput(plugin, step, id)
		if input == nil {
			input = q.pluginRAGFileInput(plugin, step, id)
		}
		if input == nil {
			input = q.pluginSkillFileInput(step, id)
		}
		if input == nil {
			file := q.one("SELECT * FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", id)
			input = M{"file": pick(file, "id", "filename", "media_type", "size_bytes", "sha256"), "data_base64": base64.StdEncoding.EncodeToString(q.pluginFileReadBytes(file))}
		}
		data, err := base64.StdEncoding.DecodeString(str(input, "data_base64"))
		total += len(data)
		if err != nil || len(data) == 0 || len(data) > maxInlinePluginFileBytes || total > maxInlinePluginFileBytes {
			fail(413, "Binary inputs exceed 16 MiB")
		}
		inputs[id] = input
	}
	return inputs, ""
}

// Raw output lives only in this request. Persisted workflow output and model
// observations receive file metadata and a download URL, never base64 bytes.
func (q *request) pluginBinaryOutput(plugin, step, run, body M) M {
	node, _ := workflowDecode(run["graph"]).node(str(step, "node_id"))
	component := workflowEffectiveComponent(node)
	if str(obj(step, "operation"), "preview_action") == "render" {
		if !workflowValidateSchema(obj(component, "output_schema"), obj(body, "result")) {
			fail(422, "Tool result does not match its schema")
		}
		return q.pluginPreviewOutput(plugin, step, run, body)
	}
	if body["preview_output"] != nil {
		fail(422, "Preview transport was not requested by the host")
	}
	binary := obj(body, "binary_output")
	workspaceFile := obj(body, "file_output")
	wantsFile := boolean(component, "binary_output")
	if wantsFile != (len(binary) > 0 || len(workspaceFile) > 0) || len(binary) > 0 && len(workspaceFile) > 0 {
		fail(422, "Binary result does not match the declared tool")
	}
	result := workflowClone(obj(body, "result"))
	if !workflowValidateSchema(obj(component, "output_schema"), result) {
		fail(422, "Tool result does not match its schema")
	}
	output := workflowClone(obj(step, "input"))
	obj(output, "context")["tool_result"] = result
	if !wantsFile {
		return output
	}
	if !boolean(obj(step, "operation"), "side_effects") {
		fail(403, "Tool cannot create a file")
	}
	parameters := obj(obj(step, "operation"), "parameters")
	if len(workspaceFile) > 0 {
		workflowValidateComponentOutput(component, obj(step, "input"), output, []int{0})
		for key, value := range q.pluginWorkspaceOutput(plugin, step, workspaceFile, parameters) {
			result[key] = value
		}
		result["status"] = "saved"
		return output
	}
	if len(binary) != 1 {
		fail(422, "Only output bytes may be returned; the host chooses the file destination")
	}
	encoded := str(binary, "data_base64")
	if len(encoded) > base64.StdEncoding.EncodedLen(maxInlinePluginFileBytes) {
		fail(413, "Binary output exceeds 16 MiB")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) == 0 || len(data) > maxPluginFileBytes {
		fail(422, "Invalid binary output")
	}
	if step["state"] == "COMPLETED" && len(q.rows("SELECT id FROM plugin_files WHERE operation_id=$1", step["id"])) == 0 {
		fail(409, "The saved file is no longer available")
	}
	// Check the ordinary result before creating any persistent side effect.
	workflowValidateComponentOutput(component, obj(step, "input"), output, []int{0})
	saved := q.saveToolFile(plugin, pick(parameters, "filename", "destination", "project_id", "file_id"), data, step["id"], true)
	for key, value := range saved {
		result[key] = value
	}
	result["status"] = "saved"
	return output
}

// Keep transport payloads out of the model-facing envelope and do not disclose
// source paths, project routing, chat history or credentials to the processor.
func pluginBinaryParameters(parameters M) M {
	result := workflowClone(parameters)
	delete(result, "project_id")
	delete(result, "destination")
	return result
}

func (q *request) hostFileList(parameters M) M {
	offset := int(num(parameters, "offset"))
	if offset < 0 || offset > 100000 {
		fail(422, "Invalid file offset")
	}
	project := str(parameters, "project_id")
	if project != "" {
		q.memoryProject(project)
	}
	rows := q.rows("SELECT * FROM plugin_files WHERE deleted_at IS NULL AND ($1='' OR project_id::text=$1) ORDER BY created_at DESC,id LIMIT 51 OFFSET $2", project, offset)
	var next any
	if len(rows) > 50 {
		rows = rows[:50]
		next = offset + 50
	}
	items := []M{}
	for _, file := range rows {
		items = append(items, q.pluginFileMetadata(file))
	}
	return M{"items": items, "next_offset": next}
}
