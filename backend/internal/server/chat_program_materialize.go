package server

import (
	"path"
	"sort"
	"strings"
)

// Resolve only host-issued references belonging to this chat. Bodies are added
// to the ephemeral VM input, never to the planner input or durable program state.
func (q *request) chatProgramMaterializedInput(input, original M) M {
	result := workflowClone(input)
	files := M{}
	for _, skill := range workflowRecords(input["active_skills"]) {
		if str(skill, "status") != "active" {
			continue
		}
		items := []M{}
		for _, file := range workflowRecords(skill["files"]) {
			items = append(items, pick(file, "id", "path", "media_type", "size_bytes"))
		}
		files[str(skill, "id")] = items
	}
	result["skill_files"] = files
	// Instructions belong to the planner that generated the code. Preserve
	// resource IDs and structured templates, but never ask the VM to read guides.
	active := workflowRecords(result["active_skills"])
	for _, skill := range active {
		delete(skill, "instructions")
	}
	if _, present := result["active_skills"]; present {
		result["active_skills"] = active
	}
	resources := workflowRecords(result["skill_resources"])
	for _, resource := range resources {
		value := obj(resource, "result")
		name := str(value, "path")
		if name == "" {
			name = str(resource, "path")
		}
		switch strings.ToLower(path.Ext(name)) {
		case ".md", ".markdown", ".mdx", ".rst", ".txt":
			delete(resource, "text")
			delete(value, "text")
			resource["instructions_location"] = "planner_only"
		}
	}
	if _, present := result["skill_resources"]; present {
		result["skill_resources"] = resources
	}
	values := M{}
	session := q.previewSession(original)
	remaining := 8 << 20
	refs := obj(input, "artifacts")
	keys := []string{}
	for key := range refs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		raw := refs[key]
		ref := obj(M{"ref": raw}, "ref")
		if !validUUID(str(ref, "id")) || num(ref, "revision") <= 0 {
			continue
		}
		rows := q.rows("SELECT value,revision FROM chat_context_items WHERE id=$1 AND session_id=$2", ref["id"], session)
		if len(rows) != 1 || num(rows[0], "revision") != num(ref, "revision") {
			continue
		}
		value := chatContextPointer(obj(rows[0], "value"), str(ref, "path"), nil, false)
		size := len(workflowJSON(value))
		if size > remaining {
			continue
		}
		remaining -= size
		values[key] = value
	}
	result["_runtime_artifact_values"] = values
	return result
}
