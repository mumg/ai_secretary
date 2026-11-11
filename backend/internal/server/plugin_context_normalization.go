package server

// Apply only the explicitly declared result field, inside the current chat
// record and with optimistic revision validation. Completion retries only
// restore metadata; they never repeat a normalization write.
func (q *request) pluginContextNormalization(step, run, output M, apply bool) string {
	op := obj(step, "operation")
	ref := obj(op, "context_ref")
	if len(ref) == 0 || str(op, "preview_format") != "" {
		return ""
	}
	result := obj(obj(output, "context"), "tool_result")
	field := str(op, "context_patch_output")
	if field != "" && result[field] != nil {
		schema := chatContextPatchSchema()
		schema["minItems"], schema["maxItems"] = 0, 10000
		if problem := workflowSchemaProblem(toolObject(M{"patch": schema}, "patch"), M{"patch": result[field]}); problem != "" {
			fail(422, "Некорректные автоматические изменения: "+problem)
		}
	}
	patches := workflowRecords(result[field])
	if apply && field != "" && len(patches) > 0 {
		if len(patches) > 10000 {
			fail(422, "Автоматические изменения превышают 10000 операций")
		}
		env := obj(step, "input")
		row := q.chatContextRecord(str(ref, "id"), q.previewSession(obj(env, "original")), true)
		value, parameters := obj(row, "value"), obj(op, "parameters")
		for start := 0; start < len(patches); start += 100 {
			parameters = chatContextPatchedValue(parameters, patches[start:min(start+100, len(patches))])
		}
		stale := num(row, "revision") != num(ref, "revision")
		if stale && (len(stringsArray(op["context_source_keys"])) == 0 || hash(value) != hash(pick(parameters, stringsArray(op["context_source_keys"])...))) {
			return "Рабочий контекст изменился во время инспекции; повторите инспекцию актуальной версии"
		}
		for start := 0; start < len(patches); start += 100 {
			part := patches[start:min(start+100, len(patches))]
			if !stale {
				value = chatContextPatchedValue(value, part)
			}
		}
		if hash(value) != hash(row["value"]) {
			for _, component := range q.workflowCatalog() {
				if component["id"] == op["component"] {
					if problem := workflowSchemaProblem(obj(component, "parameters_schema"), parameters); problem != "" {
						fail(422, "Автоматическая подстройка нарушила схему: "+problem)
					}
					break
				}
			}
			saved := q.chatContextCommitMutation(&chatContextMutation{id: str(row, "id"), revision: row["revision"], value: value}, env, step, run)
			ref = pick(saved, "id", "revision", "title")
			ref["previous_revision"] = row["revision"]
			ref["applied_changes"] = M{"automatic_operations": len(patches)}
		}
		if stale {
			previous := ref["revision"]
			ref = pick(row, "id", "revision", "title")
			ref["previous_revision"] = previous
			ref["applied_changes"] = M{"automatic_operations": len(patches), "already_applied": true}
		}
		if stale || hash(value) != hash(row["value"]) {
			op["context_ref"], op["parameters"] = ref, parameters
			step["operation"] = op
			q.wfExec(`UPDATE wf_steps SET operation=$2 WHERE id=$1`, step["id"], workflowJSON(op))
		}
	}
	result["context_ref"] = workflowClone(ref)
	return ""
}
