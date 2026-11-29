package server

import "slices"

func chatFileInputs(agent, original M, previews ...M) []M {
	files := workflowRecords(original["attachments"])
	for _, preview := range previews {
		file := obj(preview, "current_source_file")
		if id := str(file, "id"); validUUID(id) && !slicesContainsFile(files, id) {
			files = append(files, file)
		}
	}
	for _, file := range workflowRecords(original["session_saved_files"]) {
		if id := str(file, "id"); !slicesContainsFile(files, id) {
			files = append(files, file)
		}
	}
	for _, resource := range workflowRecords(original["tool_resources"]) {
		file := obj(resource, "saved_file")
		if id := str(file, "id"); id != "" && !slicesContainsFile(files, id) {
			files = append(files, file)
		}
	}
	for _, raw := range obj(agent, "file_artifacts") {
		file := obj(M{"file": raw}, "file")
		if !slicesContainsFile(files, str(file, "id")) {
			files = append(files, file)
		}
	}
	slices.SortFunc(files, func(a, b M) int {
		if str(a, "id") < str(b, "id") {
			return -1
		}
		if a["id"] == b["id"] {
			return 0
		}
		return 1
	})
	return files
}

// Existing-file mutations need a real file input. Creation and preview may be
// combined in one script; dynamically searched tools remain available there.
func chatFileTools(catalog []M, files []M) []M {
	if len(files) > 0 {
		return catalog
	}
	result := []M{}
	for _, tool := range catalog {
		requiresFile := slices.Contains(stringsArray(obj(tool, "input_schema")["required"]), "file_id")
		returnsFile := str(obj(obj(obj(tool, "output_schema"), "properties"), "status"), "const") == "saved"
		// File-only readers cannot consume a saved layout or a context UUID.
		// Keep renderers for scripts that create and preview a file together.
		reader := !boolean(tool, "side_effects") && str(tool, "preview_format") == ""
		if requiresFile && (returnsFile || reader) {
			continue
		}
		result = append(result, tool)
	}
	return result
}
func (q *request) chatRememberFile(agent, result M) {
	id := str(result, "id")
	if str(result, "status") != "saved" || !validUUID(id) || str(result, "media_type") == "" {
		return
	}
	if len(q.rows("SELECT id FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", id)) != 1 {
		return
	}
	files := obj(agent, "file_artifacts")
	if files == nil {
		files = M{}
	}
	files[id] = pick(result, "id", "filename", "media_type", "download_url", "editor", "sha256", "created_at")
	agent["file_artifacts"] = files
}
